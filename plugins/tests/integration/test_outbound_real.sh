# shellcheck shell=bash
# atask-agent outbound-guard against the real atask CLI: the [outbound] section
# and the [post] names are read from `atask config show --format json`.

REAL_ATASK_DIR=$(dirname "$(command -v "${ATASK:-atask}")")

# real_og <command> [VAR=value ...]: the hook for a Bash command run in ./ws.
real_og() {
  local cmd=$1 esc
  shift
  esc=$(printf '%s' "$cmd" | awk 'BEGIN { RS = "\001" } { s = s $0 } END { gsub(/\\/, "\\\\", s); gsub(/"/, "\\\"", s); gsub(/\n/, "\\n", s); printf "%s", s }')
  printf '{"tool_name":"Bash","tool_input":{"command":"%s"},"cwd":"%s"}' "$esc" "$PWD/ws" |
    env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_OUTBOUND_GUARD -u ATASK_THREAD -u ATASK_ROLE -u ATASK_DB \
      PATH="$REAL_ATASK_DIR:$(base_path)" "$@" "$AGENT" outbound-guard
}

test_outbound_reads_the_real_config() {
  mkdir -p ws
  PATH="$REAL_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
  cat >>ws/.atask/config.toml <<'EOF'

[post]
start = { status = "done" }
wrapup = { status = "review" }

[outbound]
words        = ["~/scratch/", "localmux"]
patterns     = ['kaizen *#?[0-9]+']
exempt_repos = ["me/tooling"]
EOF
  (cd ws && git init -q -b main . && git remote add origin https://github.com/me/repo.git) || return 1
  local out
  out=$(cd ws && real_og "gh issue create -t x -b 'from localmux, see ~/scratch/a and kaizen #3; [wrapup] atask-12'")
  assert_contains "$out" '"permissionDecision":"deny"' || return 1
  assert_contains "$out" 'localmux' || return 1
  # shellcheck disable=SC2088 # the configured word, not a path to expand
  assert_contains "$out" '~/scratch/' || return 1
  assert_contains "$out" 'kaizen #3' || return 1
  assert_contains "$out" '[wrapup]' || return 1
  assert_contains "$out" 'atask-12' || return 1
  out=$(cd ws && real_og "gh issue create -R me/tooling -t x -b 'from localmux [wrapup]'")
  assert_eq "" "$out" "exempt repository" || return 1
  out=$(cd ws && real_og "gh issue create -t x -b 'Fix the log output'")
  assert_eq "" "$out" "plain text"
}
