# shellcheck shell=bash
# The whole round, against the real atask CLI in a throwaway workspace:
# setup -> worker session (role and thread from the environment) -> start ->
# request -> the coordinator approves -> wait ends -> done -> handoff -> the next
# session sees it. The atask to test is $ATASK.

FLOW_ATASK_DIR=$(dirname "$(command -v "${ATASK:-atask}")")

# flow_run <role> <command...>: run as a session with that role in thread web__login.
flow_run() {
  local role=$1
  shift
  (cd ws && env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_ENV_FILE -u ATASK_DB -u CLAUDE_PLUGIN_OPTION_STOP_GUARD \
    ATASK_ROLE="$role" ATASK_THREAD=web__login ATASK_AGENT_WAIT_INTERVAL=0.2 \
    PATH="$FLOW_ATASK_DIR:$(base_path)" "$@")
}

test_one_round_from_setup_to_handoff() {
  mkdir -p ws
  PATH="$FLOW_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
  env -u CLAUDE_PLUGIN_ROOT "$AGENT" setup-render --kind solo --out ws/.atask \
    --coordinator lead --guard-label feature >/dev/null || fail "setup-render" || return 1

  # The worker starts: the role and the thread come from the environment.
  local out n
  out=$(flow_run worker "$AGENT" context)
  assert_contains "$out" "- kind: worker" || return 1
  assert_contains "$out" "- thread: web__login" || return 1
  flow_run worker atask post start 'ログインフォーム' >/dev/null || fail "post start" || return 1

  # The worker asks for approval and waits.
  n=$(flow_run worker atask post request 'PR 作成' -b 'draft PR') || fail "post request" || return 1
  flow_run worker "$AGENT" wait "$n" --timeout 30 >wait.out 2>wait.err &
  local pid=$!
  sleep 1
  kill -0 "$pid" 2>/dev/null || fail "wait ended before the answer" "$(cat wait.out wait.err)" || return 1

  # The coordinator's inbox shows it, and approves it.
  out=$(flow_run coordinator atask ls --mine)
  assert_contains "$out" "PR 作成" || return 1
  flow_run coordinator atask 'done' "$n" -m '承認: PR 作成' >/dev/null || fail "approve" || return 1
  wait "$pid"
  assert_eq 0 "$?" "wait exit status" || return 1
  assert_contains "$(cat wait.out)" "承認: PR 作成" || return 1

  # The worker reports done; the Stop hook lets it end.
  flow_run worker atask post 'done' 'ログインフォーム' >/dev/null || fail "post done" || return 1
  out=$(printf '{"stop_hook_active":false}' | flow_run worker "$AGENT" stop)
  assert_eq "" "$out" "stop after done" || return 1

  # The handoff reaches the next session in the same thread, and closes.
  local h
  h=$(printf 'State: form done\nNext: tests\n' | flow_run worker atask post handoff '引き継ぎ' --body-file -) ||
    fail "post handoff" || return 1
  out=$(flow_run worker "$AGENT" context)
  assert_contains "$out" "Next: tests" || return 1
  flow_run worker atask 'done' "$h" -m 'handoff を受け取った' >/dev/null || fail "close handoff" || return 1
  out=$(flow_run worker "$AGENT" context)
  assert_not_contains "$out" "Next: tests"
}
