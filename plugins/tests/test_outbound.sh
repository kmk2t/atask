# shellcheck shell=bash
# atask-agent outbound-guard (the PreToolUse hook for text that leaves the
# machine), against the atask and gh stubs. The tests run in a git repository
# whose origin is github.com:me/repo.

# outbound_json <words> <patterns> <exempt_repos> <skip_tools>: the lines inside
# "outbound" as atask prints them (one item per line); each list is |-separated.
outbound_json() {
  local name list first=1 item
  for name in words patterns exempt_repos skip_tools; do
    list=$1
    shift
    [ "$first" = 1 ] || printf ',\n'
    first=0
    if [ -z "$list" ]; then
      printf '      "%s": []' "$name"
      continue
    fi
    printf '      "%s": [\n' "$name"
    local sep=""
    while IFS= read -r item; do
      printf '%s        "%s"' "$sep" "$item"
      sep=$',\n'
    done < <(printf '%s\n' "$list" | tr '|' '\n')
    printf '\n      ]'
  done
}

WORDS=$(outbound_json '_memo/|localmux|管理セッション' 'kaizen *#?[0-9]+' '' '^mcp__playwright__')

# og <payload> [VAR=value ...]: run the hook with the stubs on PATH.
og() {
  local input=$1
  shift
  printf '%s' "$input" | env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_OUTBOUND_GUARD \
    PATH="$TESTS_DIR/stub:$(base_path)" STUB_ATASK_OUTBOUND="$WORDS" STUB_GH_LOG="$PWD/gh.log" \
    "$@" "$AGENT" outbound-guard
}

AT=@

json_esc() {
  printf '%s' "$1" | awk 'BEGIN { RS = "\001" } { s = s $0 } END { gsub(/\\/, "\\\\", s); gsub(/"/, "\\\"", s); gsub(/\n/, "\\n", s); printf "%s", s }'
}

# sh_in <command>: a Bash payload run in this directory.
sh_in() {
  printf '{"tool_name":"Bash","tool_input":{"command":"%s"},"cwd":"%s"}' "$(json_esc "$1")" "$PWD"
}

# tool <name> <tool_input json>
tool() {
  printf '{"tool_name":"%s","tool_input":%s,"cwd":"%s"}' "$1" "$2" "$PWD"
}

repo() {
  git init -q -b main . &&
    git -c user.name=t -c user.email="t${AT}example.com" commit -q --allow-empty -m init &&
    git remote add origin https://github.com/me/repo.git &&
    git update-ref refs/remotes/origin/main HEAD
}

commit() {
  git -c user.name=t -c user.email="t${AT}example.com" commit -q --allow-empty -m "$1"
}

denied() { # output found...
  local out=$1 f
  shift
  assert_contains "$out" '"permissionDecision":"deny"' || return 1
  for f in "$@"; do assert_contains "$out" "$f" || return 1; done
}

passes() { # output
  assert_eq "" "$1" "expected no output"
}

test_outbound_item_numbers_are_denied() {
  repo || return 1
  denied "$(og "$(sh_in "gh issue create -t 'Fix the log' -b 'follows atask-1234'")")" '\"atask-1234\"' 'atask item number' || return 1
  denied "$(og "$(sh_in "gh issue create -t 'atask #1234 の件' -b x")")" 'atask #1234' || return 1
  denied "$(og "$(sh_in "gh pr edit 3 --body 'atask の 1234 の続き'")")" 'atask の 1234' || return 1
  passes "$(og "$(sh_in "gh issue create -t 'Fix the log' -b 'atask 0.5.1 changed the output; see #12'")")" || return 1
  passes "$(og "$(sh_in "gh pr create -t 'Fix the log' -b 'follows me/atask#18; written for atask 0.x'")")" || return 1
  [ ! -s gh.log ] || fail "gh was asked about a number below 1000: $(cat gh.log)"
}

test_outbound_hash_number_must_exist_in_the_repository() {
  repo || return 1
  local cmd="gh issue comment 5 --body '#1234 の続き'"
  denied "$(og "$(sh_in "$cmd")")" 'not an issue or pull request' '#1234' || return 1
  assert_contains "$(cat gh.log)" "repos/me/repo/issues/1234" || return 1
  passes "$(og "$(sh_in "$cmd")" STUB_GH_ISSUES="me/repo:1234")" || return 1
  denied "$(og "$(sh_in "$cmd")" STUB_GH_FAIL=1)" 'could not be checked' 'https://github.com/' || return 1
  passes "$(og "$(sh_in "gh issue comment 5 -R other/x --body '#1234 の続き'")" STUB_GH_ISSUES="other/x:1234")" || return 1
  denied "$(og "$(sh_in "gh issue comment 5 --body 'like cli/cli#7000'")" STUB_GH_ISSUES="me/repo:7000")" 'cli/cli#7000' || return 1
  passes "$(og "$(sh_in "gh api repos/other/x/issues/1/comments -f body='#7000 again'")" STUB_GH_ISSUES="other/x:7000")"
}

