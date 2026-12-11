# shellcheck shell=bash
test_harness_points_atask_db_into_the_test_directory() {
  assert_eq "$PWD/ws/.atask" "${ATASK_DB:-}" "ATASK_DB" || return 1
  assert_eq "" "${ATASK_THREAD:-}${ATASK_ROLE:-}${CLAUDE_ENV_FILE:-}" "session variables"
}
