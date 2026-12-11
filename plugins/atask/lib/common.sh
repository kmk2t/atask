# shellcheck shell=bash
# Helpers shared by the atask-agent subcommands. No jq or python: atask's
# JSON output is pretty-printed with one key per line, which sed can read.

# json_top_string <json> <key>: a top-level string value ("" for null or missing).
json_top_string() {
  printf '%s\n' "$1" | sed -n "s/^  \"$2\": \"\(.*\)\",\{0,1\}\$/\1/p" | head -n 1 | json_unescape
}

# json_thread_env <json>: the [thread] env setting of `atask config show --format json`.
json_thread_env() {
  printf '%s\n' "$1" | sed -n 's/^      "env": "\(.*\)",\{0,1\}$/\1/p' | head -n 1 | json_unescape
}

# json_unescape: undo the JSON escapes atask can emit in names and paths.
json_unescape() {
  sed -e 's/\\u003c/</g' -e 's/\\u003e/>/g' -e 's/\\u0026/\&/g' \
    -e 's/\\"/"/g' -e 's/\\\//\//g' -e 's/\\\\/\\/g'
}

# json_flatten [newline]: JSON on stdin -> "path<TAB>value" lines (paths joined
# with dots, array positions from 1). Strings are unescaped; a newline in a
# string becomes the given text (default a space) and a tab a space, so each
# value stays on one line.
json_flatten() {
  LC_ALL=C awk -v nl="${1- }" '
    BEGIN { RS = "\001"; depth = 0 }
    { buf = buf $0 "\n" }
    function path(   d, p) {
      p = ""
      for (d = 1; d <= depth; d++) p = p (d > 1 ? "." : "") (typ[d] == "o" ? key[d] : idx[d])
      return p
    }
    function emit(v) { gsub(/[\t\n]/, " ", v); print path() "\t" v }
    END {
      n = length(buf); i = 1; expectkey = 0
      while (i <= n) {
        c = substr(buf, i, 1)
        if (c == "{") { depth++; typ[depth] = "o"; key[depth] = ""; expectkey = 1; i++ }
        else if (c == "[") { depth++; typ[depth] = "a"; idx[depth] = 1; expectkey = 0; i++ }
        else if (c == "}" || c == "]") { depth--; expectkey = 0; i++ }
        else if (c == ",") { if (typ[depth] == "o") expectkey = 1; else idx[depth]++; i++ }
        else if (c == ":") { expectkey = 0; i++ }
        else if (c == "\"") {
          s = ""; i++
          while (i <= n) {
            c = substr(buf, i, 1)
            if (c == "\\") {
              e = substr(buf, i + 1, 1); i += 2
              if (e == "n") s = s nl
              else if (e == "t" || e == "r") s = s " "
              else if (e == "u") {
                h = tolower(substr(buf, i, 4)); i += 4
                s = s (h == "003c" ? "<" : h == "003e" ? ">" : h == "0026" ? "&" : h == "0027" ? "\047" : "?")
              }
              else s = s e
            } else if (c == "\"") { i++; break }
            else { s = s c; i++ }
          }
          if (depth > 0 && typ[depth] == "o" && expectkey) key[depth] = s
          else emit(s)
        }
        else if (c ~ /[ \t\r\n]/) { i++ }
        else {
          v = ""
          while (i <= n) { c = substr(buf, i, 1); if (c ~ /[,}\] \t\r\n]/) break; v = v c; i++ }
          emit(v)
        }
      }
    }
  '
}

# frontmatter_get <file> <key>: a value from the leading --- block of a role file.
frontmatter_get() {
  awk -v key="$2" '
    NR == 1 { if ($0 != "---") exit; next }
    $0 == "---" { exit }
    {
      line = $0
      sub(/[ \t]+#.*$/, "", line)
      if (match(line, "^" key "[ \t]*:[ \t]*")) {
        value = substr(line, RLENGTH + 1)
        sub(/[ \t]+$/, "", value)
        gsub(/^["\047]|["\047]$/, "", value)
        print value
        exit
      }
    }
  ' "$1"
}

# frontmatter_body <file>: the file without its leading --- block.
frontmatter_body() {
  awk '
    NR == 1 && $0 == "---" { infm = 1; next }
    infm && $0 == "---" { infm = 0; next }
    infm { next }
    { print }
  ' "$1" | sed -e '/./,$!d'
}

# shell_quote <text>: the text as one single-quoted shell word.
shell_quote() {
  printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}

is_kind() {
  case "$1" in
    coordinator | worker | designer) return 0 ;;
    *) return 1 ;;
  esac
}

# role_file_for <workspace> <role>: the role file for a role (the workspace's
# own, else the plugin default when the role is named after a kind). Prints
# nothing when there is none.
role_file_for() {
  if [ -n "$1" ] && [ -f "$1/roles/$2.md" ]; then
    printf '%s\n' "$1/roles/$2.md"
  elif is_kind "$2" && [ -f "$ATASK_AGENT_ROOT/templates/roles/$2.md" ]; then
    printf '%s\n' "$ATASK_AGENT_ROOT/templates/roles/$2.md"
  fi
}

# option_enabled <name>: false only when the user turned the plugin option
# off (CLAUDE_PLUGIN_OPTION_<NAME> is false, 0, no or off).
option_enabled() {
  local var="CLAUDE_PLUGIN_OPTION_$1" value
  value=$(printf '%s' "${!var:-}" | tr '[:upper:]' '[:lower:]')
  case "$value" in false | 0 | no | off) return 1 ;; esac
  return 0
}
