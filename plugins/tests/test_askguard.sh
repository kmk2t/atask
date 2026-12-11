# shellcheck shell=bash
# atask-agent ask-guard (the PreToolUse hook for AskUserQuestion), against the atask stub.

# guard <stdin> [VAR=value ...]: run the hook with the stub atask on PATH.
guard() {
  local input=$1
  shift
  printf '%s' "$input" | env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_ASK_FORMAT_GUARD \
    PATH="$TESTS_DIR/stub:$(base_path)" STUB_ATASK_THREAD=th STUB_ATASK_ROLE=coordinator "$@" "$AGENT" ask-guard
}

GOOD_DESC="The deploy steps are done, so close this item and take it off the list of open work"
GOOD_DESC_JA="デプロイの手順が済んだので、この項目を閉じて棚卸しの一覧から外す"

# opt <label> <description>: one option as JSON.
opt() { printf '{"label":"%s","description":"%s"}' "$1" "$2"; }

# ask <multiSelect> <question> <option json>...: an AskUserQuestion payload with one question.
ask() {
  local multi=$1 question=$2 opts="" o
  shift 2
  for o in "$@"; do opts="${opts:+$opts,}$o"; done
  printf '{"tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"%s","header":"Check","multiSelect":%s,"options":[%s]}]}}' \
    "$question" "$multi" "$opts"
}

assert_denied() { # output rule
  assert_contains "$1" '"permissionDecision":"deny"' || return 1
  assert_contains "$1" "[$2]"
}

test_ask_guard_denies_a_label_that_starts_with_a_number() {
  local out
  out=$(guard "$(ask false "Close the stale items? Old work is still listed as open" \
    "$(opt '#2335 P5 deploy' "$GOOD_DESC")" "$(opt 'Keep' 'Keep it and ask again next time')")")
  assert_denied "$out" ref-lead || return 1
  assert_contains "$out" "in parentheses"
}

test_ask_guard_denies_a_question_that_starts_with_a_number() {
  local out
  out=$(guard "$(ask false '#2335 can be closed?' "$(opt Close "$GOOD_DESC")" "$(opt Keep "$GOOD_DESC")")")
  assert_denied "$out" ref-lead
}

test_ask_guard_denies_a_repo_prefixed_number() {
  local out
  out=$(guard "$(ask false "Close the stale items? Old work is still listed as open" \
    "$(opt 'configs#12 close it' "$GOOD_DESC")" "$(opt Keep 'Keep it and ask again next time')")")
  assert_denied "$out" ref-lead
}

test_ask_guard_denies_a_bracketed_number_in_japanese() {
  local out
  out=$(guard "$(ask false "古い項目を閉じてよいですか。済んだ作業が残っています" \
    "$(opt '【#2335】デプロイ' "$GOOD_DESC_JA")" "$(opt 残す 'そのまま残して次回また聞く')")")
  assert_denied "$out" ref-lead
}

