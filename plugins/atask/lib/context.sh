# shellcheck shell=bash
# atask-agent context: what a session needs to know about atask when it starts.
# Run by the SessionStart hook; its stdout is added to the session's context.
# It never fails the session: problems become one line of advice and exit 0.

# Claude Code cuts hook output at 10,000 characters; stay below that.
CONTEXT_MAX_CHARS=${ATASK_AGENT_CONTEXT_MAX:-9500}

context_main() {
  if ! command -v atask >/dev/null 2>&1; then
    echo "atask plugin: the atask CLI is not on PATH, so no role instructions were loaded. Install atask (and run \`atask init\` in the project), then restart the session."
    return 0
  fi

  local json err_file
  err_file=$(mktemp "${TMPDIR:-/tmp}/atask-agent.XXXXXX") || err_file=/dev/null
  if ! json=$(atask config show --format json 2>"$err_file"); then
    local reason
    reason=$(head -n 1 "$err_file" 2>/dev/null)
    rm -f "$err_file"
    echo "atask plugin: \`atask config show\` failed (${reason:-no message}). Run \`atask init\` in the project or set ATASK_DB, then restart the session."
    return 0
  fi
  [ "$err_file" = /dev/null ] || rm -f "$err_file"

  local role thread workspace thread_env
  role=$(json_top_string "$json" role)
  thread=$(json_top_string "$json" thread)
  workspace=$(json_top_string "$json" workspace)
  thread_env=$(json_thread_env "$json")
  case "$thread_env" in
    '' | [!A-Za-z_]* | *[!A-Za-z0-9_]*) thread_env=ATASK_THREAD ;;
  esac

  # Thread: atask's own answer (env or [[thread.rules]]), else the git
  # worktree name, else the directory name. Exported for later Bash calls.
  local thread_note
  if [ -n "$thread" ]; then
    thread_note="from atask"
  else
    local top
    if top=$(git rev-parse --show-toplevel 2>/dev/null) && [ -n "$top" ]; then
      thread=$(basename "$top")
      thread_note="from the git worktree name"
    else
      thread=$(basename "$PWD")
      thread_note="from the directory name"
    fi
    case "$thread" in '' | / | .) thread=session ;; esac
    if [ -n "${CLAUDE_ENV_FILE:-}" ] &&
      printf 'export %s=%s\n' "$thread_env" "$(shell_quote "$thread")" >>"$CLAUDE_ENV_FILE" 2>/dev/null; then
      thread_note="$thread_note; $thread_env is exported for your Bash commands"
    else
      thread_note="$thread_note; $thread_env is NOT set, so pass --thread $(shell_quote "$thread") to atask post"
    fi
  fi

  # Role file: <workspace>/roles/<role>.md, else the plugin default when the
  # role is named after a kind. Never guess a kind for other roles.
  local role_file="" source_note kind="" assignee="" coordinator="" user=""
  if [ -n "$workspace" ] && [ -f "$workspace/roles/$role.md" ]; then
    role_file="$workspace/roles/$role.md"
    source_note="role file $role_file"
  elif is_kind "$role"; then
    role_file="$ATASK_AGENT_ROOT/templates/roles/$role.md"
    source_note="plugin default for $role; no ${workspace:-.atask}/roles/$role.md"
  fi

  local body=""
  if [ -n "$role_file" ] && [ -f "$role_file" ]; then
    kind=$(frontmatter_get "$role_file" kind)
    assignee=$(frontmatter_get "$role_file" assignee)
    coordinator=$(frontmatter_get "$role_file" coordinator)
    user=$(frontmatter_get "$role_file" user)
    body=$(frontmatter_body "$role_file")
  fi

  local out
  out="# atask: task management across sessions

atask is available. Use the atask CLI for reports, questions and handoffs between sessions.
- role: ${role:-(unknown)}"
  if [ -z "$role_file" ]; then
    out="$out
- kind: unknown. There is no role file for this role: create ${workspace:-.atask}/roles/${role:-<role>}.md (kind: coordinator, worker or designer) to get instructions for it."
  elif ! is_kind "$kind"; then
    out="$out
- kind: unknown. $role_file does not set kind to coordinator, worker or designer in its front matter, so no instructions were loaded."
    body=""
  else
    out="$out
- kind: $kind (instructions: $source_note)"
  fi
  out="$out
- thread: $thread ($thread_note)"
  [ -n "$assignee" ] && out="$out
- your assignee name: $assignee"
  [ -n "$coordinator" ] && out="$out
- your coordinator: $coordinator"
  [ -n "$user" ] && out="$out
- the human: $user"

  if [ -n "$body" ]; then
    out="$out

## Instructions for the $role role

$body"
  fi

  # Open handoffs go last and are never cut for the role file's sake: the
  # role part gives way instead.
  local handoffs="" handoffs_len=0 limit=$CONTEXT_MAX_CHARS
  handoffs=$(context_handoffs "$thread" "$kind")
  if [ -n "$handoffs" ]; then
    out="$out

$handoffs"
    handoffs_len=$((${#handoffs} + 2))
  fi

  if [ "${#out}" -gt "$limit" ]; then
    local note="

(Cut at $limit characters. Keep the role file shorter so all of it is loaded.)"
    if [ -n "$handoffs" ]; then
      local head=${out:0:$((${#out} - handoffs_len))}
      head=${head:0:$((limit - handoffs_len - ${#note}))}
      out="$head$note

$handoffs"
    else
      out="${out:0:$((limit - ${#note}))}$note"
    fi
  fi
  printf '%s\n' "$out"
  return 0
}

# context_handoffs <thread> <kind>: the open handoff items of the thread (a
# coordinator also reads the thread "coordinator"), with the text to close them.
# Prints nothing when there are none. At most 3000 characters of notes.
context_handoffs() {
  local thread=$1 kind=$2 threads="$1" t n rows text="" shown=0 total=0
  if [ "$kind" = coordinator ] && [ "$thread" != coordinator ]; then
    threads="$thread coordinator"
  fi
  for t in $threads; do
    rows=$(atask ls --thread "$t" -l handoff --format tsv 2>/dev/null) || continue
    # Empty tsv fields would collapse in `read`, so pick the numbers with awk
    # (column 1 is the number, column 6 the labels).
    local numbers
    numbers=$(printf '%s\n' "$rows" | awk -F '\t' '$1 ~ /^[0-9]+$/ && (","$6",") ~ /,handoff,/ { print $1 }')
    for n in $numbers; do
      total=$((total + 1))
      local item
      item=$(atask show "$n" 2>/dev/null) || continue
      if [ $((${#text} + ${#item})) -gt 3000 ]; then
        continue
      fi
      shown=$((shown + 1))
      text="$text
### handoff atask-$n (thread $t)

$item
"
    done
  done
  [ "$total" -gt 0 ] || return 0
  printf '## Handoff from the previous session\n'
  printf 'This thread has %s open handoff note(s). Read them and continue from there. Close each one you have read: `atask done <n> -m '"'"'handoff を受け取った'"'"'`.\n' "$total"
  if [ "$shown" -lt "$total" ]; then
    # shellcheck disable=SC2016
    printf '(Only %s fit here. Read the rest with `atask ls --thread %s -l handoff` and `atask show <n>`.)\n' "$shown" "$thread"
  fi
  printf '%s' "$text"
}
