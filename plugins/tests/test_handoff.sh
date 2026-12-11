# shellcheck shell=bash
# The open handoffs in `atask-agent context`, against the atask stub.

# hctx [VAR=value ...]: context with the stub atask.
hctx() {
  env -u CLAUDE_PLUGIN_ROOT -u CLAUDE_ENV_FILE -u ATASK_THREAD -u ATASK_ROLE \
    PATH="$TESTS_DIR/stub:$(base_path)" "$@" "$AGENT" context
}

# handoff_fixture <thread> <n> <body>: rows and text for one open handoff.
handoff_fixture() {
  mkdir -p handoffs items
  printf '%s\topen\t0\tNote %s\t\thandoff\t%s\ta\tb\tc\n' "$2" "$2" "$1" >>"handoffs/$1.tsv"
  printf 'atask-%s [open] Note %s\n\n%s\n' "$2" "$2" "$3" >"items/$2.txt"
}

test_open_handoff_is_in_the_context_with_the_closing_command() {
  handoff_fixture web 7 "Next: finish the login test"
  local out
  out=$(hctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=web STUB_ATASK_HANDOFFS="$PWD/handoffs" STUB_ATASK_ITEMS="$PWD/items")
  assert_contains "$out" "## Handoff from the previous session" || return 1
  assert_contains "$out" "### handoff atask-7 (thread web)" || return 1
  assert_contains "$out" "Next: finish the login test" || return 1
  assert_contains "$out" "atask done <n> -m 'handoff を受け取った'"
}

test_no_handoff_section_when_none_is_open() {
  local out
  out=$(hctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=web STUB_ATASK_HANDOFFS="$PWD/none")
  assert_not_contains "$out" "Handoff from the previous session"
}

test_other_threads_handoffs_are_not_shown() {
  handoff_fixture other 9 "Not for web"
  local out
  out=$(hctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=web STUB_ATASK_HANDOFFS="$PWD/handoffs" STUB_ATASK_ITEMS="$PWD/items")
  assert_not_contains "$out" "Not for web"
}

test_coordinator_also_reads_the_coordinator_thread() {
  handoff_fixture coordinator 3 "Answer Q1 for the worker"
  local out
  out=$(hctx STUB_ATASK_ROLE=coordinator STUB_ATASK_THREAD=lead STUB_ATASK_HANDOFFS="$PWD/handoffs" STUB_ATASK_ITEMS="$PWD/items")
  assert_contains "$out" "### handoff atask-3 (thread coordinator)" || return 1
  out=$(hctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=lead STUB_ATASK_HANDOFFS="$PWD/handoffs" STUB_ATASK_ITEMS="$PWD/items")
  assert_not_contains "$out" "Answer Q1"
}

test_handoff_survives_a_long_role_file() {
  handoff_fixture web 7 "KEEP-THIS-NOTE"
  mkdir -p ws/roles
  {
    printf -- '---\nkind: worker\n---\n'
    head -c 20000 /dev/zero | tr '\0' 'x'
    printf '\n'
  } >ws/roles/worker.md
  local out
  out=$(hctx STUB_ATASK_ROLE=worker STUB_ATASK_THREAD=web STUB_ATASK_WORKSPACE="$PWD/ws" \
    STUB_ATASK_HANDOFFS="$PWD/handoffs" STUB_ATASK_ITEMS="$PWD/items")
  assert_contains "$out" "KEEP-THIS-NOTE" || return 1
  assert_contains "$out" "(Cut at" || return 1
  [ "${#out}" -le 9600 ] || fail "context is ${#out} characters"
}
