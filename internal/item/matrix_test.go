package item

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

const matrixConfig = `
[status.backlog]
kind = "parked"
desc = "not now"
[status.icebox]
kind = "parked"
desc = "much later"

[assignees.names]
user = { kind = "person", desc = "the human" }
lead = { desc = "the coordinator" }

[labels]
[labels.names]
kaizen = { desc = "a note on the way of working" }
[[labels.groups]]
name = "repo"
desc = "the repository"
register = ["lead"]
[[labels.groups]]
name = "area"
desc = "the part of the product"
register = ["lead"]
`

var matrixReg = map[string]config.Registered{
	"web": {Group: "repo", Desc: "the web page"}, "api": {Group: "repo"}, "cli": {Group: "repo"},
	"docs": {Group: "repo"}, "zeta": {Group: "repo"}, "idle": {Group: "repo"}, "backend": {Group: "area"},
}

func mxItem(id int64, status, assignee, closed string, labels ...string) store.Item {
	if labels == nil {
		labels = []string{}
	}
	it := store.Item{ID: id, Status: status, Title: fmt.Sprintf("item %d", id), Assignee: assignee, Labels: labels,
		CreatedAt: at("09:00"), UpdatedAt: at("09:00")}
	if closed != "" {
		it.ClosedAt = &closed
		it.UpdatedAt = closed
	}
	return it
}

func mxItems() []store.Item {
	return []store.Item{
		mxItem(1, "open", "lead", "", "web"),
		mxItem(2, "waiting", "user", "", "web"),
		mxItem(3, "review", "lead", "", "web", "api"),
		mxItem(4, "open", "user", "", "api"),
		mxItem(5, "backlog", "lead", "", "api"),
		mxItem(6, "done", "", "2026-12-21T10:00:00+09:00", "cli"),
		mxItem(7, "done", "", "2026-12-20T10:00:00+09:00", "cli"),
		mxItem(8, "cancelled", "", "2026-12-21T12:00:00+09:00", "web"),
		mxItem(9, "open", "lead", "", "kaizen"),
		mxItem(10, "open", "lead", "", "backend"),
		mxItem(11, "done", "", "2026-12-21T13:00:00+09:00", "docs"),
		mxItem(12, "waiting", "user", "", "zeta"),
		mxItem(13, "open", "user", "", "zeta"),
		mxItem(14, "icebox", "", "", "docs"),
	}
}

func rowText(r MatrixRow) string { return tallyText(r.Label, r.MatrixTally) }

func tallyText(name string, t MatrixTally) string {
	return fmt.Sprintf("%s %v people=%d closed=%d", name, t.Counts, t.People, t.Closed)
}

func TestNewMatrix(t *testing.T) {
	cfg := parse(t, matrixConfig)
	m, err := NewMatrix(cfg, matrixReg, mxItems(), "repo", "2026-12-21")
	if err != nil {
		t.Fatal(err)
	}
	if m.Group != "repo" || !reflect.DeepEqual(m.Groups, []string{"repo", "area"}) {
		t.Errorf("group %q of %v", m.Group, m.Groups)
	}
	if want := []string{"waiting", "review", "open", "backlog", "icebox"}; !reflect.DeepEqual(m.Statuses, want) {
		t.Errorf("statuses = %v, want %v", m.Statuses, want)
	}
	var got []string
	for _, r := range m.Rows {
		got = append(got, rowText(r))
	}
	// people first (zeta 2, then web and api 1 each, told apart by their
	// unfinished items 3 and 2), then the names (cli and docs have none).
	want := []string{
		"zeta map[open:1 waiting:1] people=2 closed=0",
		"web map[open:1 review:1 waiting:1] people=1 closed=1",
		"api map[backlog:1 open:1 review:1] people=1 closed=0",
		"cli map[] people=0 closed=1",
		"docs map[icebox:1] people=0 closed=1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if m.Rows[1].Desc != "the web page" || m.Rows[1].UpdatedAt != "2026-12-21T12:00:00+09:00" {
		t.Errorf("web row: %+v", m.Rows[1])
	}
	if got := tallyText("none", m.None); got != "none map[open:2] people=0 closed=0" {
		t.Errorf("none: %s", got)
	}
	if got := tallyText("all", m.Totals); got !=
		"all map[backlog:1 icebox:1 open:5 review:1 waiting:2] people=4 closed=3" {
		t.Errorf("totals: %s", got)
	}
}

