# shellcheck shell=bash
# atask-agent setup-render: builds .atask/config.toml and .atask/roles/*.md
# from the plugin's templates (used by /atask:setup).
#
# Nothing is overwritten silently: a file that exists and differs is shown as a
# diff and nothing is written (exit 3) unless --overwrite is given. A config.toml
# that only holds comments (what `atask init` writes) counts as empty.

setup_usage() {
  cat <<'EOF'
Usage: atask-agent setup-render --kind solo|team --out DIR [options]

Writes DIR/config.toml and DIR/roles/<kind>.md (DIR is the .atask directory).

Options:
  --kind solo|team        solo: coordinator + worker; team: also designer
  --out DIR               the .atask directory to write into (must exist)
  --coordinator NAME      the coordinator's assignee name (default: lead)
  --user NAME             the human's assignee name (default: user)
  --guard-label LABEL     a guard label; repeat for several. Without it no item is guarded
  --default-role ROLE     role of a session started without one (default: coordinator)
  --no-roles              write config.toml only
  --overwrite             write over files that exist and differ
  -h, --help              show this help

Exit status: 0 written (or already up to date), 1 error, 2 bad usage,
3 an existing file differs (the diff is printed and nothing is written).
EOF
}

# setup_check_name <what> <value>: a name that is safe in TOML and in role-file front matter.
setup_check_name() {
  case "$2" in
    '') echo "atask-agent: $1 must not be empty" >&2; return 1 ;;
    *[\"\\\#\'\`,]* | *$'\n'* | *$'\t'* | *$'\r'* | ' '* | *' ')
      echo "atask-agent: $1 has a character that is not allowed (quotes, backslash, #, comma, tab, newline, leading or trailing space): $2" >&2
      return 1
      ;;
  esac
}

# setup_render_config <kind> <default_role> <coordinator> <labels_toml> <labels_text> <user>
setup_render_config() {
  local tpl="$ATASK_AGENT_ROOT/templates/config/$1.toml"
  local keep_guard=0
  [ -n "$4" ] && keep_guard=1
  awk -v keep="$keep_guard" '
    /\{\{GUARD_BEGIN\}\}/ { skip = !keep; next }
    /\{\{GUARD_END\}\}/ { skip = 0; next }
    !skip { print }
  ' "$tpl" |
    SETUP_A=$2 SETUP_B=$3 SETUP_C=$4 SETUP_D=$5 SETUP_E=$6 awk '
      function rep(line, ph, val,   out, i) {
        out = ""
        while ((i = index(line, ph)) > 0) {
          out = out substr(line, 1, i - 1) val
          line = substr(line, i + length(ph))
        }
        return out line
      }
      {
        $0 = rep($0, "{{DEFAULT_ROLE}}", ENVIRON["SETUP_A"])
        $0 = rep($0, "{{COORDINATOR}}", ENVIRON["SETUP_B"])
        $0 = rep($0, "{{GUARD_LABELS}}", ENVIRON["SETUP_C"])
        $0 = rep($0, "{{GUARD_TEXT}}", ENVIRON["SETUP_D"])
        $0 = rep($0, "{{USER}}", ENVIRON["SETUP_E"])
        print
      }
    '
}

