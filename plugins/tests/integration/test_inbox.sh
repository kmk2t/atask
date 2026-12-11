# shellcheck shell=bash
# atask-agent watch and inbox-hint against the real atask CLI in a throwaway
# workspace. The atask to test is $ATASK (see test_real_atask.sh).

REAL_ATASK_DIR=$(dirname "$(command -v "${ATASK:-atask}")")

# inbox_workspace: ./ws as a workspace with a coordinator and a worker role
# file, and a [post] table that sends questions, requests and done reports to
# the coordinator.
inbox_workspace() {
  mkdir -p ws
  PATH="$REAL_ATASK_DIR:$PATH" atask init ws >/dev/null || fail "atask init" || return 1
  mkdir -p ws/.atask/roles
  printf -- '---\nkind: coordinator\nassignee: lead\nuser: human\n---\nCoordinate.\n' >ws/.atask/roles/lead.md
  printf -- '---\nkind: worker\nassignee: worker\ncoordinator: lead\n---\nWork.\n' >ws/.atask/roles/worker.md
  cat >>ws/.atask/config.toml <<'EOF'

[post]
question = { status = "waiting", assignee = "lead" }
request  = { status = "waiting", assignee = "lead" }
done     = { status = "review", assignee = "lead" }
EOF
}

# as_role <role> <thread> <command...>: run a command as that session.
as_role() {
  local role=$1 thread=$2
  shift 2
  (cd ws && env -u ATASK_DB ATASK_ROLE="$role" ATASK_THREAD="$thread" ATASK_AGENT_POLL=1 \
    PATH="$REAL_ATASK_DIR:$(base_path)" "$@")
}

test_watch_ends_when_a_worker_posts_a_question() {
  inbox_workspace || return 1
  local root=$PWD
  as_role lead coord "$AGENT" watch --timeout 60 >"$root/watch.out" 2>&1 &
  local pid=$!
  sleep 2
  kill -0 "$pid" 2>/dev/null || fail "watch ended before anything was posted: $(cat watch.out)" || return 1
  as_role worker web__login atask post question 'Drop the legacy flow?' >/dev/null || fail "post" || return 1
  for _ in $(seq 1 20); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 1
  done
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid"
    fail "watch did not end after the post"
    return 1
  fi
  wait "$pid"
  assert_eq 0 "$?" "watch exit status" || return 1
  assert_contains "$(cat watch.out)" "new: atask-1 web__login question Drop the legacy flow?"
}

test_watch_times_out_quietly() {
  inbox_workspace || return 1
  local out status
  out=$(as_role lead coord "$AGENT" watch --timeout 2 2>&1)
  status=$?
  assert_eq 3 "$status" || return 1
  assert_contains "$out" "timed out after 2s"
}

test_hint_counts_items_for_the_coordinator_only() {
  inbox_workspace || return 1
  as_role worker web__login atask post question 'Q' >/dev/null || return 1
  as_role worker web__login atask post 'done' 'D' >/dev/null || return 1
  local out
  out=$(as_role lead coord "$AGENT" inbox-hint)
  assert_contains "$out" "1 waiting for your reply, 1 waiting for your check (/atask:inbox)" || return 1
  out=$(as_role worker web__login "$AGENT" inbox-hint)
  assert_eq "" "$out" "a worker gets no hint" || return 1
  # An item marked seen (what /atask:inbox does for a decision) leaves the count.
  as_role lead coord atask edit 1 -l seen >/dev/null || return 1
  out=$(as_role lead coord "$AGENT" inbox-hint)
  assert_contains "$out" "0 waiting for your reply, 1 waiting for your check"
}

test_approving_a_request_ends_the_requesters_wait() {
  inbox_workspace || return 1
  local n
  n=$(as_role worker web__login atask post request 'Open the PR') || fail "post request" || return 1
  assert_eq waiting "$(as_role worker web__login atask show "$n" --format tsv | cut -f2)" "before" || return 1
  # What /atask:inbox does for an approved request.
  as_role lead coord atask 'done' "$n" -m 'approved: open the PR' >/dev/null || fail "done" || return 1
  assert_eq 'done' "$(as_role worker web__login atask show "$n" --format tsv | cut -f2)" "after" || return 1
  assert_contains "$(as_role worker web__login atask show "$n")" "approved: open the PR" || return 1
  # The requester's `atask-agent wait` returns with that note.
  local waited
  waited=$(as_role worker web__login "$AGENT" wait "$n" --timeout 10)
  assert_eq 0 "$?" "wait exit status" || return 1
  assert_contains "$waited" "approved: open the PR"
}
