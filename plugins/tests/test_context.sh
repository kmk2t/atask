# shellcheck shell=bash
# atask-agent context, against the atask stub.

# ctx [VAR=value ...]: run `atask-agent context` with the stub atask on PATH.
ctx() {
  env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_ENV_FILE -u ATASK_THREAD -u ATASK_ROLE \
    PATH="$TESTS_DIR/stub:$(base_path)" "$@" "$AGENT" context
}

test_no_atask_prints_one_line_and_exits_0() {
  local out status
  out=$(env -u CLAUDE_PLUGIN_ROOT PATH="$(base_path)" "$AGENT" context)
  status=$?
  assert_eq 0 "$status" "exit status" || return 1
  assert_line_count 1 "$out" || return 1
  assert_contains "$out" "atask CLI is not on PATH"
}

test_config_failure_prints_one_line_and_exits_0() {
  local out status
  out=$(ctx STUB_ATASK_FAIL="no workspace found")
  status=$?
  assert_eq 0 "$status" "exit status" || return 1
  assert_line_count 1 "$out" || return 1
  assert_contains "$out" "atask config show\` failed (atask: no workspace found)"
}

test_worker_without_role_file_gets_plugin_default() {
  local out
  out=$(ctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=web__login)
  assert_contains "$out" "- role: worker" || return 1
  assert_contains "$out" "- kind: worker (instructions: plugin default for worker" || return 1
  assert_contains "$out" "- thread: web__login (from atask)" || return 1
  assert_contains "$out" "- your coordinator: lead" || return 1
  assert_contains "$out" "You are a worker." || return 1
  assert_not_contains "$out" "kind: worker            #"
}

test_each_kind_has_a_default() {
  local kind out
  for kind in coordinator worker designer; do
    out=$(ctx STUB_ATASK_ROLE="$kind" STUB_ATASK_THREAD=t)
    assert_contains "$out" "- kind: $kind (instructions: plugin default for $kind; no " || return 1
    assert_contains "$out" "## Instructions for the $kind role" || return 1
    # The first line after the front matter.
    assert_contains "$out" "$(awk 'n == 2 { print; exit } /^---$/ { n++ }' "$PLUGIN_ROOT/templates/roles/$kind.md")" || return 1
  done
}

test_role_file_in_workspace_wins() {
  mkdir -p ws/roles
  cat >ws/roles/manager.md <<'EOF'
---
kind: coordinator  # comment
assignee: "boss"
user: human
---

Custom instructions for the manager.
EOF
  local out
  out=$(ctx STUB_ATASK_ROLE=manager STUB_ATASK_THREAD=t STUB_ATASK_WORKSPACE="$PWD/ws")
  assert_contains "$out" "- kind: coordinator (instructions: role file $PWD/ws/roles/manager.md)" || return 1
  assert_contains "$out" "- your assignee name: boss" || return 1
  assert_contains "$out" "- the human: human" || return 1
  assert_contains "$out" "## Instructions for the manager role" || return 1
  assert_contains "$out" "Custom instructions for the manager." || return 1
  assert_not_contains "$out" "You are the coordinator."
}

test_role_file_overrides_default_for_a_kind_name() {
  mkdir -p ws/roles
  printf -- '---\nkind: worker\n---\nLocal worker rules.\n' >ws/roles/worker.md
  local out
  out=$(ctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=t STUB_ATASK_WORKSPACE="$PWD/ws")
  assert_contains "$out" "Local worker rules." || return 1
  assert_not_contains "$out" "You are a worker."
}

test_unknown_role_without_file_does_not_guess() {
  local out
  out=$(ctx STUB_ATASK_ROLE=interactive STUB_ATASK_THREAD=t STUB_ATASK_WORKSPACE="$PWD/ws")
  assert_contains "$out" "- role: interactive" || return 1
  assert_contains "$out" "- kind: unknown. There is no role file for this role: create $PWD/ws/roles/interactive.md" || return 1
  assert_not_contains "$out" "## Instructions" || return 1
  assert_not_contains "$out" "You are"
}

test_role_file_with_bad_kind_loads_no_instructions() {
  mkdir -p ws/roles
  printf -- '---\nkind: boss\n---\nShould not appear.\n' >ws/roles/x.md
  local out
  out=$(ctx STUB_ATASK_ROLE=x STUB_ATASK_THREAD=t STUB_ATASK_WORKSPACE="$PWD/ws")
  assert_contains "$out" "does not set kind to coordinator, worker or designer" || return 1
  assert_not_contains "$out" "Should not appear."
}

test_thread_from_atask_does_not_touch_env_file() {
  : >env.sh
  ctx STUB_ATASK_THREAD=t CLAUDE_ENV_FILE="$PWD/env.sh" >/dev/null
  assert_eq "" "$(cat env.sh)" "env file"
}

