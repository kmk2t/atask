package config

import (
	"strings"
	"testing"
)

const assigneesExample = `
[post]
question = { status = "waiting", assignee = "lead" }

[assignees]
how_to_add = "ask the lead"

[assignees.names]
user = { kind = "person", desc = "The human" }
lead = { desc = "The coordinator" }
"worker:atask/special" = { kind = "person", desc = "A name that also has the worker shape" }

[[assignees.shapes]]
shape = "worker:{repo}/{task}"
kind  = "agent"
desc  = "A worker session"

[[assignees.shapes]]
shape = "pair-{who}"
kind  = "person"
desc  = "Two people"
`

func TestAssigneesParse(t *testing.T) {
	cfg := mustParse(t, assigneesExample)
	a := cfg.Assignees
	if a == nil || a.HowToAdd != "ask the lead" || len(a.Names) != 3 || len(a.Shapes) != 2 {
		t.Fatalf("assignees = %+v", a)
	}
	if a.Names[0].Name != "user" || a.Names[1].Kind != KindAgent || a.Names[2].Name != "worker:atask/special" {
		t.Fatalf("names (in file order, kind defaults to agent) = %+v", a.Names)
	}
	if got := strings.Join(cfg.People(), ","); got != "user,worker:atask/special,pair-{who}" {
		t.Errorf("People = %q", got)
	}
	encoded := cfg.Encode()
	again := mustParse(t, encoded)
	if again.Encode() != encoded || !strings.Contains(encoded, `[[assignees.shapes]]`) {
		t.Errorf("Encode does not round-trip:\n%s", encoded)
	}
}

func TestJudgeAssignee(t *testing.T) {
	cfg := mustParse(t, assigneesExample)
	for _, tc := range []struct {
		name    string
		allowed bool
		kind    string
		shape   string
	}{
		{"", true, "", ""},
		{"user", true, KindPerson, ""},
		{"lead", true, KindAgent, ""},
		{"worker:atask/x", true, KindAgent, "worker:{repo}/{task}"},
		{"worker:atask/special", true, KindPerson, ""}, // the fixed name comes first
		{"worker:a/b/c", false, KindAgent, ""},
		{"worker:a b/c", false, KindAgent, ""},
		{"worker:/c", false, KindAgent, ""},
		{"worker:atask/x ", false, KindAgent, ""},
		{"pair-ab", true, KindPerson, "pair-{who}"},
		{"xworker:a/b", false, KindAgent, ""},
		{"manger", false, KindAgent, ""},
	} {
		got := cfg.JudgeAssignee(tc.name)
		if got.Allowed != tc.allowed || got.Kind != tc.kind || got.Shape != tc.shape {
			t.Errorf("%q: %+v, want allowed=%v kind=%q shape=%q", tc.name, got, tc.allowed, tc.kind, tc.shape)
		}
	}
	if !cfg.IsPerson("pair-x") || cfg.IsPerson("lead") || cfg.IsPerson("") {
		t.Error("IsPerson")
	}
	if cfg.Who("") != WhoNobody || cfg.Who("user") != WhoPeople || cfg.Who("stranger") != WhoAgents {
		t.Error("Who")
	}
	if cfg.PersonRank("user") != 0 || cfg.PersonRank("pair-q") != 2 || cfg.PersonRank("lead") != -1 {
		t.Error("PersonRank")
	}
}

func TestNoAssigneesAllowsEveryName(t *testing.T) {
	cfg := mustParse(t, "")
	if cfg.Assignees != nil {
		t.Fatal("no [assignees] should leave Assignees nil")
	}
	got := cfg.JudgeAssignee("anyone at all")
	if !got.Allowed || got.Kind != KindAgent || cfg.IsPerson("user") || len(cfg.People()) != 0 {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(cfg.Encode(), "assignees") {
		t.Error("Encode writes [assignees] that is not there")
	}
}

func TestAssigneesErrors(t *testing.T) {
	for _, tc := range []struct{ cfg, want string }{
		{"[assignees]\n", "write [assignees.names] or [[assignees.shapes]]"},
		{"[assignees]\nhow_to_add = \"x\"\n", "write [assignees.names] or [[assignees.shapes]]"},
		{"[assignees.names]\nuser = { kind = \"human\", desc = \"x\" }\n", `kind must be "person" or "agent"`},
		{"[assignees.names]\nuser = { kind = \"person\" }\n", "desc"},
		{"[assignees.names]\nuser = { desc = \" \" }\n", "desc"},
		{"[assignees.names]\n\" user\" = { desc = \"x\" }\n", "spaces at either end"},
		{"[assignees.names]\n\"a\\tb\" = { desc = \"x\" }\n", "without tabs"},
		{"[[assignees.shapes]]\nshape = \"w:{repo\"\ndesc = \"x\"\n", "write a part as {name}"},
		{"[[assignees.shapes]]\nshape = \"w:{re po}\"\ndesc = \"x\"\n", "write a part as {name}"},
		{"[[assignees.shapes]]\nshape = \"w:{}\"\ndesc = \"x\"\n", "write a part as {name}"},
		{"[[assignees.shapes]]\ndesc = \"x\"\n", "shape is required"},
		{"[[assignees.shapes]]\nshape = \"w:{a}\"\n", "desc"},
		{"[[assignees.shapes]]\nshape = \"w:{a}\"\ndesc = \"x\"\n[[assignees.shapes]]\nshape = \"w:{a}\"\ndesc = \"y\"\n", "written twice"},
		{"[[assignees.shapes]]\nshape = \"w:{a}\"\nkind = \"robot\"\ndesc = \"x\"\n", `kind must be "person" or "agent"`},
		{"[post]\nquestion = { status = \"waiting\", assignee = \"manger\" }\n[assignees.names]\nmanager = { desc = \"x\" }\n",
			`post.question: assignee "manger" is not allowed by [assignees]`},
	} {
		cfg := Default()
		err := Parse(tc.cfg, &cfg)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want %q", tc.cfg, err, tc.want)
		}
	}
}

func TestTemplateAssigneesExample(t *testing.T) {
	uncommented := strings.ReplaceAll(Template, "\n# ", "\n")
	start := strings.Index(uncommented, "\n[assignees]\n")
	if start < 0 {
		t.Fatal("the template has no [assignees] example")
	}
	block, _, _ := strings.Cut(uncommented[start:], "\n\n")
	cfg := mustParse(t, block)
	if cfg.Assignees == nil || len(cfg.Assignees.Names) != 2 || len(cfg.Assignees.Shapes) != 1 || !cfg.IsPerson("alice") {
		t.Fatalf("assignees = %+v", cfg.Assignees)
	}
}