# setup_render_role <kind> <coordinator> <user>: the role template with the names filled in.
setup_render_role() {
  SETUP_COORD=$2 SETUP_USER=$3 awk -v kind="$1" '
    function setval(line, key, val,   rest) {
      rest = ""
      if (match(line, /[ \t]+#.*$/)) rest = substr(line, RSTART)
      return key ": " val rest
    }
    NR == 1 && $0 == "---" { fm = 1; print; next }
    fm && $0 == "---" { fm = 0; print; next }
    fm && /^coordinator[ \t]*:/ { print setval($0, "coordinator", ENVIRON["SETUP_COORD"]); next }
    fm && /^user[ \t]*:/ { print setval($0, "user", ENVIRON["SETUP_USER"]); next }
    fm && kind == "coordinator" && /^assignee[ \t]*:/ { print setval($0, "assignee", ENVIRON["SETUP_COORD"]); next }
    { print }
  ' "$ATASK_AGENT_ROOT/templates/roles/$1.md"
}

# setup_only_comments <file>: true when the file has no line besides comments and blanks.
setup_only_comments() {
  ! grep -qvE '^[[:space:]]*(#.*)?$' "$1"
}

setup_main() {
  local kind="" out="" coordinator=lead user=user default_role=coordinator
  local no_roles=0 overwrite=0 labels=()
  while [ $# -gt 0 ]; do
    case "$1" in
      --kind) kind=${2-}; shift 2 || { setup_usage >&2; return 2; } ;;
      --out) out=${2-}; shift 2 || { setup_usage >&2; return 2; } ;;
      --coordinator) coordinator=${2-}; shift 2 || { setup_usage >&2; return 2; } ;;
      --user) user=${2-}; shift 2 || { setup_usage >&2; return 2; } ;;
      --guard-label) labels+=("${2-}"); shift 2 || { setup_usage >&2; return 2; } ;;
      --default-role) default_role=${2-}; shift 2 || { setup_usage >&2; return 2; } ;;
      --no-roles) no_roles=1; shift ;;
      --overwrite) overwrite=1; shift ;;
      -h | --help) setup_usage; return 0 ;;
      *) echo "atask-agent: setup-render: unknown option: $1" >&2; setup_usage >&2; return 2 ;;
    esac
  done

  case "$kind" in
    solo | team) ;;
    *) echo "atask-agent: setup-render: --kind must be solo or team" >&2; return 2 ;;
  esac
  [ -n "$out" ] || { echo "atask-agent: setup-render: --out is required" >&2; return 2; }
  [ -d "$out" ] || { echo "atask-agent: setup-render: $out is not a directory (run atask init first)" >&2; return 1; }
  is_kind "$default_role" || { echo "atask-agent: setup-render: --default-role must be coordinator, worker or designer" >&2; return 2; }
  if [ "$kind" = solo ] && [ "$default_role" = designer ]; then
    echo "atask-agent: setup-render: a solo setup has no designer role" >&2
    return 2
  fi
  setup_check_name "--coordinator" "$coordinator" || return 2
  setup_check_name "--user" "$user" || return 2
  # Each is a name of its own in [assignees.names].
  local sessions=worker
  [ "$kind" = team ] && sessions="worker designer"
  local name
  for name in $sessions "$user"; do
    [ "$coordinator" != "$name" ] && continue
    echo "atask-agent: setup-render: --coordinator must differ from --user and from $sessions (each is an assignee name of its own)" >&2
    return 2
  done
  for name in $sessions; do
    [ "$user" != "$name" ] && continue
    echo "atask-agent: setup-render: --user must differ from $sessions (the sessions' assignee names)" >&2
    return 2
  done

  local label labels_toml="" labels_text=""
  for label in ${labels[@]+"${labels[@]}"}; do
    setup_check_name "--guard-label" "$label" || return 2
    case "$label" in *[[:space:]]*) echo "atask-agent: a guard label must not contain spaces: $label" >&2; return 2 ;; esac
    labels_toml="${labels_toml:+$labels_toml, }\"$label\""
    labels_text="${labels_text:+$labels_text, }$label"
  done

  local stage
  stage=$(mktemp -d "${TMPDIR:-/tmp}/atask-setup.XXXXXX") || return 1
  mkdir -p "$stage/roles"
  setup_render_config "$kind" "$default_role" "$coordinator" "$labels_toml" "$labels_text" "$user" >"$stage/config.toml"

  local kinds=(coordinator worker)
  [ "$kind" = team ] && kinds=(coordinator designer worker)
  local k
  if [ "$no_roles" -eq 0 ]; then
    for k in "${kinds[@]}"; do
      setup_render_role "$k" "$coordinator" "$user" >"$stage/roles/$k.md"
      local size
      size=$(wc -m <"$stage/roles/$k.md" | tr -d ' ')
      if [ "$size" -ge 10000 ]; then
        echo "atask-agent: setup-render: roles/$k.md is $size characters; Claude Code cuts hook output at 10,000" >&2
        rm -rf "$stage"
        return 1
      fi
    done
  fi

  # Compare with what is there.
  local rel files=(config.toml) conflicts=0
  if [ "$no_roles" -eq 0 ]; then
    for k in "${kinds[@]}"; do files+=("roles/$k.md"); done
  fi
  for rel in "${files[@]}"; do
    local target="$out/$rel"
    [ -e "$target" ] || continue
    cmp -s "$target" "$stage/$rel" && continue
    [ "$rel" = config.toml ] && setup_only_comments "$target" && continue
    if [ "$overwrite" -eq 0 ]; then
      echo "differs: $rel"
      diff -u --label "current/$rel" --label "new/$rel" "$target" "$stage/$rel"
      conflicts=1
    fi
  done
  if [ "$conflicts" -ne 0 ]; then
    echo "atask-agent: nothing was written. Review the diff, then run again with --overwrite (or --no-roles to keep your role files)." >&2
    rm -rf "$stage"
    return 3
  fi

  mkdir -p "$out/roles" 2>/dev/null
  for rel in "${files[@]}"; do
    local target="$out/$rel"
    if [ -e "$target" ] && cmp -s "$target" "$stage/$rel"; then
      echo "unchanged: $rel"
    else
      cp "$stage/$rel" "$target" || { rm -rf "$stage"; return 1; }
      echo "wrote: $rel"
    fi
  done
  rm -rf "$stage"
}
