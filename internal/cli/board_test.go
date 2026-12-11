package cli

import "testing"

func TestGoldenBoard(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	tr.run([]step{
		a("init"),
		a("board"),
	})
	h.writeConfig(backlogConfig + `
[post]
question = { status = "waiting", assignee = "lead" }
done     = { status = "review", assignee = "lead" }
`)
	in := func(thread string, args ...string) step {
		return step{args: args, env: map[string]string{"ATASK_THREAD": thread}}
	}
	tr.run([]step{
		a("add", "Try it on the phone", "-a", "alice"),
		a("add", "Which name?", "-s", "waiting", "-a", "alice", "-p", "1"),
		in("w1", "post", "question", "May I drop the old flag?"),
		in("w1", "post", "done", "Merged the fix"),
		a("add", "Write the parser", "-a", "worker:parser", "--thread", "w1", "-l", "feature"),
		a("add", "Plan the next release", "-a", "lead"),
		a("add", "Ticket nobody took", "-p", "2"),
		a("add", "Someday", "-s", "backlog", "-a", "lead"),
		a("add", "Waits for the parser", "-s", "blocked"),
		a("add", "A question nobody owns", "-s", "waiting"),
		a("add", "Finished", "-a", "alice"),
		a("done", "11"),
		a("board"),
		a("ls", "--who", "people"),
	})
	h.writeConfig(backlogConfig + `
[post]
question = { status = "waiting", assignee = "lead" }
done     = { status = "review", assignee = "lead" }

[assignees]
people = ["alice", "bob", "alice"]
`)
	tr.run([]step{
		a("board"),
		a("board", "--all"),
		a("board", "-l", "feature"),
		a("board", "--format", "tsv"),
		a("board", "--format", "json"),
		a("ls", "--who", "people"),
		a("ls", "--who", "agents"),
		a("ls", "--who", "nobody", "--format", "tsv"),
		a("ls", "--who", "nobody", "--all"),
		a("ls", "--who", "robots"),
		a("ls", "--who", "people", "-a", "alice"),
		a("board", "extra"),
		a("config", "show"),
	})
	h.writeConfig(`
[assignees]
people = [""]
`)
	tr.run([]step{
		a("board"),
	})
	tr.check("board")
}