test_outbound_reads_body_files_and_here_documents() {
  repo || return 1
  mkdir _memo && printf 'Plan\nsee localmux\n' >_memo/body.md && printf 'Plan\n' >_memo/ok.md
  denied "$(og "$(sh_in "gh pr edit 3 --body-file _memo/body.md")")" '\"localmux\"' || return 1
  passes "$(og "$(sh_in "gh pr edit 3 --body-file _memo/ok.md")")" || return 1
  passes "$(og "$(sh_in "cd _memo && gh issue create -t x -b ok")")" || return 1
  denied "$(og "$(sh_in "gh issue create -t x -b 'notes in _memo/plan.md'")")" '_memo/' || return 1
  denied "$(og "$(sh_in "gh pr comment 3 --body-file - <<'EOF'
管理セッションで確かめた
EOF")")" '管理セッション' || return 1
  denied "$(og "$(sh_in "gh issue create -t x --body \"\$(cat <<'EOF'
done in kaizen #12
EOF
)\"")")" 'kaizen #12' || return 1
  printf '{"body": "atask-9"}' >in.json
  denied "$(og "$(sh_in "gh api repos/me/repo/issues --input in.json")")" 'atask-9'
}

test_outbound_git_commit_push_and_local_reads() {
  repo || return 1
  denied "$(og "$(sh_in "git add -A && git commit -m 'Fix the log (atask-1234)'")")" 'atask-1234' || return 1
  printf 'Fix\n\n[start] noted\n' >msg.txt
  denied "$(og "$(sh_in "git commit -F msg.txt")")" '[start]' || return 1
  passes "$(og "$(sh_in "git commit -m 'Fix the log (#12)'")")" || return 1
  passes "$(og "$(sh_in "git log --grep 'atask-1234'")")" || return 1
  passes "$(og "$(sh_in "atask post done 'atask-1234 finished'")")" || return 1
  commit "Fix the log" || return 1
  passes "$(og "$(sh_in "git push origin main")")" || return 1
  commit "Fix more (atask-77)" || return 1
  denied "$(og "$(sh_in "git push origin main")")" 'atask-77' || return 1
  git checkout -q -b fix/atask-88 && git update-ref refs/remotes/origin/main HEAD || return 1
  denied "$(og "$(sh_in "git push -u origin fix/atask-88")")" '\"atask-88\"'
}

save() { # commit everything without the hook
  git add -A && git -c user.name=t -c user.email="t${AT}example.com" commit -q -m "$1"
}

test_outbound_commit_denies_item_numbers_added_to_files() {
  repo || return 1
  mkdir docs && printf '# Notes\n\nThe log fix follows atask-1234.\n' >docs/notes.md
  git add docs/notes.md || return 1
  local out
  out=$(og "$(sh_in "git commit -m 'Add the notes'")")
  denied "$out" 'atask item number added to a file' 'atask-1234 (docs/notes.md)' 'atask-<n>' 'outbound-guard: allow' || return 1
  git reset -q && printf 'see atask #6600\n' >new.txt
  denied "$(og "$(sh_in "git add -A && git commit -m 'Add the notes'")")" 'atask-1234 (docs/notes.md)' 'atask #6600 (new.txt)' || return 1
  denied "$(og "$(sh_in "git add new.txt; git commit -m x")")" 'atask #6600 (new.txt)' || return 1
  out=$(og "$(sh_in "git add new.txt && git commit -m x -- new.txt")")
  denied "$out" 'atask #6600 (new.txt)' && assert_not_contains "$out" 'docs/notes.md' || return 1
  passes "$(og "$(sh_in "git commit -m 'Add the notes'")")" || return 1
  save base && printf 'plain\n' >>docs/notes.md && printf 'more in atask の 6700\n' >>new.txt || return 1
  denied "$(og "$(sh_in "git commit -am x")")" 'atask の 6700 (new.txt)' || return 1
  denied "$(og "$(sh_in "git commit -m x new.txt")")" 'atask の 6700' || return 1
  passes "$(og "$(sh_in "git commit -m x docs/notes.md")")" || return 1
  denied "$(og "$(sh_in "git commit -am x")" STUB_ATASK_OUTBOUND="$(outbound_json '' '' me/repo '')")" 'atask の 6700'
}

