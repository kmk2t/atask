# shellcheck shell=bash
# atask-agent outbound-guard: a PreToolUse hook that denies text sent to an
# outside service (GitHub, mail, documents, chat, other task trackers, web
# search) when it carries local work information, and says what to rewrite:
#
#   item     atask item numbers: atask-12, "atask #12", "atask 12"
#   ref      #N (4 or 5 digits, the form item numbers had before atask-N):
#            text that goes to GitHub may use it only for an issue or pull
#            request that exists in the target repository (asked with gh api);
#            any other text may not use it at all
#   thread   this session's thread name, when it is a composite name
#            (repo__task, a/b, a:b), not a plain word
#   label    the report labels: [start], [done] … (the [post] names)
#   word     [outbound] words and patterns of the atask config: what only the
#            user knows, such as local paths or tool names
#   always   the words of the local file that [outbound] always_words_file
#            names (one per line; blank lines and lines starting with # left
#            out), such as personal names: checked in every repository and
#            for every tool that is looked at, ignoring ASCII case and with
#            full-width ASCII read as ASCII. The reason names the line of the
#            file, never the word
#   file     atask item numbers that a git commit or push adds to a file
#            (only item numbers: the other kinds are common in documents)
#
# [outbound] exempt_repos lists repositories whose subject is this workflow:
# only item numbers, #N and the always-words are checked there. [outbound]
# skip_tools lists tool names (regular expressions) that are not looked at.
#
# Files are compared by their added and removed lines, so a line that is
# already in the repository never stops a commit: an item number counts only
# when the change adds it more often than it removes it (editing or moving a
# line with a number is fine). A form written as an example is let through
# when it has no digits (atask-<n>), when its line carries "outbound-guard:
# allow", or when the file has the git attribute outbound-guard=allow
# (.gitattributes).
#
# What is looked at (local reads are never checked):
#   Bash         only a command that writes outside: gh, git commit/push/tag,
#                curl and the like (not to localhost), task tracker and chat
#                CLIs, npm/pnpm/yarn/bun publish. Its words without local
#                paths, here-document bodies, files given with --body-file,
#                -F, --notes-file, --input, --file or @file, and for git push
#                the messages of commits that no remote has, and branch names.
#                For item numbers in files: the changes git commit takes (the
#                index; with -a, paths or a git add earlier in the same
#                command, the working tree too) and the commits git push
#                sends that no remote has (merges left out)
#   mcp__*       every string of the input except local paths
#   WebSearch, WebFetch   the query or URL: item numbers, #N and the thread
#   Artifact     a publish: title, description, label and the file
#   ArtifactData, ArtifactComments   writes: their strings and file
# Values made at run time ($VAR, $(...)) and requests sent from inside scripts
# cannot be seen. Anything unclear lets the call through.

OB_NL=$'\036'
OB_MAX_LOOKUPS=6
OB_READ_LIMIT=1000000
OB_HTTP_CLIS=" curl wget http https xh xhs "
OB_EXTERNAL_CLIS=" glab tea jira acli linear todoist trello asana notion slack clickup shortcut basecamp "
OB_OWN_NUMBERS=" glab tea "     # GitLab and Gitea: #N there is their own issue
OB_WRAPPERS=" env command sudo doas nohup time exec nice builtin "
OB_READ_ACTIONS=" read list open get query quickstart pin unpin delete watch unwatch "
OB_MAX_UNTRACKED=200
OB_MAX_ATTR=50

