# shellcheck shell=bash
# atask-herdr.sh — queries for a herdr session manager, backed by atask.
#
# Source it from the session manager script:
#
#   . contrib/herdr/atask-herdr.sh
#
# It defines open_count, keep_reason, pending_of and inbox_counts with the
# same names, arguments and output as the versions that read one Markdown
# file per thread (<thread>.md), so the callers do not change, and
# atask_last_ask, the line a waiting loop shows. Each one only runs atask; the
# database is found the usual way (--db, ATASK_DB, .atask/ upwards from the
# cwd, $XDG_DATA_HOME/atask).
#
# Arguments are inbox file names ("<thread>.md"); the thread is the name
# without ".md". Thread names are assumed to be usable as file names as they
# are (no "/").
#
# Environment:
#   ATASK_BIN   the atask command (default: atask)

: "${ATASK_BIN:=atask}"

# open_count <file>: the number of items that wait for an answer or a check
# (waiting / review); "-" when the thread has no items.
open_count() {
  [ -n "${1:-}" ] || { echo -; return 0; }
  "$ATASK_BIN" open-count --format tsv -- "${1%.md}"
}

# keep_reason <file>: why the thread should stay open; nothing when it need not.
keep_reason() {
  [ -n "${1:-}" ] || return 0
  "$ATASK_BIN" keep --format tsv -- "${1%.md}"
}

# pending_of <file>: what the thread's newest item is (request / question /
# blocker / done by default) when it still waits for an answer or a check;
# else nothing.
pending_of() {
  local out
  [ -n "${1:-}" ] || return 0
  out=$("$ATASK_BIN" awaiting --format tsv -- "${1%.md}") || return
  [ -z "$out" ] || printf '%s\n' "${out%%$'\t'*}"
}

# atask_last_ask <file>: one line to show for a thread that waits,
# "[name] yyyy-MM-dd HH:MM title (#number)"; nothing when it does not wait.
# An example of reading an item from a script: `awaiting` gives the number,
# `show --format tsv` the item on one line (id status priority title assignee
# labels thread created_at updated_at closed_at body).
atask_last_ask() {
  local out
  [ -n "${1:-}" ] || return 0
  out=$("$ATASK_BIN" awaiting --format tsv -- "${1%.md}") || return
  [ -n "$out" ] || return 0
  "$ATASK_BIN" show --format tsv -- "${out#*$'\t'}" |
    awk -F'\t' -v name="${out%%$'\t'*}" '{ t = substr($8, 1, 16); sub("T", " ", t); print "[" name "] " t " " $4 " (atask-" $1 ")" }'
}

# inbox_counts: "<file>\t<n>" for every thread, n = items posted as waiting or
# review (whatever their status now). Items are only added, so a number that
# grew means something new.
inbox_counts() {
  "$ATASK_BIN" counts --format tsv | awk -F'\t' -v OFS='\t' '{ $1 = $1 ".md"; print }'
}
