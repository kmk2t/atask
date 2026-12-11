# shellcheck shell=bash
# atask-agent watch: wait until a new item is waiting for someone (or ready
# for review) in any thread, then print it and exit. Meant to run in the
# background of a coordinator session: when it ends, Claude Code wakes the
# session, which then runs /atask:inbox.
#
#   atask-agent watch [--timeout <seconds>]
#
# Exit status: 0 new items were printed, 3 timed out, 1 usage or atask error.
# ATASK_AGENT_POLL (seconds, default 3) sets how often atask is asked.

# watch_ids: the numbers of the items now in waiting or review, one per line.
watch_ids() {
  atask ls -s waiting,review --format tsv | cut -f1 | sort -n
}

# watch_total: the sum of `atask counts` over all threads.
watch_total() {
  atask counts | awk -F '\t' '{ n += $2 } END { print n + 0 }'
}

watch_main() {
  local timeout=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --timeout)
        timeout=${2:-}
        shift
        ;;
      --timeout=*) timeout=${1#--timeout=} ;;
      *)
        echo "atask-agent watch: unknown argument: $1 (usage: atask-agent watch [--timeout <seconds>])" >&2
        return 1
        ;;
    esac
    shift
  done
  case "$timeout" in
    '' | *[!0-9]*)
      echo "atask-agent watch: --timeout needs a number of seconds" >&2
      return 1
      ;;
  esac
  if ! command -v atask >/dev/null 2>&1; then
    echo "atask-agent watch: the atask CLI is not on PATH" >&2
    return 1
  fi

  local poll=${ATASK_AGENT_POLL:-3}
  case "$poll" in '' | *[!0-9]*) poll=3 ;; esac
  [ "$poll" -ge 1 ] || poll=1

  local known total now started elapsed
  known=$(watch_ids) || return 1
  total=$(watch_total) || return 1
  started=$SECONDS
  while :; do
    elapsed=$((SECONDS - started))
    if [ "$timeout" -gt 0 ] && [ "$elapsed" -ge "$timeout" ]; then
      echo "atask-agent watch: timed out after ${timeout}s with nothing new" >&2
      return 3
    fi
    sleep "$poll"
    now=$(watch_total) || return 1
    # Only look at the items when the count changed; a fall (items were
    # closed) just lowers the mark.
    [ "$now" -eq "$total" ] && continue
    if [ "$now" -lt "$total" ]; then
      total=$now
      known=$(watch_ids) || return 1
      continue
    fi
    total=$now
    local current new
    current=$(watch_ids) || return 1
    new=$(comm -13 <(printf '%s\n' "$known") <(printf '%s\n' "$current") | sed '/^$/d')
    known=$current
    [ -n "$new" ] || continue
    watch_print "$new"
    return 0
  done
}

watch_print() {
  local n line
  for n in $1; do
    line=$(atask show "$n" --format tsv) || continue
    printf '%s\n' "$line" | awk -F '\t' '
      {
        kind = "item"
        split($6, labels, ",")
        for (i in labels) if (labels[i] ~ /^(request|blocker|question|decision|done)$/) kind = labels[i]
        thread = ($7 == "" ? "-" : $7)
        printf "new: atask-%s %s %s %s\n", $1, thread, kind, $4
      }'
  done
}