test_ask_guard_denies_a_thin_description() {
  local out
  out=$(guard "$(ask false "Is the P5 deploy done? It looks finished, so it can be closed (#2335)" \
    "$(opt 'Close it' '#2335 P5 deploy')" "$(opt Keep 'Keep it and ask again next time')")")
  assert_denied "$out" thin-desc
}

test_ask_guard_denies_a_thin_question() {
  local out
  out=$(guard "$(ask false 'Stale: #2335 P5' "$(opt Close 'Do nothing special')" "$(opt Keep 'Do nothing special')")")
  assert_denied "$out" thin-desc
}

test_ask_guard_denies_a_thin_question_in_japanese() {
  local out
  out=$(guard "$(ask false '棚卸し #2335 P5' "$(opt 閉じる "$GOOD_DESC_JA")" "$(opt 残す "$GOOD_DESC_JA")")")
  assert_denied "$out" thin-desc
}

test_ask_guard_denies_a_multiselect_across_repos() {
  local out
  out=$(guard "$(ask true "Close these stale items? The work looks finished in both repos" \
    "$(opt '[configs] add the hook' "$GOOD_DESC")" "$(opt '[blog] post the draft' "$GOOD_DESC")")")
  assert_denied "$out" mixed-multi
}

test_ask_guard_denies_a_multiselect_across_repo_references() {
  local out
  out=$(guard "$(ask true "Close these stale items? The work looks finished in both repos" \
    "$(opt 'configs#12 the hook' "$GOOD_DESC")" "$(opt 'blog#7 the post' "$GOOD_DESC")")")
  assert_denied "$out" mixed-multi
}

test_ask_guard_names_each_violation_with_its_place() {
  local out
  out=$(guard "$(ask false 'Fine question about closing the finished deploy work (#1)' \
    "$(opt Close "$GOOD_DESC")" "$(opt '#2 thing' "$GOOD_DESC")")")
  assert_contains "$out" "question 1, option 2"
}

test_ask_guard_passes_a_plain_question_with_the_number_in_parentheses() {
  local out
  out=$(guard "$(ask false "The configs hook work is done and merged. Close it? (#3886)" \
    "$(opt 'Close (Recommended)' 'It is merged, so take it off the list of open work and close the session (#3886)')" \
    "$(opt Keep 'Keep it open and ask again next time, because more is planned')")")
  assert_eq "" "$out"
}

test_ask_guard_passes_options_without_a_number() {
  local out
  out=$(guard "$(ask false 'Change the repo visibility? Anyone will be able to see it' \
    "$(opt Approve 'Apply the change')" "$(opt Reject 'Leave it as it is')")")
  assert_eq "" "$out"
}

test_ask_guard_passes_a_multiselect_inside_one_repo() {
  local out
  out=$(guard "$(ask true "Close these configs items? Both have merged pull requests" \
    "$(opt '[configs] add the hook' "$GOOD_DESC")" "$(opt '[configs] tidy the docs' "$GOOD_DESC")")")
  assert_eq "" "$out"
}

test_ask_guard_denies_a_label_that_starts_with_atask_n() {
  local out
  out=$(guard "$(ask false "Close the stale items? Old work is still listed as open" \
    "$(opt 'atask-2335 P5 deploy' "$GOOD_DESC")" "$(opt 'Keep' 'Keep it and ask again next time')")")
  assert_denied "$out" ref-lead || return 1
  assert_contains "$out" "like (atask-1234)"
}

test_ask_guard_denies_a_question_that_starts_with_atask_n() {
  local q out
  for q in 'atask-2335 can be closed?' '[atask-2335] can be closed?' 'ATASK-2335 can be closed?'; do
    out=$(guard "$(ask false "$q" "$(opt Close "$GOOD_DESC")" "$(opt Keep "$GOOD_DESC")")")
    assert_denied "$out" ref-lead || return 1
  done
}

test_ask_guard_denies_a_bracketed_atask_n_in_japanese() {
  local out
  out=$(guard "$(ask false "古い項目を閉じてよいですか。済んだ作業が残っています" \
    "$(opt '【atask-2335】デプロイ' "$GOOD_DESC_JA")" "$(opt 残す 'そのまま残して次回また聞く')")")
  assert_denied "$out" ref-lead
}

test_ask_guard_denies_a_thin_description_with_atask_n() {
  local out
  out=$(guard "$(ask false "Is the P5 deploy done? It looks finished, so it can be closed (atask-2335)" \
    "$(opt 'Close it' 'atask-2335 P5 deploy')" "$(opt Keep 'Keep it and ask again next time')")")
  assert_denied "$out" thin-desc
}

test_ask_guard_denies_a_thin_question_with_atask_n() {
  local out
  out=$(guard "$(ask false '棚卸し atask-2335 P5' "$(opt 閉じる "$GOOD_DESC_JA")" "$(opt 残す "$GOOD_DESC_JA")")")
  assert_denied "$out" thin-desc
}

test_ask_guard_does_not_take_bracketed_atask_n_for_repos() {
  local out
  out=$(guard "$(ask true "Close these stale items? The work looks finished" \
    "$(opt '[atask-12] the hook' "$GOOD_DESC")" "$(opt '[atask-13] the post' "$GOOD_DESC")")")
  assert_denied "$out" ref-lead || return 1
  assert_not_contains "$out" "[mixed-multi]"
}

test_ask_guard_passes_atask_n_in_parentheses_at_the_end() {
  local out
  out=$(guard "$(ask false "The configs hook work is done and merged. Close it? (atask-3886)" \
    "$(opt 'Close (Recommended)' 'It is merged, so take it off the list of open work and close the session (atask-3886)')" \
    "$(opt Keep 'Keep it open and ask again next time, because more is planned')")")
  assert_eq "" "$out"
}

test_ask_guard_passes_other_roles_tools_and_broken_input() {
  local bad out
  bad=$(ask false '#1 ?' "$(opt '#1' '#1')")
  out=$(guard "$bad" STUB_ATASK_ROLE=worker)
  assert_eq "" "$out" "worker" || return 1
  out=$(guard "$bad" CLAUDE_PLUGIN_OPTION_ASK_FORMAT_GUARD=false)
  assert_eq "" "$out" "option off" || return 1
  out=$(guard '{"tool_name":"Bash","tool_input":{"command":"ls #1"}}')
  assert_eq "" "$out" "other tool" || return 1
  out=$(guard 'not json AskUserQuestion')
  assert_eq "" "$out" "broken input" || return 1
  out=$(guard "$bad" STUB_ATASK_FAIL=broken)
  assert_eq "" "$out" "atask failing"
}

test_ask_guard_is_registered_in_hooks_json() {
  local json
  json=$(cat "$PLUGIN_ROOT/hooks/hooks.json")
  assert_contains "$json" '"matcher": "AskUserQuestion"' || return 1
  assert_contains "$json" 'atask-agent\" ask-guard'
}