test_outbound_commit_lets_existing_lines_and_examples_through() {
  repo || return 1
  printf 'The log fix follows atask-1234.\nOld note.\n' >notes.md && save base || return 1
  printf 'The log fix (output) follows atask-1234.\nOld note.\n' >notes.md
  passes "$(og "$(sh_in "git commit -am 'Reword'")")" || return 1
  printf 'Old note.\n' >notes.md && printf 'The log fix follows atask #1234.\n' >moved.md
  passes "$(og "$(sh_in "git add -A && git commit -m 'Move'")")" || return 1
  printf 'The log fix follows atask-1234.\nOld note.\nAgain atask-1234.\n' >notes.md && rm moved.md
  denied "$(og "$(sh_in "git commit -am x")")" 'atask-1234 (notes.md)' || return 1
  git checkout -q notes.md || return 1
  cat >examples.md <<'EOF'
Write an item as atask-<n> or atask-N, never with its number.
Written for atask 0.x and atask 1.2.3; backups are atask-20260102.db.
See me/atask#18 for the hook.
Output: atask-12   P1 Write the notes   <!-- outbound-guard: allow -->
EOF
  passes "$(og "$(sh_in "git add -A && git commit -m 'Examples'")")" || return 1
  mkdir testdata && printf 'atask-12   P1 Write the notes\n' >testdata/ls.golden
  denied "$(og "$(sh_in "git add -A && git commit -m x")")" 'atask-12 (testdata/ls.golden)' || return 1
  printf 'testdata/** outbound-guard=allow\n' >.gitattributes
  passes "$(og "$(sh_in "git add -A && git commit -m x")")" || return 1
  printf 'atask-1234\000\001' >blob.bin
  passes "$(og "$(sh_in "git add blob.bin && git commit -m x")")"
}

test_outbound_push_denies_item_numbers_in_unpushed_commits() {
  repo || return 1
  printf 'Old line with atask-12.\n' >notes.md && save base && git update-ref refs/remotes/origin/main HEAD || return 1
  printf 'Old line with atask-12.\nFollows atask-1234.\n' >notes.md && save "Add a note" || return 1
  local out
  out=$(og "$(sh_in "git push origin main")")
  denied "$out" 'atask-1234 (notes.md)' 'commit the fix on top' || return 1
  assert_not_contains "$out" 'atask-12 ' || return 1
  printf 'Old line with atask-12.\nFollows the log fix.\n' >notes.md && save "Reword the note" || return 1
  passes "$(og "$(sh_in "git push origin main")")" || return 1
  git update-ref refs/remotes/origin/main HEAD && git checkout -q -b topic || return 1
  printf 'Plain.\n' >topic.md && save "Topic" || return 1
  git checkout -q main && printf 'Upstream atask-7000.\n' >up.md && save up && git update-ref refs/remotes/origin/main HEAD || return 1
  git checkout -q topic && git -c user.name=t -c user.email="t${AT}example.com" merge -q --no-edit main || return 1
  passes "$(og "$(sh_in "git push -u origin topic")")"
}

test_outbound_thread_labels_and_exempt_repos() {
  repo || return 1
  denied "$(og "$(sh_in "gh issue create -t x -b 'from configs__fix-log'")" STUB_ATASK_THREAD=configs__fix-log)" 'thread name' || return 1
  passes "$(og "$(sh_in "gh issue create -t x -b 'the web page'")" STUB_ATASK_THREAD=web)" || return 1
  local exempt
  exempt=$(outbound_json localmux '' Me/Repo '')
  passes "$(og "$(sh_in "gh issue create -t x -b '[start] localmux notes'")" STUB_ATASK_OUTBOUND="$exempt")" || return 1
  denied "$(og "$(sh_in "gh issue create -t x -b 'localmux atask-3'")" STUB_ATASK_OUTBOUND="$exempt")" 'atask-3' || return 1
  denied "$(og "$(sh_in "gh issue create -R other/x -t x -b 'localmux notes'")" STUB_ATASK_OUTBOUND="$exempt")" 'localmux'
}

