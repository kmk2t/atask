#!/bin/bash
# Test only the Go packages affected by changes since origin/main.
# Changes to go.mod, go.sum, Makefile, scripts/, or .github/ test all packages.
# Usage: scripts/test-changed.sh [base (default origin/main)]
set -euo pipefail

base=${1:-origin/main}
cd "$(git rev-parse --show-toplevel)"

files=$(git diff --name-only "$base"...HEAD)

if [ -z "$files" ]; then
  echo "No changes: skipping Go tests"
  exit 0
fi

if echo "$files" | grep -q -E '^(go\.mod|go\.sum|Makefile|scripts/|\.github/)'; then
  echo "Change affects everything: testing all packages"
  exec go test ./...
fi

module=$(go list -m)
changed=" "
while IFS= read -r f; do
  dir=$(dirname "$f")
  while [ "$dir" != "." ]; do
    if ls "$dir"/*.go >/dev/null 2>&1; then
      changed="$changed$module/$dir "
      break
    fi
    dir=$(dirname "$dir")
  done
done <<< "$files"

if [ "$changed" = " " ]; then
  echo "No changes related to Go packages: skipping Go tests"
  exit 0
fi

# Also target packages that import (including in tests) a changed package
targets=""
while IFS='|' read -r pkg imports; do
  for imp in $imports; do
    case "$changed" in
      *" $imp "*)
        targets="$targets $pkg"
        break
        ;;
    esac
  done
done < <(go list -f '{{.ImportPath}}|{{.ImportPath}} {{join .Deps " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./...)

if [ -z "$targets" ]; then
  echo "No target packages"
  exit 0
fi

echo "Packages to test:$targets"
# shellcheck disable=SC2086
exec go test $targets
