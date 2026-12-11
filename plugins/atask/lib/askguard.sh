# shellcheck shell=bash
# atask-agent ask-guard: the PreToolUse hook for AskUserQuestion in coordinator
# sessions. It denies a question that names work by ticket number only, or that
# mixes unrelated items in one multi-select, and says how to rewrite it.
# Anything unclear (not a coordinator, not AskUserQuestion, broken input, atask
# missing, the option off) lets the call through with no output.
#
# Rules (the ids appear in the reason):
#   ref-lead     the question or an option label starts with a ticket reference
#   thin-desc    a question or option that names a ticket has almost no other
#                text (a number and a short title only). Options without a
#                reference are not checked.
#   mixed-multi  a multi-select whose options start with different [repo] tags
#                or repo#N references
# The rules look at the shape (references, lengths, tags), not at wording, so
# they work in any language. When in doubt the call goes through.

ASK_MIN_BODY=20      # characters left in an option description once references are removed
ASK_MIN_QUESTION=25  # the same for a question that names a ticket

# ask_flatten: JSON on stdin -> "path<TAB>value" lines; a newline or tab in a
# string becomes a space (json_flatten in common.sh).
ask_flatten() { json_flatten " "; }

# ask_check: flattened lines on stdin -> one "rule<TAB>where<TAB>message" per violation.
ask_check() {
  LC_ALL=C awk -F '\t' -v minbody="$ASK_MIN_BODY" -v minq="$ASK_MIN_QUESTION" '
    BEGIN { aref = "[Aa][Tt][Aa][Ss][Kk]-[0-9]+" }
    # chars: length in characters of UTF-8 text (bytes minus continuation bytes)
    function chars(s) { gsub(/[\200-\277]/, "", s); return length(s) }
    function strip(s) {
      gsub(aref, "", s)
      gsub(/([A-Za-z0-9_.-]+)?#[0-9]+/, "", s)
      gsub(/、|。|・|（|）|【|】|：/, "", s)
      gsub(/[][ \t(){}:;,.!?_*"\047\/-]/, "", s)
      return s
    }
    function has_ref(s) { return s ~ /([A-Za-z0-9_.-]+)?#[0-9]+/ || s ~ aref }
    function lead_ref(s) { return s ~ /^ *(\[|\(|【|（)? *([A-Za-z0-9_.-]+)?#[0-9]+/ || s ~ ("^ *(\\[|\\(|【|（)? *" aref) }
    function group_of(s,   name, rest) {
      if (match(s, /^ *(\[|\(|【|（) *[A-Za-z0-9_.-]+/)) {
        name = substr(s, RSTART, RLENGTH); rest = substr(s, RSTART + RLENGTH)
        sub(/^ *(\[|\(|【|（) */, "", name)
        if (name ~ ("^" aref "$")) return ""
        if (rest ~ /^ *(\]|\)|】|）)/ && tolower(name) != "recommended") return tolower(name)
        return ""
      }
      if (match(s, /^ *[A-Za-z0-9_.-]+#[0-9]+/)) { name = substr(s, RSTART, RLENGTH); sub(/#.*/, "", name); gsub(/ /, "", name); return tolower(name) }
      return ""
    }
    $1 == "tool_name" { tool = $2 }
    {
      if (match($1, /^tool_input\.questions\.[0-9]+\.question$/)) { split($1, p, "."); q[p[3]] = $2; if (p[3] + 0 > nq) nq = p[3] + 0 }
      else if (match($1, /^tool_input\.questions\.[0-9]+\.multiSelect$/)) { split($1, p, "."); ms[p[3]] = $2 }
      else if (match($1, /^tool_input\.questions\.[0-9]+\.options\.[0-9]+\.label$/)) { split($1, p, "."); lab[p[3], p[5]] = $2; if (p[5] + 0 > no[p[3]]) no[p[3]] = p[5] + 0 }
      else if (match($1, /^tool_input\.questions\.[0-9]+\.options\.[0-9]+\.description$/)) { split($1, p, "."); dsc[p[3], p[5]] = $2; if (p[5] + 0 > no[p[3]]) no[p[3]] = p[5] + 0 }
    }
    END {
      if (tool != "AskUserQuestion") exit
      for (qi = 1; qi <= nq; qi++) {
        where = "question " qi
        text = q[qi]
        if (lead_ref(text)) print "ref-lead\t" where "\tthe question starts with a ticket number"
        else if (has_ref(text) && chars(strip(text)) < minq) print "thin-desc\t" where "\tthe question is only a ticket number and a short title"
        delete groups; ng = 0
        for (oi = 1; oi <= no[qi]; oi++) {
          l = lab[qi, oi]; d = dsc[qi, oi]; ow = where ", option " oi
          if (lead_ref(l)) print "ref-lead\t" ow "\tthe label starts with a ticket number"
          if (has_ref(l d) && chars(strip(d)) < minbody) print "thin-desc\t" ow "\tthe description is only a ticket number and a short title (it does not say what happens)"
          g = group_of(l)
          if (g != "" && !(g in groups)) { groups[g] = 1; ng++; names = names (names == "" ? "" : ", ") g }
        }
        if (ms[qi] == "true" && ng >= 2) print "mixed-multi\t" where "\ta multi-select mixes items of different repos or tags (" names ")"
        names = ""
      }
    }
  '
}

ASK_FIX="How to fix: write what the work is for and what happens if the human picks or closes it, in plain words, in the question and in each option description; put the ticket number at the end in parentheses, like (atask-1234). Do not put unrelated items in one multi-select: ask one question per group (same repo, same series, same goal), at most four questions per call."

ask_guard_main() {
  option_enabled ASK_FORMAT_GUARD || return 0
  [ -t 0 ] && return 0
  local input
  input=$(cat)
  case "$input" in *AskUserQuestion*) ;; *) return 0 ;; esac
  command -v atask >/dev/null 2>&1 || return 0

  local json role workspace role_file
  json=$(atask config show --format json 2>/dev/null) || return 0
  role=$(json_top_string "$json" role)
  workspace=$(json_top_string "$json" workspace)
  [ -n "$role" ] || return 0
  role_file=$(role_file_for "$workspace" "$role")
  [ -n "$role_file" ] && [ -f "$role_file" ] || return 0
  [ "$(frontmatter_get "$role_file" kind)" = coordinator ] || return 0

  local found
  found=$(printf '%s' "$input" | ask_flatten | ask_check) || return 0
  [ -n "$found" ] || return 0

  local lines reason
  lines=$(printf '%s\n' "$found" | awk -F '\t' '{ printf "- [%s] %s: %s\\n", $1, $2, $3 }')
  reason="ask-format-guard: rewrite the question before asking the human.\\n${lines}${ASK_FIX}"
  printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"%s"}}\n' "$reason"
  return 0
}
