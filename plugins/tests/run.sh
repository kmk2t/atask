#!/usr/bin/env bash
# Runs tests/test_*.sh (or the files given) and exits 1 if any test failed.
set -u
cd "$(dirname "$0")" || exit 1
# shellcheck source=lib.sh
. ./lib.sh

TOTAL_PASSED=0
TOTAL_FAILED=0
files=("$@")
[ ${#files[@]} -eq 0 ] && files=(test_*.sh)
for file in "${files[@]}"; do
  echo "# $file"
  run_tests "$file"
done
echo "passed: $TOTAL_PASSED, failed: $TOTAL_FAILED"
[ "$TOTAL_FAILED" -eq 0 ]
