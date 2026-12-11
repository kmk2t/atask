# shellcheck shell=bash
# Prints what open_count / keep_reason / pending_of / inbox_counts return for
# every thread of the test (as "<thread>.md") and for names that do not exist.
# Source it after atask-herdr.sh; the output is compared with expected.txt.
for f in a__waiting-request.md b__done-keep-open.md c__keep-open-off.md d__question-not-last.md e__keep-open-none.md zz__missing.md ""; do
  printf '== %s\n' "$f"
  printf 'open_count: %s\n' "$(open_count "$f")"
  printf 'keep_reason: %s\n' "$(keep_reason "$f")"
  printf 'pending_of: %s\n' "$(pending_of "$f")"
done
echo '== inbox_counts'
inbox_counts
