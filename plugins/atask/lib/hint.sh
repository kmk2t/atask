# shellcheck shell=bash
# atask-agent inbox-hint: one line for a coordinator session's prompt
# (UserPromptSubmit hook): how many items wait for it. Anything else — not a
# coordinator, nothing waiting, atask missing, the option off — prints nothing.
# It never fails the session.

hint_main() {
  option_enabled INBOX_HINT || return 0
  command -v atask >/dev/null 2>&1 || return 0

  local json role workspace role_file
  json=$(atask config show --format json 2>/dev/null) || return 0
  role=$(json_top_string "$json" role)
  workspace=$(json_top_string "$json" workspace)
  [ -n "$role" ] || return 0
  role_file=$(role_file_for "$workspace" "$role")
  [ -n "$role_file" ] && [ -f "$role_file" ] || return 0
  [ "$(frontmatter_get "$role_file" kind)" = coordinator ] || return 0
  local assignee
  assignee=$(frontmatter_get "$role_file" assignee)
  [ -n "$assignee" ] || return 0

  local waiting review
  waiting=$(hint_count waiting "$assignee") || return 0
  review=$(hint_count review "$assignee") || return 0
  [ $((waiting + review)) -gt 0 ] || return 0
  printf 'atask: %s waiting for your reply, %s waiting for your check (/atask:inbox)\n' "$waiting" "$review"
  return 0
}

# hint_count <status> <assignee>: items in that status for the assignee,
# leaving out the ones already marked seen.
hint_count() {
  atask ls -s "$1" -a "$2" --format tsv 2>/dev/null |
    awk -F '\t' '{ n = split($6, l, ","); seen = 0; for (i = 1; i <= n; i++) if (l[i] == "seen") seen = 1; if (!seen) c++ } END { print c + 0 }'
}
