# shellcheck shell=bash
# atask-agent context against the real atask CLI in a throwaway workspace.
# Run with `make test-integration`. The atask to test is $ATASK (a path to a
# file named atask, or the default `atask` on PATH); its directory is put first
# on PATH, because the plugin calls atask by name.

REAL_ATASK_DIR=$(dirname "$(command -v "${ATASK:-atask}")")

# real_ctx [VAR=value ...]: context with the real atask and a fresh workspace in ./ws.
real_ctx() {
  env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_ENV_FILE -u ATASK_THREAD -u ATASK_ROLE -u ATASK_DB \
    PATH="$REAL_ATASK_DIR:$(base_path)" "$@" "$AGENT" context
}

test_post_works_in_a_directory_no_thread_rule_matches() {
  local root=$PWD
  mkdir -p ws/project
  PATH="$REAL_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
  : >env.sh
  local out
  out=$(cd ws/project && GIT_CEILING_DIRECTORIES="$root" real_ctx ATASK_ROLE=worker CLAUDE_ENV_FILE="$root/env.sh")
  assert_contains "$out" "- thread: project (from the directory name;" || return 1
  assert_contains "$out" "- kind: worker (instructions: plugin default for worker" || return 1

  # What Claude Code does for later Bash calls: source the env file first.
  local listed
  listed=$(
    cd ws/project || exit 1
    unset ATASK_THREAD ATASK_DB
    # shellcheck disable=SC1091
    . "$root/env.sh"
    PATH="$REAL_ATASK_DIR:$PATH" atask post start 'integration start' >/dev/null || exit 1
    PATH="$REAL_ATASK_DIR:$PATH" atask ls --thread project --all
  ) || fail "atask post start failed" || return 1
  assert_contains "$listed" "integration start"
}

test_role_file_in_real_workspace() {
  mkdir -p ws
  PATH="$REAL_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
  mkdir -p ws/.atask/roles
  printf -- '---\nkind: coordinator\nassignee: boss\n---\nRun the inbox often.\n' >ws/.atask/roles/manager.md
  local out
  out=$(cd ws && real_ctx ATASK_ROLE=manager ATASK_THREAD=t)
  assert_contains "$out" "- kind: coordinator (instructions: role file " || return 1
  assert_contains "$out" "Run the inbox often."
}

# setup_in_workspace <kind>: an empty directory set up with `atask init` and setup-render.
setup_in_workspace() {
  mkdir -p ws
  PATH="$REAL_ATASK_DIR:$PATH" atask init ws >/dev/null || return 1
  env -u CLAUDE_PLUGIN_ROOT "$AGENT" setup-render --kind "$1" --out ws/.atask \
    --guard-label feature --coordinator lead >/dev/null
}

test_setup_team_output_is_read_by_atask() {
  setup_in_workspace team || fail "setup-render" || return 1
  local shown
  shown=$(cd ws && PATH="$REAL_ATASK_DIR:$PATH" ATASK_ROLE=worker atask config show 2>&1) || fail "atask config show: $shown" || return 1
  assert_contains "$shown" "feature" || return 1
  assert_contains "$shown" "handoff"
}

test_setup_team_assignees_are_read_by_atask() {
  setup_in_workspace team || fail "setup-render" || return 1
  local run="env PATH=$REAL_ATASK_DIR:$PATH ATASK_THREAD=t ATASK_ROLE=coordinator"
  local shown
  shown=$(cd ws && $run atask assignees 2>&1) || fail "atask assignees: $shown" || return 1
  assert_contains "$shown" "user" || return 1
  assert_contains "$shown" "person" || return 1
  assert_contains "$shown" "designer" || return 1
  local status=0 err
  err=$(cd ws && $run atask add 'typo' -a 'usr' 2>&1) || status=$?
  assert_eq 1 "$status" "a name [assignees] does not allow: $err" || return 1
  (cd ws && $run atask add 'for the human' -a user >/dev/null) || fail "user must be allowed"
}

test_setup_team_guards_the_label_from_a_worker() {
  setup_in_workspace team || fail "setup-render" || return 1
  local run="env PATH=$REAL_ATASK_DIR:$PATH ATASK_THREAD=t"
  local n
  n=$(cd ws && $run ATASK_ROLE=coordinator atask add 'guarded item' -l feature | grep -o '[0-9][0-9]*' | head -n 1) || return 1
  [ -n "$n" ] || fail "no item number" || return 1
  local status=0 err
  err=$(cd ws && $run ATASK_ROLE=worker atask "done" "$n" 2>&1) || status=$?
  assert_eq 4 "$status" "worker done on a guarded item: $err" || return 1
  (cd ws && $run ATASK_ROLE=coordinator atask "done" "$n" >/dev/null) || fail "coordinator must be able to close it"
}

test_setup_posts_wait_for_the_coordinator() {
  setup_in_workspace solo || fail "setup-render" || return 1
  local run="env PATH=$REAL_ATASK_DIR:$PATH ATASK_THREAD=t"
  (cd ws && $run ATASK_ROLE=worker atask post request 'merge' >/dev/null) || fail "post request" || return 1
  assert_contains "$(cd ws && $run ATASK_ROLE=worker atask ls --thread t)" "merge"
}
