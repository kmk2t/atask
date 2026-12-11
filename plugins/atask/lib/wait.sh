# shellcheck shell=bash
# atask-agent wait <n> [--timeout <seconds>]: wait until an item is no longer
# waiting or in review, then print its state and its last comment.
# Run it in the background (Bash run_in_background) after `atask post request`.
# Exit codes: 0 an answer came, 5 timed out, 1 bad usage, otherwise atask's own
# (2: no such item).

WAIT_EXIT_TIMEOUT=5

wait_usage() {
  echo "usage: atask-agent wait <n> [--timeout <seconds>]   (<n>: atask-12 or 12)" >&2
}

wait_number() {
  local n=$1
  case "$n" in
    [Aa][Tt][Aa][Ss][Kk]-*) n=${n#*-} ;;
    \#*) n=${n#\#} ;;
  esac
  case "$n" in '' | *[!0-9]*) return 1 ;; esac
  printf '%s\n' "$n"
}

# wait_last_comment <text of atask show>: the last comment ("-- author, time" and what follows).
wait_last_comment() {
  printf '%s\n' "$1" | awk '
    /^-- .*, [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T/ { buf = ""; found = 1 }
    found { buf = buf $0 "\n" }
    END { printf "%s", buf }
  '
}

wait_main() {
  local n="" timeout=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --timeout)
        [ $# -ge 2 ] || { wait_usage; return 1; }
        timeout=$2
        shift 2
        ;;
      --timeout=*)
        timeout=${1#--timeout=}
        shift
        ;;
      -h | --help)
        wait_usage
        return 0
        ;;
      -*)
        wait_usage
        return 1
        ;;
      *)
        [ -z "$n" ] || { wait_usage; return 1; }
        n=$1
        shift
        ;;
    esac
  done
  n=$(wait_number "$n") || { wait_usage; return 1; }
  case "$timeout" in *[!0-9]*) wait_usage; return 1 ;; esac

  local interval=${ATASK_AGENT_WAIT_INTERVAL:-3}
  local start now row status
  start=$(date +%s)
  while :; do
    row=$(atask show "$n" --format tsv) || return $?
    status=$(printf '%s\n' "$row" | head -n 1 | cut -f 2)
    case "$status" in
      waiting | review) ;;
      *)
        local title text
        title=$(printf '%s\n' "$row" | head -n 1 | cut -f 4)
        text=$(atask show "$n") || return $?
        printf 'atask-%s [%s] %s\n' "$n" "$status" "$title"
        wait_last_comment "$text"
        return 0
        ;;
    esac
    if [ -n "$timeout" ]; then
      now=$(date +%s)
      if [ $((now - start)) -ge "$timeout" ]; then
        echo "atask-agent: atask-$n is still $status after ${timeout}s" >&2
        return "$WAIT_EXIT_TIMEOUT"
      fi
    fi
    sleep "$interval"
  done
}
