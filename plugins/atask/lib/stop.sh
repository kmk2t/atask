# shellcheck shell=bash
# atask-agent stop: the Stop hook for worker and designer sessions. When the
# session is about to end without having reported (done, blocker, question,
# request, handoff), block once and ask for a report. It never fails the session:
# anything unclear means "let it stop" (exit 0 with no output).

# Kinds of report that count. `atask post <name>` creates an item labelled <name>.
STOP_REPORTS="done blocker question request handoff"

# stop_input_bool <json> <key>: true when "key": true is in the hook input.
stop_input_true() {
  printf '%s' "$1" | grep -Eq "\"$2\"[[:space:]]*:[[:space:]]*true"
}

stop_input_string() {
  printf '%s' "$1" | sed -n "s/.*\"$2\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" | head -n 1
}

# stop_role_kind <role> <workspace>: worker, designer, coordinator or "".
stop_role_kind() {
  local role=$1 workspace=$2 file=""
  if [ -n "$workspace" ] && [ -f "$workspace/roles/$role.md" ]; then
    file="$workspace/roles/$role.md"
  elif is_kind "$role"; then
    file="$ATASK_AGENT_ROOT/templates/roles/$role.md"
  fi
  [ -n "$file" ] && [ -f "$file" ] || return 0
  frontmatter_get "$file" kind
}

# stop_thread <thread from atask>: the thread, like `context` decides it.
stop_thread() {
  local thread=$1 top
  if [ -z "$thread" ]; then
    if top=$(git rev-parse --show-toplevel 2>/dev/null) && [ -n "$top" ]; then
      thread=$(basename "$top")
    else
      thread=$(basename "$PWD")
    fi
  fi
  printf '%s' "$thread"
}

# stop_has_report <transcript> <thread>: did this session write a report?
# The transcript is the record of this session's commands; without one, any
# report item in the thread counts.
stop_has_report() {
  local transcript=$1 thread=$2 kind
  if [ -n "$transcript" ] && [ -f "$transcript" ]; then
    # Only tool calls count: the role instructions and skill texts in the
    # transcript also mention `atask post done`.
    local calls
    calls=$(grep -E '"type": ?"tool_use"' "$transcript")
    for kind in $STOP_REPORTS; do
      printf '%s\n' "$calls" | grep -Eq "atask[[:space:]]+post[[:space:]]+$kind([^A-Za-z0-9_-]|\$)" && return 0
    done
    return 1
  fi
  local labels
  labels=$(atask ls --thread "$thread" --all --format tsv 2>/dev/null | cut -f 6)
  for kind in $STOP_REPORTS; do
    printf '%s\n' "$labels" | grep -Eq "(^|,)$kind(,|\$)" && return 0
  done
  return 1
}

stop_main() {
  local input=""
  [ -t 0 ] || input=$(cat)

  # Switched off, or already blocked once in this turn: let it stop.
  case "${CLAUDE_PLUGIN_OPTION_STOP_GUARD:-true}" in false | FALSE | False | 0 | no) return 0 ;; esac
  stop_input_true "$input" stop_hook_active && return 0
  command -v atask >/dev/null 2>&1 || return 0

  local json role workspace thread kind
  json=$(atask config show --format json 2>/dev/null) || return 0
  role=$(json_top_string "$json" role)
  workspace=$(json_top_string "$json" workspace)
  [ -n "$role" ] || return 0
  kind=$(stop_role_kind "$role" "$workspace")
  case "$kind" in worker | designer) ;; *) return 0 ;; esac

  thread=$(stop_thread "$(json_top_string "$json" thread)")
  stop_has_report "$(stop_input_string "$input" transcript_path)" "$thread" && return 0

  thread=$(printf '%s' "$thread" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')
  local reason="You are ending the session without a report in thread '$thread'. Report before you finish: atask post done '<what you made>' (or blocker, question or request if you are stopped), then end. If this session really has nothing to report, say so in your final message and end again (this check runs only once)."
  printf '{"decision":"block","reason":"%s"}\n' "$reason"
  return 0
}
