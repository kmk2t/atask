#!/usr/bin/env bash
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/next-tag.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/go.mod" <<'EOF'
module example.com/m

go 1.21

retract (
	v0.1.4 // Contains retractions only.
	v0.1.3 // Published before the history was restarted.
)
EOF

cat > "$tmp/range.mod" <<'EOF'
module example.com/m

go 1.21

retract [v0.2.0, v0.2.2]
retract [v0.3.0-0, v0.3.1-0]
EOF

printf 'module example.com/m\n\ngo 1.21\n' > "$tmp/plain.mod"

failed=0

check() {
  local name=$1 bump=$2 tags=$3 sha=$4 gomod=$5 want=$6 got
  printf '%s' "$tags" > "$tmp/tags.txt"
  got=$("$script" "$bump" "$tmp/tags.txt" "$sha" "$tmp/$gomod" | tr '\n' ' ')
  if [ "$got" = "$want" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name"
    echo "  want: $want"
    echo "  got:  $got"
    failed=1
  fi
}

check "no tags starts at v0.0.1" patch "" s1 plain.mod \
  "latest= tag=v0.0.1 existing= "
check "only retracted tags starts at v0.0.1" patch $'s0 v0.1.3\ns1 v0.1.4\n' s1 go.mod \
  "latest= tag=v0.0.1 existing= "
check "retracted tag on the same commit is not an existing release" patch $'s0 v0.1.3\ns1 v0.1.4\n' s1 go.mod \
  "latest= tag=v0.0.1 existing= "
check "next patch after v0.0.1, retracted tags ignored" patch $'s0 v0.1.3\ns1 v0.1.4\ns1 v0.0.1\n' s2 go.mod \
  "latest=v0.0.1 tag=v0.0.2 existing= "
check "after the retracted tags are deleted" patch $'s1 v0.0.1\ns2 v0.0.2\n' s3 go.mod \
  "latest=v0.0.2 tag=v0.0.3 existing= "
check "v0.0.9 to v0.0.10" patch $'s1 v0.0.9\n' s2 go.mod \
  "latest=v0.0.9 tag=v0.0.10 existing= "
check "patch skips retracted numbers even without their tags" patch $'s1 v0.1.2\n' s2 go.mod \
  "latest=v0.1.2 tag=v0.1.5 existing= "
check "minor bump" minor $'s1 v0.0.4\n' s2 go.mod \
  "latest=v0.0.4 tag=v0.1.0 existing= "
check "major bump" major $'s1 v0.0.4\n' s2 go.mod \
  "latest=v0.0.4 tag=v1.0.0 existing= "
check "tag already on this commit" patch $'s1 v0.0.1\n' s1 go.mod \
  "latest=v0.0.1 tag=v0.0.2 existing=v0.0.1 "
check "range retract skips into the next free patch" minor $'s1 v0.1.9\n' s2 range.mod \
  "latest=v0.1.9 tag=v0.2.3 existing= "
check "pre-release upper bound leaves its X.Y.Z out" minor $'s1 v0.2.5\n' s2 range.mod \
  "latest=v0.2.5 tag=v0.3.1 existing= "
check "without retract, v0.1.3 is the latest" patch $'s0 v0.1.3\n' s1 plain.mod \
  "latest=v0.1.3 tag=v0.1.4 existing= "

if "$script" bogus "$tmp/tags.txt" s1 "$tmp/go.mod" 2> /dev/null; then
  echo "FAIL a bad bump is refused"
  failed=1
else
  echo "ok   a bad bump is refused"
fi

exit "$failed"
