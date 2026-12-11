# shellcheck shell=bash
# atask-agent inbox-hint and watch (usage errors), against the atask stub.

# hint [VAR=value ...]: run `atask-agent inbox-hint` with the stub atask on PATH.
hint() {
  env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_INBOX_HINT \
    PATH="$TESTS_DIR/stub:$(base_path)" STUB_ATASK_THREAD=t "$@" "$AGENT" inbox-hint
}

# Two rows (tab separated): a waiting question and a waiting decision marked seen.
WAITING_ROWS=$'1\twaiting\t0\tQ\tlead\tquestion\tt\t2026-01-01\t2026-01-01\t\n2\twaiting\t0\tD\tlead\tdecision,seen\tt\t2026-01-01\t2026-01-01\t\n'
REVIEW_ROWS=$'3\treview\t0\tR\tlead\tdone\tt\t2026-01-01\t2026-01-01\t\n'

test_hint_for_a_coordinator_counts_unseen_items() {
  local out
  out=$(hint STUB_ATASK_ROLE=coordinator STUB_ATASK_WAITING="$WAITING_ROWS" STUB_ATASK_REVIEW="$REVIEW_ROWS")
  assert_line_count 1 "$out" || return 1
  assert_contains "$out" "1 waiting for your reply, 1 waiting for your check (/atask:inbox)"
}

test_hint_asks_for_the_role_files_assignee() {
  mkdir -p ws/roles
  printf -- '---\nkind: coordinator\nassignee: boss\n---\nx\n' >ws/roles/manager.md
  : >log
  hint STUB_ATASK_ROLE=manager STUB_ATASK_WORKSPACE="$PWD/ws" STUB_ATASK_LOG="$PWD/log" \
    STUB_ATASK_WAITING="$WAITING_ROWS" >/dev/null
  assert_contains "$(cat log)" "ls -s waiting -a boss --format tsv" || return 1
  assert_contains "$(cat log)" "ls -s review -a boss --format tsv"
}

test_hint_is_silent_for_other_kinds() {
  local kind out
  for kind in worker designer; do
    out=$(hint STUB_ATASK_ROLE=$kind STUB_ATASK_WAITING="$WAITING_ROWS" STUB_ATASK_REVIEW="$REVIEW_ROWS")
    assert_eq "" "$out" "output for $kind" || return 1
  done
}

test_hint_is_silent_when_nothing_waits() {
  local out
  out=$(hint STUB_ATASK_ROLE=coordinator)
  assert_eq "" "$out"
}

test_hint_is_silent_when_the_option_is_off() {
  local out
  out=$(hint STUB_ATASK_ROLE=coordinator STUB_ATASK_WAITING="$WAITING_ROWS" CLAUDE_PLUGIN_OPTION_INBOX_HINT=false)
  assert_eq "" "$out"
}

test_hint_is_silent_for_an_unknown_role() {
  local out status
  out=$(hint STUB_ATASK_ROLE=interactive STUB_ATASK_WAITING="$WAITING_ROWS")
  status=$?
  assert_eq 0 "$status" || return 1
  assert_eq "" "$out"
}

test_hint_is_silent_without_atask() {
  local out status
  out=$(env -u CLAUDE_PLUGIN_ROOT PATH="$(base_path)" "$AGENT" inbox-hint)
  status=$?
  assert_eq 0 "$status" || return 1
  assert_eq "" "$out"
}

test_hint_is_silent_when_atask_fails() {
  local out status
  out=$(hint STUB_ATASK_FAIL="no workspace")
  status=$?
  assert_eq 0 "$status" || return 1
  assert_eq "" "$out"
}

test_hooks_json_runs_the_hint_on_every_prompt() {
  assert_contains "$(cat "$PLUGIN_ROOT/hooks/hooks.json")" '"UserPromptSubmit"' || return 1
  assert_contains "$(cat "$PLUGIN_ROOT/hooks/hooks.json")" 'atask-agent\" inbox-hint'
}

test_watch_rejects_bad_arguments() {
  local out status
  out=$(PATH="$TESTS_DIR/stub:$(base_path)" "$AGENT" watch --bogus 2>&1)
  status=$?
  assert_eq 1 "$status" || return 1
  assert_contains "$out" "unknown argument: --bogus" || return 1
  out=$(PATH="$TESTS_DIR/stub:$(base_path)" "$AGENT" watch --timeout soon 2>&1)
  status=$?
  assert_eq 1 "$status" || return 1
  assert_contains "$out" "--timeout needs a number"
}

test_watch_without_atask_fails() {
  local out status
  out=$(env PATH="$(base_path)" "$AGENT" watch 2>&1)
  status=$?
  assert_eq 1 "$status" || return 1
  assert_contains "$out" "atask CLI is not on PATH"
}
