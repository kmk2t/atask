# shellcheck shell=bash
# handoff -> next session's context -> done, against the real atask CLI in a
# throwaway workspace. The atask to test is $ATASK.

HANDOFF_ATASK_DIR=$(dirname "$(command -v "${ATASK:-atask}")")

# ho_run <role> <thread> <command...>: run as that session in ./ws.
ho_run() {
  local role=$1 thread=$2
  shift 2
  (cd ws && env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_ENV_FILE -u ATASK_DB ATASK_ROLE="$role" ATASK_THREAD="$thread" \
    PATH="$HANDOFF_ATASK_DIR:$(base_path)" "$@")
}

ho_init() {
  mkdir -p ws
  PATH="$HANDOFF_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
}

test_handoff_reaches_the_next_session_and_closes() {
  ho_init || return 1
  printf '\n[post]\nhandoff = { status = "open" }\n' >>ws/.atask/config.toml
  local n
  n=$(printf 'State: login half done\nNext: write the test\n' | ho_run worker t6 atask post handoff 'login handoff' --body-file -) ||
    fail "post handoff" || return 1

  # Session B in the same thread.
  local out
  out=$(ho_run worker t6 "$AGENT" context)
  assert_contains "$out" "## Handoff from the previous session" || return 1
  assert_contains "$out" "login handoff" || return 1
  assert_contains "$out" "Next: write the test" || return 1

  # B reads it and closes it as told; the next session no longer sees it.
  ho_run worker t6 atask 'done' "$n" -m 'handoff を受け取った' >/dev/null || fail "atask done" || return 1
  out=$(ho_run worker t6 "$AGENT" context)
  assert_not_contains "$out" "Handoff from the previous session" || return 1

  # Another thread never saw it.
  printf 'x\n' | ho_run worker other atask post handoff 'other thread' --body-file - >/dev/null || fail "post other" || return 1
  out=$(ho_run worker t6 "$AGENT" context)
  assert_not_contains "$out" "other thread"
}

test_handoff_without_the_preset_is_written_with_add() {
  ho_init || return 1
  # No [post] handoff in this config (a config from before the plugin).
  ho_run worker t6 atask post handoff 'x' >/dev/null 2>&1 && fail "post handoff should fail without the preset" && return 1
  printf 'Next: do it\n' | ho_run worker t6 atask add 'no preset handoff' -l handoff --thread t6 --body-file - >/dev/null ||
    fail "atask add -l handoff" || return 1
  local out
  out=$(ho_run worker t6 "$AGENT" context)
  assert_contains "$out" "no preset handoff" || return 1
  assert_contains "$out" "Next: do it"
}

test_a_handoff_counts_as_a_report_for_the_stop_hook() {
  ho_init || return 1
  printf '\n[post]\nhandoff = { status = "open" }\n' >>ws/.atask/config.toml
  local out
  out=$(printf '{"stop_hook_active":false}' | ho_run worker t6 "$AGENT" stop)
  assert_contains "$out" '"decision":"block"' || return 1
  ho_run worker t6 atask post handoff 'bye' >/dev/null || fail "post handoff" || return 1
  out=$(printf '{"stop_hook_active":false}' | ho_run worker t6 "$AGENT" stop)
  assert_eq "" "$out" "after handoff"
}