# The always-words file and its names are made up.
test_outbound_always_words_apply_in_exempt_repos() {
  repo || return 1
  printf '# made-up names\nZorblax Quint\n\n  架空太郎  \n' >always.txt
  local cfg out
  cfg="$(outbound_json localmux '' Me/Repo '')"$',\n      "always_words_file": "'"$PWD/always.txt"'"'
  out=$(og "$(sh_in "gh pr create -t x --body 'Reviewed with zorblax quint, localmux [start]'")" STUB_ATASK_OUTBOUND="$cfg")
  denied "$out" 'always_words_file' 'line 2' 'exempt_repos does not lift' || return 1
  assert_not_contains "$out" 'orblax' || return 1
  assert_not_contains "$out" '\"localmux\"' || return 1
  passes "$(og "$(sh_in "gh pr create -t x --body 'Reviewed with the team, localmux [start]'")" STUB_ATASK_OUTBOUND="$cfg")" || return 1
  out=$(og "$(sh_in "gh pr create -t 'ＺＯＲＢＬＡＸ Ｑｕｉｎｔ' --body '架空太郎さんと確かめた'")" STUB_ATASK_OUTBOUND="$cfg")
  denied "$out" 'line 2, line 4' || return 1
  assert_not_contains "$out" '架空' || return 1
  passes "$(og "$(sh_in "gh pr create -t x --body '# made-up names'")" STUB_ATASK_OUTBOUND="$cfg")" || return 1
  denied "$(og "$(sh_in "git commit -m 'Pair with Zorblax Quint'")" STUB_ATASK_OUTBOUND="$cfg")" 'line 2' || return 1
  commit 'Pair with 架空太郎' || return 1
  denied "$(og "$(sh_in "git push origin main")" STUB_ATASK_OUTBOUND="$cfg")" 'line 4' || return 1
  denied "$(og "$(tool WebSearch '{"query":"zorblax quint"}')" STUB_ATASK_OUTBOUND="$cfg")" 'line 2' || return 1
  # a path under the home directory
  cfg="$(outbound_json '' '' '' '')"$',\n      "always_words_file": "~/always.txt"'
  denied "$(og "$(sh_in "gh issue create -t x -b 'Zorblax Quint'")" STUB_ATASK_OUTBOUND="$cfg" HOME="$PWD")" 'line 2' || return 1
  # no file: nothing changes
  cfg="$(outbound_json localmux '' Me/Repo '')"$',\n      "always_words_file": "'"$PWD/missing.txt"'"'
  passes "$(og "$(sh_in "gh pr create -t x --body 'Reviewed with Zorblax Quint, localmux'")" STUB_ATASK_OUTBOUND="$cfg")" || return 1
  denied "$(og "$(sh_in "gh pr create -R other/x -t x --body 'Zorblax Quint, localmux'")" STUB_ATASK_OUTBOUND="$cfg")" '\"localmux\"'
}

test_outbound_other_clients() {
  repo || return 1
  denied "$(og "$(sh_in "curl -X POST https://api.example.com/x -d '{\"t\":\"atask-1234\"}'")")" 'atask-1234' || return 1
  denied "$(og "$(sh_in "curl https://hooks.example.com/x --data 'see #1234'")")" 'does not go to GitHub' || return 1
  printf '{"text": "localmux"}' >data.json
  denied "$(og "$(sh_in "curl https://api.example.com/x -d @data.json")")" 'localmux' || return 1
  passes "$(og "$(sh_in "curl -s http://localhost:3000/api -d 'atask-1234'")")" || return 1
  denied "$(og "$(sh_in "linear issue create --title 'atask-1234'")")" 'atask-1234' || return 1
  denied "$(og "$(sh_in "jira issue create -s '#1234 の件'")")" '#1234' || return 1
  printf '# x\n\nadded in atask-5\n' >README.md && printf '{"name":"x"}' >package.json
  denied "$(og "$(sh_in "npm publish")")" 'atask-5' || return 1
  passes "$(og "$(sh_in "npm publish --dry-run")")"
}