test_thread_falls_back_to_git_worktree_name() {
  mkdir -p my-repo/sub
  git -C my-repo init -q
  : >env.sh
  local out env_file="$PWD/env.sh"
  out=$(cd my-repo/sub && ctx CLAUDE_ENV_FILE="$env_file")
  assert_contains "$out" "- thread: my-repo (from the git worktree name; ATASK_THREAD is exported for your Bash commands)" || return 1
  assert_eq "export ATASK_THREAD='my-repo'" "$(cat env.sh)" "env file"
}

test_thread_falls_back_to_directory_name_outside_git() {
  mkdir -p "plain dir"
  : >env.sh
  local out
  out=$(cd "plain dir" && GIT_CEILING_DIRECTORIES="$PWD/.." ctx CLAUDE_ENV_FILE="$PWD/../env.sh")
  assert_contains "$out" "- thread: plain dir (from the directory name;" || return 1
  assert_eq "export ATASK_THREAD='plain dir'" "$(cat env.sh)" "env file"
}

test_thread_uses_configured_env_name_and_quotes() {
  mkdir -p "it's"
  : >env.sh
  (cd "it's" && GIT_CEILING_DIRECTORIES="$PWD/.." ctx STUB_ATASK_THREAD_ENV=MY_THREAD CLAUDE_ENV_FILE="$PWD/../env.sh" >/dev/null)
  assert_eq "export MY_THREAD='it'\\''s'" "$(cat env.sh)" "env file" || return 1
  # The line must give back the same name when sourced.
  local value
  # env.sh is written by this test at run time, so shellcheck cannot follow it.
  # shellcheck disable=SC1091
  value=$(MY_THREAD='' && . ./env.sh && printf '%s' "$MY_THREAD")
  assert_eq "it's" "$value" "sourced value"
}

test_thread_without_env_file_says_to_pass_thread() {
  local out
  out=$(GIT_CEILING_DIRECTORIES="$PWD/.." ctx)
  assert_contains "$out" "ATASK_THREAD is NOT set, so pass --thread"
}

test_long_role_file_is_cut_below_the_limit() {
  mkdir -p ws/roles
  {
    printf -- '---\nkind: worker\n---\n'
    local i
    for i in $(seq 1 400); do echo "line $i: keep role files short so they fit in the context."; done
  } >ws/roles/worker.md
  local out
  out=$(ctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=t STUB_ATASK_WORKSPACE="$PWD/ws")
  [ "${#out}" -le 9500 ] || fail "output is ${#out} characters" || return 1
  assert_contains "$out" "(Cut at 9500 characters."
}

test_hook_calls_context_for_every_start() {
  local hooks
  hooks=$(cat "$PLUGIN_ROOT/hooks/hooks.json")
  assert_contains "$hooks" '"matcher": "startup|resume|clear|compact"' || return 1
  assert_contains "$hooks" 'bin/atask-agent\" context'
}

test_templates_have_front_matter_and_fit() {
  local kind file size
  for kind in coordinator worker designer; do
    file="$PLUGIN_ROOT/templates/roles/$kind.md"
    assert_eq "---" "$(head -n 1 "$file")" "$kind.md starts with front matter" || return 1
    grep -q "^kind: $kind " "$file" || fail "$kind.md: kind is not $kind" || return 1
    grep -q "^assignee: " "$file" || fail "$kind.md: no assignee" || return 1
    grep -q "^user: " "$file" || fail "$kind.md: no user" || return 1
    if [ "$kind" != coordinator ]; then
      grep -q "^coordinator: " "$file" || fail "$kind.md: no coordinator" || return 1
    fi
    size=$(wc -c <"$file" | tr -d ' ')
    [ "$size" -lt 8000 ] || fail "$kind.md is $size bytes" || return 1
  done
}

test_unknown_subcommand_fails() {
  local status
  "$AGENT" nope >/dev/null 2>&1
  status=$?
  assert_eq 1 "$status" "exit status"
}

test_version_is_the_commit() {
  assert_eq "$(git -C "$PLUGIN_ROOT" rev-parse --short HEAD)" "$("$AGENT" version)"
}

test_plugin_json_has_no_version() {
  assert_not_contains "$(cat "$PLUGIN_ROOT/.claude-plugin/plugin.json")" '"version"'
}

test_version_of_an_installed_copy_is_its_directory_name() {
  local copy="$PWD/cache/0123456789ab"
  mkdir -p "$copy"
  cp -R "$PLUGIN_ROOT/." "$copy/"
  assert_eq "0123456789ab" "$(CLAUDE_PLUGIN_ROOT="$copy" "$AGENT" version)"
}