func TestNewMatrixOtherGroup(t *testing.T) {
	cfg := parse(t, matrixConfig)
	m, err := NewMatrix(cfg, matrixReg, mxItems(), "area", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Rows) != 1 || rowText(m.Rows[0]) != "backend map[open:1] people=0 closed=0" {
		t.Errorf("rows: %+v", m.Rows)
	}
	if m.None.Counts["open"] != 4 || m.Totals.Closed != 0 {
		t.Errorf("none %+v, totals %+v (no since: nothing is closed)", m.None, m.Totals)
	}
}

func TestNewMatrixWithoutSince(t *testing.T) {
	cfg := parse(t, matrixConfig)
	m, err := NewMatrix(cfg, matrixReg, mxItems(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if m.Group != "repo" {
		t.Errorf("no group asked: the first one, got %q", m.Group)
	}
	var names []string
	for _, r := range m.Rows {
		names = append(names, r.Label)
		if r.Closed != 0 {
			t.Errorf("%s: closed %d without since", r.Label, r.Closed)
		}
	}
	if strings.Join(names, ",") != "zeta,web,api,docs" {
		t.Errorf("rows = %v (cli has nothing unfinished, and nothing closed counts)", names)
	}
}

func TestNewMatrixUnknownGroup(t *testing.T) {
	cfg := parse(t, matrixConfig)
	_, err := NewMatrix(cfg, matrixReg, mxItems(), "nope", "")
	if err == nil || errs.CodeOf(err) != errs.Usage || !strings.Contains(errs.HintOf(err), "repo, area") {
		t.Errorf("err = %v (hint %q)", err, errs.HintOf(err))
	}
}

func TestNewMatrixWithoutGroups(t *testing.T) {
	for _, tc := range []struct{ name, cfg, denied string }{
		{"labels without groups", `
[assignees.names]
user = { kind = "person", desc = "the human" }
[policy]
guard_labels = ["feature"]
[labels.names]
bug = { desc = "a bug" }
docs = { desc = "words" }
[labels.deny]
nope = "use bug"
`, "nope"},
		{"no [labels]", `
[assignees.names]
user = { kind = "person", desc = "the human" }
[policy]
guard_labels = ["feature"]
`, "keep"},
	} {
		name := tc.name
		cfg := parse(t, tc.cfg)
		items := []store.Item{
			mxItem(1, "open", "lead", "", "bug"),
			mxItem(2, "open", "user", "", "bug", "docs"),
			mxItem(3, "open", "lead", "", "start", "feature", "keep", tc.denied),
			mxItem(4, "waiting", "lead", "", "docs", "start"),
		}
		m, err := NewMatrix(cfg, nil, items, "", "")
		if err != nil {
			t.Fatal(name, err)
		}
		var got []string
		for _, r := range m.Rows {
			got = append(got, rowText(r))
		}
		want := []string{"bug map[open:2] people=1 closed=0", "docs map[open:1 waiting:1] people=1 closed=0"}
		if !reflect.DeepEqual(got, want) || m.Group != "" || len(m.Groups) != 0 {
			t.Errorf("%s: group %q groups %v rows %v, want %v", name, m.Group, m.Groups, got, want)
		}
		if m.None.Counts["open"] != 1 || m.Totals.Counts["open"] != 3 {
			t.Errorf("%s: none %+v totals %+v", name, m.None, m.Totals)
		}
		if _, err := NewMatrix(cfg, nil, items, "repo", ""); errs.CodeOf(err) != errs.Usage {
			t.Errorf("%s: a group the config lacks: %v", name, err)
		}
	}
}