# item_scan(" text ") sets nitem, itext[k] (as written), inum[k] (the
# number), ist[k] and ilen[k] (where it starts, the character before it
# included, and its length).
# shellcheck disable=SC2016
OB_AWK_ITEM='
function item_init() {
  item = "[^a-z0-9_-]atask(-|[ \t]*(の[ \t]*)?((項目|番号|item|no\\.?)[ \t]*)?(#|＃)?[ \t]*)[0-9]+"
}
function version_or_file_name(after) {
  return after ~ /^[a-z0-9_]/ || after ~ /^\.[a-z0-9]/
}
function github_atask_ref(before, text) {
  return before == "/" && text ~ /^atask(#|＃)/
}
function item_scan(line,   low, off, rest, st, len) {
  nitem = 0; low = tolower(line); off = 0; rest = low
  while (match(rest, item)) {
    st = off + RSTART; len = RLENGTH; off += RSTART; rest = substr(low, off + 1)
    if (version_or_file_name(substr(low, st + len, 2))) continue
    if (github_atask_ref(substr(low, st, 1), substr(low, st + 1, len - 1))) continue
    nitem++; ist[nitem] = st; ilen[nitem] = len
    itext[nitem] = substr(line, st + 1, len - 1)
    inum[nitem] = itext[nitem]; sub(/^.*[^0-9]/, "", inum[nitem]); sub(/^0+/, "", inum[nitem])
  }
  return nitem
}
'

# ob_tokens: a shell command on stdin -> "w<TAB>word", "o<TAB>operator" and
# "h<TAB>here-document body" lines, quotes removed and newlines written as
# \036. Rough on purpose: it only has to find command names, options, paths
# and bodies; the text itself is checked whole.
ob_tokens() {
  LC_ALL=C awk '
    BEGIN { RS = "\001" }
    { s = s $0 }
    function flush() { if (inw) { gsub(/\n/, "\036", w); print "w\t" w; w = ""; inw = 0 } }
    function op(o) { flush(); print "o\t" o }
    END {
      n = length(s); i = 1; nh = 0
      while (i <= n) {
        c = substr(s, i, 1)
        if (c == "\047") {
          j = index(substr(s, i + 1), "\047")
          if (j == 0) { w = w substr(s, i + 1); i = n + 1 } else { w = w substr(s, i + 1, j - 1); i += j + 1 }
          inw = 1
        } else if (c == "\"") {
          i++
          while (i <= n) {
            d = substr(s, i, 1)
            if (d == "\\") { w = w substr(s, i + 1, 1); i += 2 }
            else if (d == "\"") { i++; break }
            else { w = w d; i++ }
          }
          inw = 1
        } else if (c == "\\") {
          if (substr(s, i + 1, 1) != "\n") { w = w substr(s, i + 1, 1); inw = 1 }
          i += 2
        } else if (c == " " || c == "\t") {
          flush(); i++
        } else if (c == "\n") {
          op(";"); i++
          for (k = 1; k <= nh; k++) {
            body = ""
            while (i <= n) {
              e = index(substr(s, i), "\n")
              line = e ? substr(s, i, e - 1) : substr(s, i)
              i = e ? i + e : n + 1
              t = line
              if (dash[k]) sub(/^\t+/, "", t)
              if (t == delim[k]) break
              body = body line "\036"
            }
            print "h\t" body
          }
          nh = 0
        } else if (substr(s, i, 2) == "<<" && substr(s, i, 3) != "<<<") {
          flush(); i += 2; dsh = 0
          if (substr(s, i, 1) == "-") { dsh = 1; i++ }
          while (substr(s, i, 1) == " " || substr(s, i, 1) == "\t") i++
          d = ""
          while (i <= n) {
            e = substr(s, i, 1)
            if (e ~ /[ \t\n;&|<>()]/) break
            if (e != "\047" && e != "\"" && e != "\\") d = d e
            i++
          }
          nh++; delim[nh] = d; dash[nh] = dsh
        } else if (c == "$" && substr(s, i + 1, 1) == "(") {
          op("$("); i += 2
        } else if (c ~ /[;&|()<>]/) {
          o = c; i++
          while (i <= n && length(o) < 2 && substr(s, i, 1) ~ /[;&|<>]/) { o = o substr(s, i, 1); i++ }
          op(o)
        } else {
          w = w c; inw = 1; i++
        }
      }
      flush()
    }
  '
}

# ob_path <word> <dir>: the word as a path (~ expanded, relative to dir).
ob_path() {
  case $1 in
    \~) printf '%s' "$HOME" ;;
    \~/*) printf '%s' "$HOME/${1#\~/}" ;;
    /*) printf '%s' "$1" ;;
    *) printf '%s' "$2/$1" ;;
  esac
}

# ob_is_local <word> <dir>: true when the word names a file or directory here.
# Such a word is an argument (a path to read, a directory to work in), not
# text that leaves the machine.
ob_is_local() {
  case $1 in "" | *"$OB_NL"*) return 1 ;; esac
  [ "${#1}" -le 1024 ] || return 1
  [ -e "$(ob_path "$1" "$2")" ]
}

# ob_add <text>: add text to check (\036 back to newlines).
ob_add() {
  printf '%s\n' "$1" | tr '\036' '\n' >>"$OB_TEXT"
}

# ob_add_file <word> <dir>: add the contents of a text file ("-" is the
# command's here-document, already added).
ob_add_file() {
  local f
  [ -n "$1" ] && [ "$1" != - ] || return 0
  f=$(ob_path "$1" "$2")
  [ -f "$f" ] && [ -r "$f" ] || return 0
  head -c "$OB_READ_LIMIT" "$f" | LC_ALL=C tr -d '\000' >>"$OB_TEXT"
  printf '\n' >>"$OB_TEXT"
}

# ob_git_repo <dir>: owner/repo of the GitHub remote of a checkout (upstream,
# then github, then origin, then the only one).
ob_git_repo() {
  local name url found="" n=0 r
  for name in $(git -C "$1" remote 2>/dev/null); do
    url=$(git -C "$1" remote get-url "$name" 2>/dev/null) || continue
    r=$(ob_github_repo "$url") || continue
    n=$((n + 1))
    case $name in
      upstream) printf '%s\n' "$r"; return 0 ;;
      github) found="1 $r" ;;
      origin) [ "${found%% *}" = 1 ] || found="2 $r" ;;
      *) [ -n "$found" ] || found="3 $r" ;;
    esac
  done
  case $found in
    1\ * | 2\ *) printf '%s\n' "${found#* }" ;;
    3\ *) [ "$n" -eq 1 ] && printf '%s\n' "${found#* }" ;;
  esac
  [ -n "$found" ]
}

# ob_github_repo <url or owner/repo>: owner/repo when it names a GitHub repository.
ob_github_repo() {
  local r
  r=$(printf '%s\n' "$1" | sed -n -E \
    -e 's#^(https?://|ssh://)?([^@/]+@)?(www\.|api\.)?github\.com[:/]+(repos/)?([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.-]+).*$#\5/\6#p' \
    -e 's#^([A-Za-z0-9][A-Za-z0-9-]*)/([A-Za-z0-9_.-]+)$#\1/\2#p' | head -n 1)
  r=${r%.git}
  [ -n "$r" ] && printf '%s\n' "$r"
}

ob_is_local_url() {
  printf '%s\n' "$1" | grep -qiE '^([a-z][a-z0-9+.-]*://)?([^/@]*@)?(localhost|127(\.[0-9]+){3}|0\.0\.0\.0|\[::1\]|[^/:]+\.localhost)(:[0-9]+)?(/|$)'
}

# ob_bash <command> <dir>: collect what a shell command sends outside. Sets
# OB_OUT (1 when something goes out), OB_MODE (github, other or skip) and
# OB_REPO, OB_DIR.
ob_bash() {
  local dir=$2 kind val i n
  local -a kinds=() vals=()
  while IFS=$'\t' read -r kind val; do
    kinds+=("$kind")
    vals+=("$val")
  done < <(printf '%s' "$1" | ob_tokens)
  n=${#kinds[@]}
  OB_OUT=0 OB_MODE=github OB_REPO="" OB_DIR=$dir
  local github=0 other=0 own=0
  local -a seg=()
  i=0
  while [ "$i" -le "$n" ]; do
    if [ "$i" -lt "$n" ] && [ "${kinds[$i]}" = w ]; then
      seg+=("${vals[$i]}")
    elif [ "$i" -lt "$n" ] && [ "${kinds[$i]}" = h ]; then
      ob_add "${vals[$i]}"
    elif [ "$i" -lt "$n" ] && [[ ${vals[$i]} =~ ^[0-9]*[\<\>] ]]; then
      : # a redirection: its target stays in the command's words
    else
      [ ${#seg[@]} -gt 0 ] && ob_segment "${seg[@]}"
      seg=()
    fi
    i=$((i + 1))
  done
  [ "$OB_OUT" = 1 ] || return 0
  if [ "$own" = 1 ] && [ "$github" = 0 ] && [ "$other" = 0 ]; then
    OB_MODE=skip
  elif [ "$other" = 1 ]; then
    OB_MODE=other
  fi
  [ -n "$OB_REPO" ] || OB_REPO=$(ob_git_repo "$dir")
  return 0
}

# ob_segment <word>...: one simple command (uses dir, github, other, own of ob_bash).
ob_segment() {
  local -a w=("$@")
  local k=0 name a j
  while [ "$k" -lt ${#w[@]} ]; do
    a=${w[$k]}
    if [[ $a =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] || [[ $OB_WRAPPERS == *" $a "* ]] || [[ $a == -* && $k -gt 0 && $OB_WRAPPERS == *" ${w[$((k - 1))]} "* ]]; then
      k=$((k + 1))
      continue
    fi
    break
  done
  [ "$k" -lt ${#w[@]} ] || return 0
  name=${w[$k]##*/}
  local -a args=()
  [ $((k + 1)) -lt ${#w[@]} ] && args=("${w[@]:$((k + 1))}")
  if [ "$name" = cd ]; then
    [ ${#args[@]} -eq 1 ] && dir=$(ob_path "${args[0]}" "$dir") && OB_DIR=$dir
    return 0
  fi
  local out=0 gdir=$dir
  case $name in
    gh)
      out=1 github=1
      ob_gh ${args[@]+"${args[@]}"}
      ;;
    git)
      j=0
      while [ "$j" -lt ${#args[@]} ]; do
        case ${args[$j]} in
          -C) gdir=$(ob_path "${args[$((j + 1))]:-.}" "$dir"); j=$((j + 2)) ;;
          -c | --git-dir | --work-tree | --namespace) j=$((j + 2)) ;;
          -*) j=$((j + 1)) ;;
          *) break ;;
        esac
      done
      case ${args[$j]:-} in
        add)
          OB_ADD=1 OB_ADD_DIR=$gdir
          for a in "${args[@]:$((j + 1))}"; do
            case $a in -*) ;; *) OB_ADD_PATHS+=("$a") ;; esac
          done
          ;;
        commit | push | tag)
          out=1 github=1
          ob_git "${args[$j]}" "$gdir" "${args[@]:$((j + 1))}"
          [ "$gdir" = "$dir" ] || OB_DIR=$gdir
          ;;
      esac
      ;;
    npm | pnpm | yarn | bun)
      if [[ " ${args[*]-} " == *" publish "* ]] && [[ " ${args[*]-} " != *" --dry-run "* ]]; then
        out=1 github=1
        for a in "$dir"/package.json "$dir"/[Rr][Ee][Aa][Dd][Mm][Ee]* "$dir"/[Cc][Hh][Aa][Nn][Gg][Ee][Ll][Oo][Gg]*; do
          ob_add_file "$a" /
        done
      fi
      ;;
    *)
      if [[ $OB_HTTP_CLIS == *" $name "* ]]; then
        ob_http ${args[@]+"${args[@]}"} && out=1
      elif [[ $OB_EXTERNAL_CLIS == *" $name "* ]]; then
        out=1
        if [[ $OB_OWN_NUMBERS == *" $name "* ]]; then own=1; else other=1; fi
      fi
      ;;
  esac
  [ "$out" = 1 ] || return 0
  OB_OUT=1
  for a in "${w[@]}"; do
    ob_is_local "$a" "$dir" || ob_add "$a"
  done
}

