#!/usr/bin/env bash
# go install with the new module path and check that atask ls works in a temporary directory (the local DB is not touched).
set -euo pipefail
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
GOPRIVATE=github.com/kmk2t GOBIN="$tmp/bin" go install github.com/kmk2t/atask/cmd/atask@main
cd "$tmp"
"$tmp/bin/atask" init
"$tmp/bin/atask" ls
"$tmp/bin/atask" version
