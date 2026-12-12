package cli

import "testing"

const boardPost = `
[post]
question = { status = "waiting", assignee = "lead" }
done     = { status = "review", assignee = "lead" }
`

const boardAssignees = `
[assignees.names]
bob   = { kind = "person", desc = "The second human" }
alice = { kind = "person", desc = "The first human" }
lead  = { kind = "agent", desc = "The coordinator" }

[[assignees.shapes]]
shape = "worker:{task}"
desc  = "A worker session"
`

func TestGoldenBoard(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	tr.run([]step{
		a("init"),
		a("board"),
	})
	h.writeConfig(backlogConfig + boardPost)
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
		a("add", "Check the docs", "-s", "review", "-a", "bob"),
		a("add", "Old session name", "-a", "session:old"),
		// without [assignees] everyone is an agent
		a("board"),
	})
	h.writeConfig(backlogConfig + boardPost + boardAssignees)
	tr.run([]step{
		a("board"),
		a("board", "--all"),
		a("board", "-l", "feature"),
		a("board", "-l", "nothing", "--all"),
		a("board", "--format", "tsv"),
		a("board", "--format", "json"),
		a("board", "extra"),
	})
	tr.check("board")
}