# ob_gh <arg>...: files and the target repository of a gh command.
ob_gh() {
  local -a a=("$@")
  local j=0 api=0 path="" v
  [ "${a[0]:-}" = api ] && api=1
  while [ "$j" -lt ${#a[@]} ]; do
    v=${a[$j]}
    case $v in
      -R | --repo) OB_REPO=$(ob_github_repo "${a[$((j + 1))]:-}"); j=$((j + 1)) ;;
      --repo=*) OB_REPO=$(ob_github_repo "${v#*=}") ;;
      -R?*) OB_REPO=$(ob_github_repo "${v#-R}") ;;
      --body-file | --notes-file | --input) ob_add_file "${a[$((j + 1))]:-}" "$dir"; j=$((j + 1)) ;;
      --body-file=* | --notes-file=* | --input=*) ob_add_file "${v#*=}" "$dir" ;;
      -F | --field)
        if [ "$api" = 1 ]; then
          case ${a[$((j + 1))]:-} in *=@*) ob_add_file "${a[$((j + 1))]#*=@}" "$dir" ;; esac
        else
          ob_add_file "${a[$((j + 1))]:-}" "$dir"
        fi
        j=$((j + 1))
        ;;
      --field=*@*) ob_add_file "${v#*=@}" "$dir" ;;
      -*) ;;
      *) [ "$api" = 1 ] && [ "$j" -gt 0 ] && [ -z "$path" ] && path=$v ;;
    esac
    j=$((j + 1))
  done
  if [ -z "$OB_REPO" ] && [ -n "$path" ]; then
    case ${path#/} in
      repos/\{*) ;;
      repos/*/*)
        v=${path#/}
        v=${v#repos/}
        OB_REPO=$(ob_github_repo "${v%%/*}/$(printf '%s' "${v#*/}" | cut -d/ -f1)")
        ;;
    esac
  fi
  return 0
}

# ob_diff <dir> <git subcommand> <arg>...: append its zero-context patch to
# $OB_DIFF.
ob_diff() {
  local d=$1 sub=$2
  shift 2
  git -C "$d" -c core.quotepath=false "$sub" --no-ext-diff --no-textconv --no-color \
    --src-prefix=a/ --dst-prefix=b/ -M -U0 "$@" 2>/dev/null | head -c "$OB_READ_LIMIT" >>"$OB_DIFF"
}

# ob_diff_untracked <dir> [path]...: untracked files (not ignored) under the
# paths, written as new files in $OB_DIFF.
ob_diff_untracked() {
  local d=$1 top f n=0
  shift
  top=$(git -C "$d" rev-parse --show-toplevel 2>/dev/null) || return 0
  while IFS= read -r -d '' f; do
    n=$((n + 1))
    [ "$n" -le "$OB_MAX_UNTRACKED" ] || break
    [ -f "$top/$f" ] && [ -r "$top/$f" ] || continue
    ob_is_text_file "$top/$f" || continue
    {
      printf 'diff --git a/%s b/%s\n+++ b/%s\n@@ -0,0 +1 @@\n' "$f" "$f" "$f"
      head -c "$OB_READ_LIMIT" "$top/$f" | sed 's/^/+/'
      printf '\n'
    } >>"$OB_DIFF"
  done < <(git -C "$d" ls-files -z --full-name --others --exclude-standard -- "$@" 2>/dev/null)
}

