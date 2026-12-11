#!/usr/bin/env bash
# Versions listed in retract are never counted as the latest and never made again: the public Go proxy and
# checksum database keep a published version forever, even after its tag is deleted, so its number cannot be
# reused.
set -euo pipefail

bump=${1:?usage: next-tag.sh <patch|minor|major> <tags-file> <sha> [go.mod]}
tags_file=${2:?tags-file is required}
sha=${3:?sha is required}
gomod=${4:-go.mod}

case "$bump" in
  patch | minor | major) ;;
  *)
    echo "bump must be one of patch, minor, major ($bump)" >&2
    exit 2
    ;;
esac

retract=$(go mod edit -json "$gomod" | jq -r '.Retract[]? | "\(.Low) \(.High)"')

core_version() {
  local v=${1#v}
  v=${v%%+*}
  echo "${v%%-*}"
}

is_prerelease() {
  [ "$1" != "v$(core_version "$1")" ]
}

core_le() {
  local a b
  a=$(core_version "$1")
  b=$(core_version "$2")
  [ "$(printf '%s\n%s\n' "$a" "$b" | sort -V | head -n 1)" = "$a" ]
}

core_lt() {
  [ "$(core_version "$1")" != "$(core_version "$2")" ] && core_le "$1" "$2"
}

is_retracted() {
  local low high
  while read -r low high; do
    [ -n "$low" ] || continue
    core_le "$low" "$1" || continue
    if is_prerelease "$high"; then
      core_lt "$1" "$high" && return 0
    else
      core_le "$1" "$high" && return 0
    fi
  done <<< "$retract"
  return 1
}

has_tag() {
  awk -v t="$1" '$2 == t { found = 1 } END { exit !found }' "$tags_file"
}

latest=
existing=
while read -r tag_sha tag; do
  [ -n "$tag" ] || continue
  is_retracted "$tag" && continue
  if [ -z "$latest" ] || core_lt "$latest" "$tag"; then
    latest=$tag
  fi
  if [ "$tag_sha" = "$sha" ] && { [ -z "$existing" ] || core_lt "$existing" "$tag"; }; then
    existing=$tag
  fi
done < "$tags_file"

if [ -z "$latest" ]; then
  next=v0.0.1
else
  IFS=. read -r major minor patch <<< "$(core_version "$latest")"
  case "$bump" in
    major) next="v$((major + 1)).0.0" ;;
    minor) next="v${major}.$((minor + 1)).0" ;;
    patch) next="v${major}.${minor}.$((patch + 1))" ;;
  esac
fi

while is_retracted "$next" || has_tag "$next"; do
  IFS=. read -r major minor patch <<< "$(core_version "$next")"
  next="v${major}.${minor}.$((patch + 1))"
done

echo "latest=$latest"
echo "tag=$next"
echo "existing=$existing"
