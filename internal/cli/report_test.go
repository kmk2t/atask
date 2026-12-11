package cli

import (
	"testing"
)

// TestGoldenReport: atask report shows, adds to and replaces an item's
// report; show, ls --grep and the formats carry it; a guarded role may add to
// an item with a guard label but not replace its report.
func TestGoldenReport(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[policy]
guard_labels = ["feature"]

[policy.roles.worker]
guarded = true

[policy.roles.guest]
deny = ["report"]
`)
	tr := &transcript{h: h}
	a := func(args ...string) step { return step{args: args} }
	as := func(role string, args ...string) step {
		return step{args: args, env: map[string]string{"ATASK_ROLE": role}}
	}
	tr.run([]step{
		a("add", "Login form", "-b", "Build the form."),
		a("add", "Password reset", "-l", "feature"),
		a("report", "1"),
		a("report", "1", "--format", "json"),
		a("report", "1", "Added the form.\n- PR: https://github.com/example/web/pull/19\n"),
		{args: []string{"report", "1", "--body-file", "-"}, stdin: "Found: the session lasts 30 days.\n"},
		a("report", "1"),
		a("report", "1", "--format", "json"),
		a("report", "1", "--format", "tsv"),
		a("show", "1"),
		a("show", "1", "--format", "tsv"),
		a("ls", "--grep", "30 DAYS"),
		a("report", "1", "--replace", "Only this."),
		a("report", "1"),
		a("report", "1", "--replace", ""),
		a("report", "1"),
		a("done", "1"),
		a("report", "1", "Merged after closing."),
		a("show", "1"),
		// a guarded role adds to an item with a guard label, and may not replace it
		as("worker", "report", "2", "Looked at how reset mails are sent."),
		as("worker", "report", "2", "--replace", "mine"),
		as("lead", "report", "2", "--replace", "Reset mails go through the queue."),
		as("guest", "report", "2", "x"),
		as("guest", "report", "2"),
		// usage
		a("report", "1", "   "),
		a("report", "1", "--replace"),
		a("report", "1", "x", "--body-file", "-"),
		a("report"),
		a("report", "9", "x"),
		a("report", "9"),
	})
	tr.check("report")
}

// TestGoldenReportOutbound: a report has to be able to go outside as it is,
// so text with local work information is refused and nothing is written.
func TestGoldenReportOutbound(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	tr := &transcript{h: h}
	a := func(args ...string) step { return step{args: args} }
	thread := map[string]string{"ATASK_THREAD": "web__login"}
	tr.run([]step{
		a("add", "Login form", "--thread", "web__fix-form"),
		a("report", "1", "Login form added: https://github.com/example/web/pull/19"),
		a("report", "1", "PR #19 merged"),
		a("report", "1", "--replace", "follows atask-12 and example/web#3"),
		{args: []string{"report", "1", "done in web__login"}, env: thread},
		a("report", "1", "fixed on web__fix-form"),
		a("report", "1", "[done] the form"),
		a("report", "1"),
	})
	h.writeConfig(`
[outbound]
words = ["_memo/", "Login form added"]
patterns = ["kaizen *#?[0-9]+"]
`)
	tr.run([]step{
		{args: []string{"report", "1", "--body-file", "-"}, stdin: "notes in _memo/plan.md\nsee kaizen 4\n"},
		// written before the word was listed: adding clean text is refused too
		a("report", "1", "Checked on a phone."),
		a("report", "1", "--replace", "The form is in. https://github.com/example/web/pull/19"),
		a("report", "1", "Checked on a phone."),
		a("report", "1"),
	})
	tr.check("report-outbound")
}