# ob_is_text_file <file>: true when the file is not empty and not binary.
ob_is_text_file() {
  LC_ALL=C grep -Iq . "$1" 2>/dev/null
}

# ob_commit_args <arg>...: the arguments of git commit -> OB_COMMIT_ALL (1
# with -a) and OB_COMMIT_PATHS (the paths it names).
ob_commit_args() {
  local v c rest j=0 all=0 dd=0
  local -a a=("$@") paths=()
  while [ "$j" -lt ${#a[@]} ]; do
    v=${a[$j]}
    if [ "$dd" = 1 ]; then
      paths+=("$v")
    else
      case $v in
        --) dd=1 ;;
        -a | --all) all=1 ;;
        -m | -F | -C | -c | -t | --message | --file | --reuse-message | --reedit-message | --template | \
          --author | --date | --fixup | --squash | --cleanup | --trailer | --pathspec-from-file) j=$((j + 1)) ;;
        --*) ;;
        -?*)
          rest=${v#-}
          while [ -n "$rest" ]; do
            c=${rest:0:1}
            rest=${rest:1}
            case $c in
              a) all=1 ;;
              m | F | C | c | t)
                [ -n "$rest" ] || j=$((j + 1))
                break
                ;;
              S | u) break ;;
            esac
          done
          ;;
        *) paths+=("$v") ;;
      esac
    fi
    j=$((j + 1))
  done
  OB_COMMIT_ALL=$all
  OB_COMMIT_PATHS=(${paths[@]+"${paths[@]}"})
}

# ob_commit_diff <dir> <arg>...: what git commit takes, into $OB_DIFF: the
# index, and with -a, paths or an earlier git add, the working tree.
ob_commit_diff() {
  local gdir=$1 base
  shift
  ob_commit_args "$@"
  base=HEAD
  git -C "$gdir" rev-parse -q --verify HEAD >/dev/null 2>&1 || base=$(git -C "$gdir" hash-object -t tree /dev/null 2>/dev/null) || return 0
  ob_diff "$gdir" diff --cached "$base"
  if [ "$OB_COMMIT_ALL" = 1 ]; then
    ob_diff "$gdir" diff "$base"
  elif [ ${#OB_COMMIT_PATHS[@]} -gt 0 ]; then
    ob_diff "$gdir" diff "$base" -- "${OB_COMMIT_PATHS[@]}"
  fi
  if [ "$OB_ADD" = 1 ]; then
    if [ ${#OB_ADD_PATHS[@]} -gt 0 ]; then
      ob_diff "$OB_ADD_DIR" diff "$base" -- "${OB_ADD_PATHS[@]}"
      ob_diff_untracked "$OB_ADD_DIR" "${OB_ADD_PATHS[@]}"
    else
      ob_diff "$OB_ADD_DIR" diff "$base"
      ob_diff_untracked "$OB_ADD_DIR"
    fi
  fi
  return 0
}

# ob_git <commit|push|tag> <dir> <arg>...
ob_git() {
  local sub=$1 gdir=$2 v b j=0 sha seen=" "
  shift 2
  local -a a=("$@")
  OB_DIFF_DIR=$gdir
  case $sub in
    commit)
      while [ "$j" -lt ${#a[@]} ]; do
        v=${a[$j]}
        case $v in
          -F | --file) ob_add_file "${a[$((j + 1))]:-}" "$gdir"; j=$((j + 1)) ;;
          --file=*) ob_add_file "${v#*=}" "$gdir" ;;
        esac
        j=$((j + 1))
      done
      git -C "$gdir" rev-parse --git-dir >/dev/null 2>&1 || return 0
      ob_commit_diff "$gdir" ${a[@]+"${a[@]}"}
      ;;
    push)
      git -C "$gdir" rev-parse --git-dir >/dev/null 2>&1 || return 0
      git -C "$gdir" log --format=%B -n 200 HEAD --not --remotes 2>/dev/null >>"$OB_TEXT"
      git -C "$gdir" symbolic-ref --short -q HEAD 2>/dev/null >>"$OB_TEXT"
      local -a refs=(HEAD)
      for v in ${a[@]+"${a[@]}"}; do
        case $v in -*) continue ;; esac
        b=${v#+}
        b=${b%%:*}
        [ -n "$b" ] || continue
        git -C "$gdir" rev-parse --verify -q "refs/heads/$b" >/dev/null 2>&1 || continue
        git -C "$gdir" log --format=%B -n 200 "refs/heads/$b" --not --remotes 2>/dev/null >>"$OB_TEXT"
        printf '%s\n' "$b" >>"$OB_TEXT"
        refs+=("refs/heads/$b")
      done
      for v in "${refs[@]}"; do
        sha=$(git -C "$gdir" rev-parse -q --verify "$v^{commit}" 2>/dev/null) || continue
        case $seen in *" $sha "*) continue ;; esac
        seen="$seen$sha "
        ob_diff "$gdir" log -p --no-merges --format= -n 200 "$sha" --not --remotes
      done
      ;;
  esac
  return 0
}

# ob_diff_items: a patch on stdin -> "path<TAB>found" for each item number
# the patch adds more often than it removes.
ob_diff_items() {
  LC_ALL=C awk "$OB_AWK_ITEM"'
    BEGIN { item_init() }
    /^diff --git / { hunk = 0; file = ""; next }
    !hunk && /^\+\+\+ / { file = substr($0, 5); sub(/^b\//, "", file); next }
    !hunk { if (/^@@/) hunk = 1; next }
    /^@@/ { next }
    /^\+/ {
      if (tolower($0) ~ /outbound-guard:[ \t]*allow/) next
      n = item_scan(" " substr($0, 2) " ")
      for (k = 1; k <= n; k++) { na++; afile[na] = file; atext[na] = itext[k]; anum[na] = inum[k] }
      next
    }
    /^-/ { n = item_scan(" " substr($0, 2) " "); for (k = 1; k <= n; k++) removed[inum[k]]++; next }
    /^\\/ { next }
    { hunk = 0 }
    END {
      for (i = 1; i <= na; i++) {
        if (removed[anum[i]] > 0) { removed[anum[i]]--; continue }
        s = afile[i] "\t" atext[i]
        if (!(s in seen)) { seen[s] = 1; print s }
      }
    }
  '
}

# ob_file_hits <dir>: "path<TAB>found" lines on stdin -> "file<TAB>found
# (path)" lines, without the paths that have the git attribute
# outbound-guard=allow.
ob_file_hits() {
  local top="" path found last="" allow=0 n=0
  top=$(git -C "$1" rev-parse --show-toplevel 2>/dev/null) || top=""
  while IFS=$'\t' read -r path found; do
    [ -n "$found" ] || continue
    if [ "$path" != "$last" ]; then
      last=$path allow=0
      n=$((n + 1))
      if [ -n "$top" ] && [ "$n" -le "$OB_MAX_ATTR" ] &&
        [ "$(git -C "$top" check-attr outbound-guard -- "$path" 2>/dev/null | sed 's/.*: outbound-guard: //')" = allow ]; then
        allow=1
      fi
    fi
    [ "$allow" = 1 ] || printf 'file\t%s (%s)\n' "$found" "$path"
  done
}

# ob_http <arg>...: false when every URL is on this machine. Adds @files and
# decides GitHub or not (uses github and other of ob_bash).
ob_http() {
  local v urls=0 local_only=1 gh_only=1 r
  for v in "$@"; do
    case $v in
      [a-zA-Z]*://* | localhost* | 127.*)
        urls=1
        if ob_is_local_url "$v"; then continue; fi
        local_only=0
        r=$(ob_github_repo "$v") || gh_only=0
        [ -n "$r" ] && [ -z "$OB_REPO" ] && OB_REPO=$r
        case $v in *://github.com* | *://api.github.com* | *://www.github.com*) ;; *) gh_only=0 ;; esac
        ;;
      @*) ob_add_file "${v#@}" "$dir" ;;
      *=@* | *=\<*) ob_add_file "${v#*=[@<]}" "$dir" ;;
      --post-file=* | --body-file=*) ob_add_file "${v#*=}" "$dir" ;;
    esac
  done
  [ "$urls" = 1 ] && [ "$local_only" = 1 ] && return 1
  if [ "$urls" = 1 ] && [ "$gh_only" = 1 ]; then github=1; else other=1; fi
  return 0
}