test_outbound_tools() {
  repo || return 1
  denied "$(og "$(tool mcp__claude_ai_Gmail__send_message '{"subject":"x","body":"atask-1234"}')")" 'the MCP tool' || return 1
  denied "$(og "$(tool mcp__notion__create_page '{"blocks":[{"text":"#1234 follow-up"}]}')")" '#1234' || return 1
  passes "$(og "$(tool mcp__linear__create_issue '{"title":"Fix the log","description":"#12 again"}')")" || return 1
  passes "$(og "$(tool mcp__playwright__browser_type '{"text":"atask-1234"}')")" || return 1
  passes "$(og "$(tool mcp__github__create_issue '{"owner":"me","repo":"repo","body":"#1234 again"}')" STUB_GH_ISSUES="me/repo:1234")" || return 1
  denied "$(og "$(tool mcp__github__create_issue '{"owner":"me","repo":"repo","body":"#1234 again"}')")" '#1234' || return 1
  denied "$(og "$(tool WebSearch '{"query":"atask-1234 status"}')")" 'a web search' || return 1
  passes "$(og "$(tool WebSearch '{"query":"localmux terminal docs"}')")" || return 1
  passes "$(og "$(tool WebFetch '{"url":"http://localhost:3000/_memo/","prompt":"x"}')")" || return 1
  printf '<p>made in _memo/x</p>' >page.html && printf '<p>ok</p>' >ok.html
  denied "$(og "$(tool Artifact '{"file_path":"page.html","icon":"chart"}')")" '_memo/' || return 1
  passes "$(og "$(tool Artifact '{"file_path":"ok.html"}')")" || return 1
  passes "$(og "$(tool Artifact '{"action":"read","url":"https://claude.ai/artifact/x"}')")" || return 1
  denied "$(og "$(tool ArtifactData '{"action":"set","data":{"note":"atask-1"}}')")" 'atask-1' || return 1
  passes "$(og "$(tool Write '{"file_path":"x","content":"atask-1234"}')")"
}

test_outbound_can_be_turned_off_and_lets_unclear_calls_through() {
  repo || return 1
  passes "$(og "$(sh_in "gh issue create -t atask-1 -b x")" CLAUDE_PLUGIN_OPTION_OUTBOUND_GUARD=false)" || return 1
  passes "$(og 'not json')" || return 1
  passes "$(printf '%s' "$(sh_in "gh issue create -t atask-1 -b x")" | env PATH="$(base_path)" "$AGENT" outbound-guard)"
}

test_outbound_reason_shows_the_rule_and_the_part() {
  repo || return 1
  local out
  out=$(og "$(sh_in "gh issue create -t x -b 'これは長い説明の文です。これは長い説明の文です。atask-1234 の続きとして直します。'")")
  denied "$out" '[item] atask item number' 'in: …' 'atask-1234 の続き' || return 1
  printf '%s' "$out" | iconv -f UTF-8 -t UTF-8 >/dev/null 2>&1 || fail "the reason is not valid UTF-8: $out"
}

test_outbound_records_denials() {
  repo || return 1
  local fake=made-up-value eq='='
  local cmd="gh issue create -t x -b 'follows atask-1234 TOKEN$eq$fake'" log="$PWD/state/claude-hooks/denials.jsonl"
  local env=(XDG_STATE_HOME="$PWD/state" CLAUDE_PROJECT_DIR="$PWD")

  denied "$(og "$(sh_in "$cmd")" "${env[@]}")" 'atask-1234' || return 1
  [ ! -e "$log" ] || fail "a log was made without the directory" || return 1
  mkdir -p "$PWD/state/claude-hooks"
  denied "$(og "$(sh_in "$cmd")" XDG_STATE_HOME="$PWD/state" CLAUDE_PROJECT_DIR=)" 'atask-1234' || return 1
  [ ! -e "$log" ] || fail "recorded outside a Claude Code hook" || return 1
  denied "$(og "$(sh_in "$cmd")" "${env[@]}")" 'atask-1234' || return 1
  local line
  line=$(cat "$log")
  assert_contains "$line" '"hook":"atask-outbound-guard","decision":"deny","rule":"item","agent":"claude","role":"worker"' || return 1
  assert_contains "$line" "TOKEN$eq<REDACTED>" || return 1
  case $line in *"$fake"*) fail "the secret is in the log: $line" || return 1 ;; esac
  passes "$(og "$(sh_in "gh issue create -t x -b ok")" "${env[@]}")" || return 1
  assert_eq 1 "$(($(wc -l <"$log")))" "one line for one denial"
}

test_outbound_records_no_always_word() {
  repo || return 1
  printf 'Taro Yamada\n' >always.txt
  local cfg out
  cfg="$(outbound_json '' '' '' '')"$',\n      "always_words_file": "'"$PWD/always.txt"'"'
  mkdir -p state/claude-hooks
  out=$(og "$(sh_in "gh issue create -t x -b 'ask Taro Yamada about atask-1234'")" \
    XDG_STATE_HOME="$PWD/state" CLAUDE_PROJECT_DIR="$PWD" STUB_ATASK_OUTBOUND="$cfg")
  denied "$out" '[item]' '[always]' || return 1
  case $out$(cat state/claude-hooks/denials.jsonl) in *Yamada*) fail "the always-word is shown: $out" || return 1 ;; esac
}
