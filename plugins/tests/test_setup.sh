# shellcheck shell=bash
# atask-agent setup-render (no atask needed).

render() { env -u CLAUDE_PLUGIN_ROOT "$AGENT" setup-render "$@"; }

test_team_writes_config_and_three_roles() {
  mkdir -p .atask
  local out
  out=$(render --kind team --out .atask --guard-label feature) || fail "render failed: $out" || return 1
  [ -f .atask/roles/coordinator.md ] && [ -f .atask/roles/designer.md ] && [ -f .atask/roles/worker.md ] || fail "role files missing" || return 1
  local cfg
  cfg=$(cat .atask/config.toml)
  assert_contains "$cfg" 'role_env     = "ATASK_ROLE"' || return 1
  assert_contains "$cfg" 'default_role = "coordinator"' || return 1
  assert_contains "$cfg" 'question = { status = "waiting", assignee = "lead" }' || return 1
  assert_contains "$cfg" 'handoff  = { status = "open" }' || return 1
  assert_contains "$cfg" 'guard_labels = ["feature"]' || return 1
  assert_contains "$cfg" '[policy.roles.worker]' || return 1
  assert_contains "$cfg" '[policy.roles.designer]' || return 1
  assert_contains "$cfg" '[assignees.names]' || return 1
  assert_contains "$cfg" '"user" = { kind = "person",' || return 1
  assert_contains "$cfg" '"lead" = { kind = "agent",' || return 1
  assert_contains "$cfg" '"worker" = { kind = "agent",' || return 1
  assert_contains "$cfg" '"designer" = { kind = "agent",' || return 1
  assert_not_contains "$cfg" '{{'
}

test_solo_assignees_have_no_designer() {
  mkdir -p .atask
  render --kind solo --out .atask >/dev/null || return 1
  local cfg
  cfg=$(cat .atask/config.toml)
  assert_contains "$cfg" '"worker" = { kind = "agent",' || return 1
  assert_not_contains "$cfg" '"designer"'
}

test_assignee_names_must_differ() {
  mkdir -p .atask
  local status=0
  render --kind solo --out .atask --coordinator same --user same >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "coordinator = user" || return 1
  status=0
  render --kind team --out .atask --coordinator worker >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "coordinator = worker" || return 1
  status=0
  render --kind team --out .atask --user designer >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "user = designer" || return 1
  render --kind solo --out .atask --user designer >/dev/null || fail "solo has no designer, so --user designer is fine"
}

test_solo_has_no_designer() {
  mkdir -p .atask
  render --kind solo --out .atask --guard-label feature >/dev/null || return 1
  [ ! -e .atask/roles/designer.md ] || fail "solo must not write a designer role" || return 1
  local cfg
  cfg=$(cat .atask/config.toml)
  assert_not_contains "$cfg" '[policy.roles.designer]' || return 1
  assert_contains "$cfg" '[policy.roles.worker]'
}

test_no_guard_label_drops_the_policy() {
  mkdir -p .atask
  render --kind team --out .atask >/dev/null || return 1
  local cfg
  cfg=$(cat .atask/config.toml)
  assert_not_contains "$cfg" 'guard_labels' || return 1
  assert_not_contains "$cfg" 'guarded' || return 1
  assert_not_contains "$cfg" 'GUARD_'
}

test_names_are_filled_into_config_and_roles() {
  mkdir -p .atask
  render --kind team --out .atask --coordinator 'まとめ役' --user '人間' --default-role worker \
    --guard-label feature --guard-label keep >/dev/null || return 1
  local cfg
  cfg=$(cat .atask/config.toml)
  assert_contains "$cfg" 'assignee = "まとめ役"' || return 1
  assert_contains "$cfg" '"まとめ役" = { kind = "agent",' || return 1
  assert_contains "$cfg" '"人間" = { kind = "person",' || return 1
  assert_contains "$cfg" 'default_role = "worker"' || return 1
  assert_contains "$cfg" 'guard_labels = ["feature", "keep"]' || return 1
  local role
  role=$(cat .atask/roles/worker.md)
  assert_contains "$role" 'coordinator: まとめ役' || return 1
  assert_contains "$role" 'user: 人間' || return 1
  assert_contains "$(cat .atask/roles/coordinator.md)" 'assignee: まとめ役'
}

test_role_files_stay_under_the_hook_limit() {
  mkdir -p .atask
  render --kind team --out .atask --coordinator "$(printf 'x%.0s' {1..60})" >/dev/null || return 1
  local f n
  for f in .atask/roles/*.md; do
    n=$(wc -m <"$f" | tr -d ' ')
    [ "$n" -lt 10000 ] || fail "$f has $n characters" || return 1
  done
}

test_comment_only_config_from_atask_init_is_replaced() {
  mkdir -p .atask
  printf '# atask configuration.\n\n# [identity]\n' >.atask/config.toml
  render --kind solo --out .atask >/dev/null || fail "should replace a comment-only config" || return 1
  assert_contains "$(cat .atask/config.toml)" '[identity]'
}

test_existing_config_is_not_overwritten_silently() {
  mkdir -p .atask
  printf '[identity]\ndefault_role = "mine"\n' >.atask/config.toml
  local out status=0
  out=$(render --kind solo --out .atask 2>&1) || status=$?
  assert_eq 3 "$status" "exit status" || return 1
  assert_contains "$out" 'differs: config.toml' || return 1
  assert_contains "$out" '-default_role = "mine"' || return 1
  assert_eq '[identity]
default_role = "mine"' "$(cat .atask/config.toml)" "config.toml was changed" || return 1
  [ ! -e .atask/roles/worker.md ] || fail "nothing may be written when a file differs" || return 1
  render --kind solo --out .atask --overwrite >/dev/null || return 1
  assert_contains "$(cat .atask/config.toml)" 'default_role = "coordinator"'
}

test_edited_role_file_is_kept_unless_confirmed() {
  mkdir -p .atask
  render --kind solo --out .atask >/dev/null || return 1
  printf 'my own text\n' >>.atask/roles/worker.md
  local status=0 out
  out=$(render --kind solo --out .atask 2>&1) || status=$?
  assert_eq 3 "$status" "exit status" || return 1
  assert_contains "$out" 'differs: roles/worker.md' || return 1
  assert_contains "$(cat .atask/roles/worker.md)" 'my own text' || return 1
  render --kind solo --out .atask --no-roles >/dev/null || fail "--no-roles must leave role files alone" || return 1
  assert_contains "$(cat .atask/roles/worker.md)" 'my own text'
}

test_running_twice_changes_nothing() {
  mkdir -p .atask
  render --kind team --out .atask --guard-label feature >/dev/null || return 1
  local out
  out=$(render --kind team --out .atask --guard-label feature) || return 1
  assert_contains "$out" 'unchanged: config.toml' || return 1
  assert_not_contains "$out" 'wrote:'
}

test_bad_input_is_refused() {
  mkdir -p .atask
  local status=0
  render --kind big --out .atask >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "bad kind" || return 1
  status=0
  render --kind solo --out .atask --coordinator 'a"b' >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "quote in a name" || return 1
  status=0
  render --kind solo --out .atask --default-role designer >/dev/null 2>&1 || status=$?
  assert_eq 2 "$status" "designer in solo" || return 1
  status=0
  render --kind solo --out missing >/dev/null 2>&1 || status=$?
  assert_eq 1 "$status" "missing directory"
}
