# shellcheck shell=bash
# post -> atask-agent wait -> done, and the Stop hook, against the real atask CLI
# in a throwaway workspace. Run with `make test-integration`.

report_dir=$(dirname "$(command -v "${ATASK:-atask}")")

# real_agent [VAR=value ...] -- args: atask-agent with the real atask, role and thread.
real_agent() {
  env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_STOP_GUARD \
    PATH="$report_dir:$(base_path)" ATASK_DB="$PWD/ws/.atask/atask.db" ATASK_THREAD=t3 \
    ATASK_AGENT_WAIT_INTERVAL=0.2 "$@"
}

report_init() {
  mkdir -p ws
  PATH="$report_dir:$PATH" atask init ws >/dev/null
}

test_wait_ends_with_the_answer_when_the_item_is_closed() {
  report_init || fail "atask init" || return 1
  local n
  n=$(real_agent ATASK_ROLE=worker atask post request 'PR 作成' -b 'draft PR') || fail "post request" || return 1

  real_agent "$AGENT" wait "$n" --timeout 30 >wait.out 2>wait.err &
  local pid=$!
  sleep 1
  kill -0 "$pid" 2>/dev/null || fail "wait ended before the item was answered" "$(cat wait.out wait.err)" || return 1
  # Another terminal: the coordinator answers.
  real_agent ATASK_ROLE=lead atask 'done' "$n" -m '承認' >/dev/null || fail "atask done" || return 1
  wait "$pid"
  local status=$?
  assert_eq 0 "$status" "wait exit status" || return 1
  assert_contains "$(cat wait.out)" "[done] PR 作成" || return 1
  assert_contains "$(cat wait.out)" "-- lead," || return 1
  assert_contains "$(cat wait.out)" "承認"
}

test_wait_times_out_with_exit_5() {
  report_init || fail "atask init" || return 1
  local n status
  n=$(real_agent ATASK_ROLE=worker atask post question 'Q1: x?') || fail "post question" || return 1
  real_agent "$AGENT" wait "$n" --timeout 1 >/dev/null 2>&1
  status=$?
  assert_eq 5 "$status" "exit status"
}

test_stop_blocks_once_until_the_worker_reports() {
  report_init || fail "atask init" || return 1
  local out
  out=$(printf '{"stop_hook_active":false}' | real_agent ATASK_ROLE=worker "$AGENT" stop)
  assert_contains "$out" '"decision":"block"' || return 1
  out=$(printf '{"stop_hook_active":true}' | real_agent ATASK_ROLE=worker "$AGENT" stop)
  assert_eq "" "$out" "second stop" || return 1
  real_agent ATASK_ROLE=worker atask post 'done' 'finished' >/dev/null || fail "post done" || return 1
  out=$(printf '{"stop_hook_active":false}' | real_agent ATASK_ROLE=worker "$AGENT" stop)
  assert_eq "" "$out" "after done"
}
