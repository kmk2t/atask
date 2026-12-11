# shellcheck shell=bash
# atask-agent stop (the Stop hook), against the atask stub.

# stop_run <stdin> [VAR=value ...]: run the hook with the stub atask.
stop_run() {
  local input=$1
  shift
  printf '%s' "$input" | env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_PLUGIN_OPTION_STOP_GUARD -u ATASK_THREAD \
    PATH="$TESTS_DIR/stub:$(base_path)" STUB_ATASK_THREAD=th "$@" "$AGENT" stop
}

# transcript <command>: a transcript whose only tool call runs the command.
transcript() {
  {
    printf '{"type":"user","message":{"content":"Use atask post done when finished"}}\n'
    printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"%s"}}]}}\n' "$1"
  } >transcript.jsonl
  printf '%s' "$PWD/transcript.jsonl"
}

test_stop_blocks_a_worker_without_a_report() {
  local t out status
  t=$(transcript "make test")
  out=$(stop_run "{\"stop_hook_active\":false,\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker)
  status=$?
  assert_eq 0 "$status" "exit status" || return 1
  assert_contains "$out" '"decision":"block"' || return 1
  assert_contains "$out" "thread 'th'"
}

test_stop_blocks_a_designer_too() {
  local t out
  t=$(transcript "ls")
  out=$(stop_run "{\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=designer)
  assert_contains "$out" '"decision":"block"'
}

test_stop_second_time_does_not_block() {
  local t out
  t=$(transcript "make test")
  out=$(stop_run "{\"stop_hook_active\": true, \"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker)
  assert_eq "" "$out"
}

test_stop_guard_false_does_not_block() {
  local t out
  t=$(transcript "make test")
  out=$(stop_run "{\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker CLAUDE_PLUGIN_OPTION_STOP_GUARD=false)
  assert_eq "" "$out"
}

test_stop_lets_a_session_that_reported_end() {
  local kind t out
  for kind in 'done' blocker question request handoff; do
    t=$(transcript "atask post $kind 'x' -b y")
    out=$(stop_run "{\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker)
    assert_eq "" "$out" "after post $kind" || return 1
  done
}

test_stop_start_and_decision_are_not_final_reports() {
  local t out
  t=$(transcript "atask post start 'task' && atask post decision 'x'")
  out=$(stop_run "{\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker)
  assert_contains "$out" '"decision":"block"'
}

test_stop_ignores_text_that_is_not_a_tool_call() {
  # transcript() already puts "atask post done" in a user message.
  local t out
  t=$(transcript "echo hi")
  out=$(stop_run "{\"transcript_path\":\"$t\"}" STUB_ATASK_ROLE=worker)
  assert_contains "$out" '"decision":"block"'
}

test_stop_without_a_transcript_looks_at_the_thread() {
  local out
  out=$(stop_run '{}' STUB_ATASK_ROLE=worker STUB_ATASK_LS="")
  assert_contains "$out" '"decision":"block"' || return 1
  out=$(stop_run '{}' STUB_ATASK_ROLE=worker STUB_ATASK_LS="$(printf '4\tdone\t0\tt\t\tdone,x\tth\ta\tb\tc\n')")
  assert_eq "" "$out"
}

test_stop_ignores_coordinators_and_unknown_roles() {
  local out
  out=$(stop_run '{}' STUB_ATASK_ROLE=coordinator)
  assert_eq "" "$out" "coordinator" || return 1
  out=$(stop_run '{}' STUB_ATASK_ROLE=stranger)
  assert_eq "" "$out" "unknown role"
}

test_stop_without_atask_does_nothing() {
  local out status
  out=$(printf '{}' | env -u CLAUDE_PLUGIN_ROOT PATH="$(base_path)" "$AGENT" stop)
  status=$?
  assert_eq 0 "$status" "exit status" || return 1
  assert_eq "" "$out"
}

test_stop_uses_a_role_file_kind() {
  mkdir -p ws/roles
  printf -- '---\nkind: worker\n---\nWork.\n' >ws/roles/builder.md
  local out
  out=$(stop_run '{}' STUB_ATASK_ROLE=builder STUB_ATASK_WORKSPACE="$PWD/ws")
  assert_contains "$out" '"decision":"block"'
}