# ob_input_strings <flat> [skip-keys]: the tool_input strings of a flattened
# hook input, without local paths, one per line.
ob_input_strings() {
  local path val skip=" ${2:-} "
  while IFS=$'\t' read -r path val; do
    case $path in tool_input.*) ;; *) continue ;; esac
    [[ $skip == *" ${path#tool_input.} "* ]] && continue
    ob_is_local "$val" "$OB_DIR" || ob_add "$val"
  done <<<"$1"
}

# ob_value <flat> <path>: one value of a flattened hook input.
ob_value() {
  printf '%s\n' "$1" | awk -F '\t' -v p="$2" '$1 == p { sub(/^[^\t]*\t/, ""); print; exit }'
}

# ob_json_list <json> <key>: an [outbound] list of `atask config show --format json`.
ob_json_list() {
  printf '%s\n' "$1" | awk -v k="$2" '
    /^    "outbound": \{/ { inob = 1; next }
    inob && /^    \}/ { exit }
    inob && $0 ~ "^      \"" k "\": \\[$" { on = 1; next }
    on && /^      \]/ { exit }
    on { sub(/^ *"/, ""); sub(/",?$/, ""); print }
  ' | json_unescape
}

# ob_json_outbound_string <json> <key>: an [outbound] string of
# `atask config show --format json`.
ob_json_outbound_string() {
  printf '%s\n' "$1" | awk -v k="$2" '
    /^    "outbound": \{/ { inob = 1; next }
    inob && /^    \}/ { exit }
    inob && index($0, "      \"" k "\": \"") == 1 { s = substr($0, length(k) + 12); sub(/",?$/, "", s); print s; exit }
  ' | json_unescape
}

# ob_always_file <json>: the always-words file when it can be read.
ob_always_file() {
  local f
  f=$(ob_json_outbound_string "$1" always_words_file)
  case $f in
    \~/*) f=$HOME/${f#\~/} ;;
    /*) ;;
    *) return 0 ;;
  esac
  [ -f "$f" ] && [ -r "$f" ] && printf '%s\n' "$f"
  return 0
}

# ob_post_names <json>: the [post] names.
ob_post_names() {
  printf '%s\n' "$1" | sed -n 's/^        "name": "\(.*\)",\{0,1\}$/\1/p' | json_unescape
}

# ob_find <thread> <labels> <light> <exempt> <words file> <patterns file>
# [always-words file]: the text on stdin -> "kind<TAB>found" lines; refs are
# "ref<TAB><repo or empty><TAB><n><TAB>found", always-words "always<TAB>line <n>".
ob_find() {
  LC_ALL=C awk -v thread="$1" -v labels="$2" -v light="$3" -v exempt="$4" -v wf="$5" -v pf="$6" -v af="${7:-}" "$OB_AWK_ITEM"'
    # fold: full-width ASCII (U+FF01 to U+FF5E, three bytes each) to ASCII,
    # then ASCII lower case. fw_a and fw_b are the first two bytes they share.
    function fold_init(   fw, k) {
      fw = "！＂＃＄％＆＇（）＊＋，－．／０１２３４５６７８９：；＜＝＞？＠ＡＢＣＤＥＦＧＨＩＪＫＬＭＮＯＰＱＲＳＴＵＶＷＸＹＺ［＼］＾＿｀ａｂｃｄｅｆｇｈｉｊｋｌｍｎｏｐｑｒｓｔｕｖｗｘｙｚ｛｜｝～"
      for (k = 1; k <= 94; k++) fw_map[substr(fw, 3 * k - 2, 3)] = sprintf("%c", 32 + k)
      fw_a = substr(fw, 1, 2); fw_b = substr(fw, 280, 2)
    }
    function fold(s,   out, i, j, c) {
      out = ""
      while (1) {
        i = index(s, fw_a); j = index(s, fw_b)
        if (i == 0 || (j > 0 && j < i)) i = j
        if (i == 0) break
        c = substr(s, i, 3)
        out = out substr(s, 1, i - 1) ((c in fw_map) ? fw_map[c] : c)
        s = substr(s, i + 3)
      }
      return tolower(out s)
    }
    BEGIN {
      while ((getline l < wf) > 0) if (l != "") { nw++; word[nw] = l; lword[nw] = tolower(l) }
      while ((getline l < pf) > 0) if (l != "") pat[++np] = l
      if (af != "") {
        fold_init()
        while ((getline l < af) > 0) {
          an++
          sub(/\r$/, "", l); sub(/^[ \t]+/, "", l); sub(/[ \t]+$/, "", l)
          if (l != "" && substr(l, 1, 1) != "#") { na++; aword[na] = fold(l); aline[na] = an }
        }
      }
      nlab = split(labels, lab, " ")
      item_init()
      hash = "(#|＃)"
      xref = "[^A-Za-z0-9_./-][A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+" hash "[1-9][0-9][0-9][0-9][0-9]?"
      bref = "[^A-Za-z0-9_&/#]" hash "[1-9][0-9][0-9][0-9][0-9]?"
    }
    function report(s, at, len) { if (!(s in seen)) { seen[s] = 1; print s "\t" excerpt(at, len) } }
    function excerpt(at, len,   from, to, out) {
      if (at < 1 || withheld) return ""
      from = at - 30; if (from < 1) from = 1
      to = at + len + 30; if (to > length(line) + 1) to = length(line) + 1
      while (from < at && continuation(substr(line, from, 1))) from++
      while (to <= length(line) && continuation(substr(line, to, 1))) to++
      out = substr(line, from, to - from)
      gsub(/[\t\r\036]/, " ", out); sub(/^ +/, "", out); sub(/ +$/, "", out)
      return (from > 1 ? "…" : "") out (to <= length(line) ? "…" : "")
    }
    function continuation(c) { return c >= "\200" && c < "\300" }
    function spaces(k,   r) { r = ""; while (k-- > 0) r = r " "; return r }
    {
      line = " " $0 " "; low = tolower(line); masked = line
      withheld = 0
      if (na) {
        folded = fold(line)
        for (k = 1; k <= na; k++) if (index(folded, aword[k])) { withheld = 1; report("always\tline " aline[k], 0, 0) }
      }
      n = item_scan(line)
      for (k = 1; k <= n; k++) {
        report("item\t" itext[k], ist[k] + 1, length(itext[k]))
        masked = substr(masked, 1, ist[k]) spaces(ilen[k] - 1) substr(masked, ist[k] + ilen[k])
      }
      off = 0; rest = masked
      while (match(rest, xref)) {
        st = off + RSTART; len = RLENGTH; off += RSTART; rest = substr(masked, off + 1)
        if (substr(masked, st + len, 1) ~ /[A-Za-z0-9_]/) continue
        m = substr(masked, st + 1, len - 1)
        r = m; sub(/(#|＃).*/, "", r); num = m; sub(/.*(#|＃)/, "", num)
        report("ref\t" r "\t" num "\t" m, st + 1, len - 1)
      }
      off = 0; rest = masked
      while (match(rest, bref)) {
        st = off + RSTART; len = RLENGTH; off += RSTART; rest = substr(masked, off + 1)
        if (substr(masked, st + len, 1) ~ /[A-Za-z0-9_]/) continue
        m = substr(masked, st + 1, len - 1)
        num = m; sub(/.*(#|＃)/, "", num)
        report("ref\t-\t" num "\t" m, st + 1, len - 1)
      }
      if (exempt) next
      if (thread != "" && index(line, thread)) report("thread\t" thread, index(line, thread), length(thread))
      if (light) next
      for (k = 1; k <= nlab; k++) if (index(line, "[" lab[k] "]")) report("label\t[" lab[k] "]", index(line, "[" lab[k] "]"), length(lab[k]) + 2)
      for (k = 1; k <= nw; k++) if (index(low, lword[k])) report("word\t" word[k], index(low, lword[k]), length(lword[k]))
      for (k = 1; k <= np; k++) if (match(line, pat[k])) report("word\t" substr(line, RSTART, RLENGTH), RSTART, RLENGTH)
    }
  '
}

# ob_exists <owner/repo> <n>: 0 when #n is an issue or pull request there,
# 1 when it is not, 2 when that cannot be told.
ob_exists() {
  local out err rc
  err=$(mktemp "${TMPDIR:-/tmp}/atask-outbound.XXXXXX") || return 2
  out=$(gh api "repos/$1/issues/$2" --jq .number </dev/null 2>"$err")
  rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$2" ]; then
    rm -f "$err"
    return 0
  fi
  if grep -qE '404|Not Found' "$err"; then rc=1; else rc=2; fi
  rm -f "$err"
  return "$rc"
}

ob_reason() {
  printf '%s\n' "$2" | awk -F '\t' -v dest="$1" '
    BEGIN {
      norder = split("item file ref ref-unknown ref-other thread label word always", order, " ")
      what["item"] = "atask item number"
      fix["item"] = "remove it and say what the work is in plain words"
      what["file"] = "atask item number added to a file (atask items exist only on this machine, so nobody who reads the repository can follow it)"
      fix["file"] = "take it out of the file and say what the work is in plain words, or link the GitHub issue or pull request (its URL or owner/repo#N); before git push, commit the fix on top (no history rewrite needed). To show the form as an example, write a placeholder such as atask-<n>, put \"outbound-guard: allow\" on that line, or give the file the git attribute outbound-guard=allow in .gitattributes"
      what["ref"] = "#number that is not an issue or pull request of the target repository"
      fix["ref"] = "an atask item number: remove it and describe the work in plain words; a GitHub reference: check the number"
      what["ref-unknown"] = "#number that could not be checked against the target repository"
      fix["ref-unknown"] = "write a GitHub issue or pull request as its URL (https://github.com/<owner>/<repo>/issues/<n>); remove atask item numbers"
      what["ref-other"] = "#number in text that does not go to GitHub"
      fix["ref-other"] = "remove it and describe the work in plain words; write a GitHub issue or pull request as its URL"
      what["thread"] = "this session'"'"'s atask thread name"
      fix["thread"] = "remove it"
      what["label"] = "atask report label"
      fix["label"] = "say it in plain words (what was decided, what is done)"
      what["word"] = "local word from [outbound] in the atask config"
      fix["word"] = "remove it, or use a general word (a relative path inside the repository for a path)"
      what["always"] = "word from the file of [outbound] always_words_file in the atask config (checked in every repository, exempt ones too; the word itself is not shown)"
      fix["always"] = "remove it or say it in general terms (a role instead of a name)"
    }
    {
      if (($1, $2) in seen) next
      seen[$1, $2] = 1
      list[$1] = list[$1] (list[$1] == "" ? "" : ", ") ($1 == "always" ? $2 : "\"" $2 "\"")
      if ($3 != "" && shown[$1] < 3 && !(($1, "part", $3) in seen)) {
        seen[$1, "part", $3] = 1
        shown[$1]++
        parts[$1] = parts[$1] "    in: " $3 "\n"
      }
    }
    END {
      printf "outbound-guard: text that goes to %s carries local work information. Rewrite it and run again; do not work around this check.\n", dest
      for (k = 1; k <= norder; k++) if (order[k] in list) printf "- [%s] %s: %s -> %s\n%s", order[k], what[order[k]], list[order[k]], fix[order[k]], parts[order[k]]
      if ("always" in list) printf "Words of always_words_file are refused in every repository; exempt_repos does not lift them. "
      printf "If the text has to go out as it is, ask the human: a repository about this workflow can be listed in [outbound] exempt_repos of the atask config (only item numbers are checked there), or the plugin option outbound_guard can be turned off."
    }
  '
}

# ob_json_string <text>: the text as the inside of a JSON string.
ob_json_string() {
  printf '%s' "$1" | LC_ALL=C awk '
    BEGIN { RS = "\001" }
    { s = s $0 }
    END {
      gsub(/\\/, "\\\\", s); gsub(/"/, "\\\"", s); gsub(/\t/, "\\t", s); gsub(/\r/, "", s)
      gsub(/\n/, "\\n", s); gsub(/\036/, " ", s)
      printf "%s", s
    }
  '
}

ob_log_path() {
  if [ -n "${HOOK_DENY_LOG:-}" ]; then
    printf '%s\n' "$HOOK_DENY_LOG"
    return 0
  fi
  local d=${XDG_STATE_HOME:-$HOME/.local/state}/claude-hooks
  [ -d "$d" ] && printf '%s\n' "$d/denials.jsonl"
}

ob_scrub() {
  local t=$1
  [ -n "${HOME:-}" ] && t=${t//"$HOME"/"~"}
  t=$(printf '%s' "$t" | sed -E \
    -e 's/([A-Za-z0-9_]*(TOKEN|SECRET|PASSWORD|PASSWD|API_?KEY|ACCESS_?KEY|PRIVATE_?KEY|AUTH|token|secret|password|passwd|api_?key)[[:space:]]*[=:][[:space:]]*)[^[:space:]]+/\1<REDACTED>/g' \
    -e 's/(gh[pousr]_|github_(pat)_|sk-|xox[abprs]-|AKIA|npm_|glpat-)[A-Za-z0-9_-]{10,}/<REDACTED>/g' \
    -e 's/(Bearer[[:space:]]+)[A-Za-z0-9._~+\/=-]{16,}/\1<REDACTED>/g')
  [ "${#t}" -le "$2" ] || t="${t:0:$2}…"
  printf '%s' "$t"
}

ob_is_claude_hook() { [ -n "${CLAUDE_PROJECT_DIR:-}" ]; }

ob_record() {
  ob_is_claude_hook || return 0
  local log subject="" k rules entry
  log=$(ob_log_path) || return 0
  [ -n "$log" ] || return 0
  for k in command file_path url query; do
    subject=$(ob_value "$1" "tool_input.$k" | tr '\036' '\n')
    [ -z "$subject" ] || break
  done
  if [ -n "$6" ] && printf '%s\n' "$subject" | ob_find "" "" 1 1 /dev/null /dev/null "$6" | grep -q '^always'; then
    subject=""
  fi
  rules=$(printf '%s\n' "$2" | cut -f1 | grep . | sort -u | paste -sd, -)
  entry=$(printf '{"ts":"%s","hook":"atask-outbound-guard","decision":"deny","rule":"%s","agent":"claude","role":"%s","session":"%s","cwd":"%s","tool":"%s","subject":"%s","reason":"%s"}' \
    "$(date +%Y-%m-%dT%H:%M:%S%z | sed -E 's/([0-9]{2})$/:\1/')" \
    "$rules" \
    "$(ob_json_string "$7")" \
    "$(ob_json_string "$(ob_value "$1" session_id)")" \
    "$(ob_json_string "$(ob_scrub "$5" 600)")" \
    "$(ob_json_string "$4")" \
    "$(ob_json_string "$(ob_scrub "$subject" 600)")" \
    "$(ob_json_string "$(ob_scrub "$3" 1500)")")
  {
    mkdir -p "$(dirname "$log")" &&
      { [ "$(($(wc -c <"$log")))" -le 1048576 ] || mv -f "$log" "$log.1"; }
    printf '%s\n' "$entry" >>"$log"
  } 2>/dev/null
  return 0
}

outbound_guard_main() {
  option_enabled OUTBOUND_GUARD || return 0
  [ -t 0 ] && return 0
  command -v atask >/dev/null 2>&1 || return 0
  local input flat tool
  input=$(cat)
  flat=$(printf '%s' "$input" | json_flatten "$OB_NL")
  tool=$(ob_value "$flat" tool_name)
  [ -n "$tool" ] || return 0
  OB_DIR=$(ob_value "$flat" cwd)
  [ -n "$OB_DIR" ] || OB_DIR=$PWD

  # A Bash command that writes nothing outside is not checked at all.
  case $tool in
    Bash)
      printf '%s' "$(ob_value "$flat" tool_input.command)" | tr '\036' '\n' |
        grep -qE '(^|[^A-Za-z0-9_.-])(gh|git|curl|wget|https?|xhs?|glab|tea|jira|acli|linear|todoist|trello|asana|notion|slack|clickup|shortcut|basecamp|npm|pnpm|yarn|bun)([^A-Za-z0-9_.-]|$)' ||
        return 0
      ;;
    mcp__* | WebSearch | WebFetch | Artifact | ArtifactData | ArtifactComments) ;;
    *) return 0 ;;
  esac

  local tmp p
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/atask-outbound.XXXXXX") || return 0
  OB_TEXT=$tmp/text OB_DIFF=$tmp/diff
  : >"$OB_TEXT"
  : >"$OB_DIFF"
  OB_OUT=1 OB_MODE=other OB_REPO="" OB_DIFF_DIR=$OB_DIR OB_ADD=0 OB_ADD_DIR="" OB_ADD_PATHS=()
  local light=0 dest action file
  case $tool in
    Bash)
      ob_bash "$(ob_value "$flat" tool_input.command | tr '\036' '\n')" "$OB_DIR"
      dest="GitHub or another service (a shell command)"
      ;;
    mcp__*)
      ob_input_strings "$flat"
      dest="the MCP tool $tool"
      if printf '%s' "$tool" | grep -qi github; then
        OB_MODE=github
        OB_REPO=$(ob_github_repo "$(ob_value "$flat" tool_input.owner)/$(ob_value "$flat" tool_input.repo)") || OB_REPO=""
      fi
      ;;
    WebSearch)
      ob_add "$(ob_value "$flat" tool_input.query)"
      light=1 dest="a web search"
      ;;
    WebFetch)
      file=$(ob_value "$flat" tool_input.url)
      ob_is_local_url "$file" && OB_OUT=0
      ob_add "$file"
      light=1 dest="a web request"
      ;;
    Artifact)
      action=$(ob_value "$flat" tool_input.action)
      if [ "${action:-publish}" != publish ] || [ "$(ob_value "$flat" tool_input.asset)" = true ]; then
        OB_OUT=0
      else
        for p in title description label; do ob_add "$(ob_value "$flat" "tool_input.$p")"; done
        ob_add_file "$(ob_value "$flat" tool_input.file_path)" "$OB_DIR"
      fi
      dest="a published artifact"
      ;;
    ArtifactData | ArtifactComments)
      action=$(ob_value "$flat" tool_input.action)
      if [[ $OB_READ_ACTIONS == *" $action "* ]]; then
        OB_OUT=0
      else
        ob_input_strings "$flat" "url action"
        ob_add_file "$(ob_value "$flat" tool_input.file_path)" "$OB_DIR"
      fi
      dest="an artifact ($tool)"
      ;;
  esac
  local json=""
  if [ "$OB_OUT" = 1 ] && { [ -s "$OB_TEXT" ] || [ -s "$OB_DIFF" ]; }; then
    json=$(atask config show --format json 2>/dev/null) || json=""
  fi
  if [ -z "$json" ]; then
    rm -rf "$tmp"
    return 0
  fi
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    if printf '%s\n' "$tool" | grep -qE -- "$p" 2>/dev/null; then
      rm -rf "$tmp"
      return 0
    fi
  done < <(ob_json_list "$json" skip_tools)

  local exempt=0 r
  if [ "$OB_MODE" = github ] && [ -n "$OB_REPO" ]; then
    while IFS= read -r r; do
      [ "$(printf '%s' "$r" | tr '[:upper:]' '[:lower:]')" = "$(printf '%s' "$OB_REPO" | tr '[:upper:]' '[:lower:]')" ] && exempt=1
    done < <(ob_json_list "$json" exempt_repos)
  fi
  local thread
  thread=$(json_top_string "$json" thread)
  case $thread in *__* | */* | *:*) ;; *) thread="" ;; esac
  ob_json_list "$json" words >"$tmp/words"
  ob_json_list "$json" patterns >"$tmp/patterns"

  local found hits="" kind f1 f2 f3 f4 repo num m excerpt lookups=0 checked="" rc
  found=$(ob_find "$thread" "$(ob_post_names "$json" | tr '\n' ' ')" "$light" "$exempt" "$tmp/words" "$tmp/patterns" "$(ob_always_file "$json")" <"$OB_TEXT")
  while IFS=$'\t' read -r kind f1 f2 f3 f4; do
    [ -n "$kind" ] || continue
    if [ "$kind" != ref ]; then
      hits="$hits$kind	$f1	$f2"$'\n'
      continue
    fi
    repo=$f1 num=$f2 m=$f3 excerpt=$f4
    if [ "$repo" = - ]; then
      case $OB_MODE in
        skip) continue ;;
        other) hits="${hits}ref-other	$m	$excerpt"$'\n'; continue ;;
      esac
      repo=$OB_REPO
    fi
    if [ -z "$repo" ]; then
      hits="${hits}ref-unknown	$m	$excerpt"$'\n'
      continue
    fi
    case $checked in
      *" $repo#$num=0 "*) rc=0 ;;
      *" $repo#$num=1 "*) rc=1 ;;
      *)
        if [ "$lookups" -lt "$OB_MAX_LOOKUPS" ]; then
          lookups=$((lookups + 1))
          ob_exists "$repo" "$num"
          rc=$?
        else
          rc=2
        fi
        checked="$checked $repo#$num=$rc "
        ;;
    esac
    case $rc in
      1) hits="${hits}ref	$m	$excerpt"$'\n' ;;
      2) hits="${hits}ref-unknown	$m	$excerpt"$'\n' ;;
    esac
  done <<<"$found"
  if [ -s "$OB_DIFF" ]; then
    hits="$hits$(ob_diff_items <"$OB_DIFF" | ob_file_hits "$OB_DIFF_DIR")"
    [ -z "$hits" ] || hits="$hits"$'\n'
  fi
  rm -rf "$tmp"
  [ -n "$hits" ] || return 0
  [ -n "$OB_REPO" ] && [ "$OB_MODE" = github ] && dest="$dest, $OB_REPO"
  local reason
  reason=$(ob_reason "$dest" "$hits")
  printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"%s"}}\n' \
    "$(ob_json_string "$reason")"
  ob_record "$flat" "$hits" "$reason" "$tool" "$(ob_value "$flat" cwd)" "$(ob_always_file "$json")" "$(json_top_string "$json" role)"
  return 0
}
