# shellcheck shell=bash
# A tiny test harness: each test_* function runs in a subshell inside a fresh
# temporary directory; assertions print the reason and return 1.

TESTS_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
PLUGINS_DIR=$(cd "$TESTS_DIR/.." && pwd)
PLUGIN_ROOT="$PLUGINS_DIR/atask"
# Used by the test files, which run_tests sources.
export AGENT="$PLUGIN_ROOT/bin/atask-agent"

# A PATH with the basic tools but without any real atask.
base_path() {
  local dir out=""
  for dir in /usr/bin /bin /usr/sbin /sbin /opt/homebrew/bin /usr/local/bin; do
    [ -d "$dir" ] || continue
    [ -x "$dir/atask" ] && continue
    out="${out:+$out:}$dir"
  done
  printf '%s' "$out"
}

fail() {
  printf '    %s\n' "$@" >&2
  return 1
}

assert_eq() { # expected actual [message]
  [ "$1" = "$2" ] || fail "${3:-values differ}" "expected: $1" "actual:   $2"
}

assert_contains() { # haystack needle
  case "$1" in
    *"$2"*) return 0 ;;
  esac
  fail "expected the output to contain: $2" "output:" "$1"
}

assert_not_contains() { # haystack needle
  case "$1" in
    *"$2"*) fail "expected the output not to contain: $2" "output:" "$1" ;;
  esac
  return 0
}

assert_line_count() { # expected text
  local n
  n=$(printf '%s\n' "$2" | wc -l | tr -d ' ')
  assert_eq "$1" "$n" "line count"
}

run_tests() { # file
  local name status passed=0 failed=0
  # shellcheck disable=SC1090
  . "$1"
  for name in $(declare -F | awk '{print $3}' | grep '^test_'); do
    local tmp
    tmp=$(mktemp -d "${TMPDIR:-/tmp}/atask-plugin-test.XXXXXX")
    (
      cd "$tmp" || exit 1
      set -u
      export ATASK_DB="$PWD/ws/.atask"
      unset ATASK_THREAD ATASK_ROLE CLAUDE_ENV_FILE CLAUDE_PLUGIN_ROOT
      "$name"
    )
    status=$?
    rm -rf "$tmp"
    if [ "$status" -eq 0 ]; then
      printf 'ok   %s\n' "$name"
      passed=$((passed + 1))
    else
      printf 'FAIL %s\n' "$name"
      failed=$((failed + 1))
    fi
    unset -f "$name"
  done
  TOTAL_PASSED=$((${TOTAL_PASSED:-0} + passed))
  TOTAL_FAILED=$((${TOTAL_FAILED:-0} + failed))
}
