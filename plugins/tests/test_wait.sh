# shellcheck shell=bash
# atask-agent wait, against the atask stub.

# wait_run [args...]: run `atask-agent wait` with the stub atask and a fast poll.
wait_run() {
  env -u CLAUDE_PLUGIN_ROOT ATASK_AGENT_WAIT_INTERVAL=0.1 STUB_ATASK_ITEMS="$PWD/items" \
    PATH="$TESTS_DIR/stub:$(base_path)" "$AGENT" wait "$@"
}

wait_item() { # n status
  mkdir -p items
  printf '%s\t%s\t0\tPR 作成\t\trequest\tth\t2026-11-30T10:00:00+09:00\t2026-11-30T10:00:00+09:00\t\tbody\n' "$1" "$2" >"items/$1.tsv"
}

wait_text() { # n status comment
  printf 'atask-%s [%s] PR 作成\nlabels:   request\n\nbody\n\n-- human, 2026-11-30T10:05:00+09:00\n%s\n' "$1" "$2" "$3" >"items/$1.txt"
}

test_wait_returns_at_once_for_an_answered_item() {
  wait_item 5 'done'
  wait_text 5 'done' '承認'
  local out status
  out=$(wait_run 5)
  status=$?
  assert_eq 0 "$status" "exit status" || return 1
  assert_contains "$out" "atask-5 [done] PR 作成" || return 1
  assert_contains "$out" "承認"
}

test_wait_prints_only_the_last_comment() {
  wait_item 5 'done'
  printf 'atask-5 [done] t\n\n-- a, 2026-11-30T10:00:00+09:00\nfirst\n\n-- b, 2026-11-30T10:05:00+09:00\nsecond\nline two\n' >items/5.txt
  local out
  out=$(wait_run 5)
  assert_contains "$out" "second" || return 1
  assert_contains "$out" "line two" || return 1
  assert_not_contains "$out" "first"
}

test_wait_keeps_waiting_until_the_status_changes() {
  wait_item 7 waiting
  wait_text 7 'done' '却下: 先にテスト'
  (
    sleep 0.5
    wait_item 7 'done'
  ) &
  local out status
  out=$(wait_run 7 --timeout 20)
  status=$?
  wait
  assert_eq 0 "$status" "exit status" || return 1
  assert_contains "$out" "却下: 先にテスト"
}

test_wait_review_is_still_waiting() {
  wait_item 7 review
  local status
  wait_run 7 --timeout 1 >/dev/null 2>&1
  status=$?
  assert_eq 5 "$status" "exit status"
}

test_wait_timeout_exits_5() {
  wait_item 3 waiting
  local err status
  err=$(wait_run 3 --timeout 1 2>&1 >/dev/null)
  status=$?
  assert_eq 5 "$status" "exit status" || return 1
  assert_contains "$err" "atask-3 is still waiting after 1s"
}

test_wait_unknown_item_passes_atask_exit_code() {
  mkdir -p items
  local status
  wait_run 99 >/dev/null 2>&1
  status=$?
  assert_eq 2 "$status" "exit status"
}

test_wait_bad_usage_exits_1() {
  local status
  wait_run >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "no number" || return 1
  wait_run abc >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "not a number" || return 1
  wait_run atask- >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "atask- without a number" || return 1
  wait_run atask-x >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "atask- and not a number" || return 1
  wait_run 3 --timeout x >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "bad timeout"
}

test_wait_takes_atask_n_and_the_0x_form() {
  wait_item 5 'done'
  wait_text 5 'done' '承認'
  local n out status
  for n in atask-5 ATASK-5 Atask-5 '#5'; do
    out=$(wait_run "$n")
    status=$?
    assert_eq 0 "$status" "exit status of wait $n" || return 1
    assert_contains "$out" "atask-5 [done] PR 作成" || return 1
  done
}
