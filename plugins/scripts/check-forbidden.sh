#!/usr/bin/env bash
# Fails when the plugin's tracked files (plugins/ and .claude-plugin/) contain
# things that must not be published: home-directory paths, e-mail addresses,
# tokens, private keys, and names that belong to one person's setup rather than
# to the plugin. The rest of the repository (atask itself) is not searched: it
# uses the module path and contrib/ names on purpose.
# This file is excluded from the search because it lists the patterns.
set -u
cd "$(dirname "$0")/../.." || exit 1

self=plugins/scripts/check-forbidden.sh
scope=(plugins/ .claude-plugin/)
found=0

check() { # description, extended regex, [extra git grep pathspecs...]
  local what=$1 re=$2
  shift 2
  local hits
  hits=$(git grep -nIE "$re" -- "${scope[@]}" ":(exclude)$self" "$@" 2>/dev/null)
  if [ -n "$hits" ]; then
    echo "forbidden: $what"
    printf '%s\n' "$hits" | sed 's/^/  /'
    found=1
  fi
}

check "home-directory path" '/Users/[^/<$ ]+/|/home/[^/<$ ]+/'
check "e-mail address" '[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z0-9.-]*[A-Za-z]{2,}'
check "token" 'gh[pousr]_[A-Za-z0-9]{20,}|github_pat_|sk-[A-Za-z0-9_-]{20,}|AKIA[0-9A-Z]{16}|xox[abpr]-'
check "private key" '-----BEGIN [A-Z ]*PRIVATE KEY'
# 管理 alone is a common word (タスク管理); only the quoted assignee name is forbidden.
check "name from a personal setup" "[\"'\`]管理[\"'\`]|herdr|CLAUDE_SESSION_ROLE"
# The owner's handle is fine where the plugin is installed from only.
check "owner handle outside the install instructions" 'kmk2t' \
  ':(exclude)plugins/atask/README.md' ':(exclude).claude-plugin/marketplace.json'

secret_files=$(git ls-files -- "${scope[@]}" | grep -E '(^|/)\.env($|\.)|\.pem$|\.key$|\.p12$|id_(rsa|ed25519|ecdsa)')
if [ -n "$secret_files" ]; then
  echo "forbidden: secret-looking file"
  printf '  %s\n' "$secret_files"
  found=1
fi

[ "$found" -eq 0 ] && echo "forbidden-word check: ok"
exit "$found"
