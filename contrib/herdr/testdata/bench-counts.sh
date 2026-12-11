#!/usr/bin/env bash
# Times the atask binary answering `counts` (and the other queries) the way a
# polling loop calls them, over 100 threads and 5,000 items.
#
#   contrib/herdr/testdata/bench-counts.sh <atask binary> [runs]
#
# Needs the sqlite3 command to fill the database quickly.
set -euo pipefail
bin=${1:?usage: bench-counts.sh <atask binary> [runs]}
runs=${2:-20}
dir=$(mktemp -d)
trap 'command rm -rf "$dir"' EXIT
"$bin" init "$dir" >/dev/null
db=$dir/.atask/atask.db
sqlite3 "$db" <<'SQL'
WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM n WHERE i < 4999)
INSERT INTO items (title, status, labels, thread, created_at, updated_at, closed_at)
SELECT 'x',
       CASE WHEN i % 4 = 0 THEN 'waiting' ELSE 'done' END,
       CASE i % 4 WHEN 0 THEN 'request' WHEN 1 THEN 'start' WHEN 2 THEN 'decision' ELSE 'start' END,
       printf('t%03d', i / 4 % 100),
       '2026-01-01T00:00:00+09:00', '2026-01-01T00:00:00+09:00',
       CASE WHEN i % 4 = 0 THEN NULL ELSE '2026-01-01T00:00:00+09:00' END
FROM n;
SQL
export ATASK_DB=$dir/.atask
ms() { # command… → best wall time of $runs runs, in ms
  local TIMEFORMAT=%R i
  for ((i = 0; i < runs; i++)); do
    { time "$@" >/dev/null; } 2>&1
  done | sort -n | head -1 | awk '{ printf "%.0f ms\n", $1 * 1000 }'
}
printf 'counts:          %s' "$(ms "$bin" counts --format tsv)"; echo
printf 'awaiting t050:   %s' "$(ms "$bin" awaiting --format tsv t050)"; echo
printf 'open-count t050: %s' "$(ms "$bin" open-count --format tsv t050)"; echo
printf 'keep t050:       %s' "$(ms "$bin" keep --format tsv t050)"; echo
