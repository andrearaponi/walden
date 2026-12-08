package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
)

// ReusedStep is a step of a proof that took the result of an execution made
// for an earlier task of a portfolio run, instead of starting its command.
type ReusedStep struct {
	// Step is the position of the step in the proof of its task, from 1.
	Step int
	// From names the step that executed the command.
	From evidence.StepOrigin
}

// executions is what a portfolio run keeps of the proof steps it executed,
// so that a later identical step of another task takes the result instead of
// starting its command again. It lives as long as the run and is never
// saved. Steps run one after the other, so it has no lock.
type executions struct {
	// root is the root of the run, spelled as the entries of a chain spell
	// it.
	root string
	// notes is the directory of the note files: one file per executed step,
	// in which the Walden commands that the step starts note their roots.
	notes string
	// count is the number of note files made.
	count int
	// byArgv holds the kept executions of each command, in the order of the
	// run.
	byArgv map[string][]execution
	// reused counts the steps that took an execution.
	reused int
}

// execution is one start of a step's command that the run can lend.
type execution struct {
	origin evidence.StepOrigin
	exit   int
	// combined is standard output and standard error, as the executor joins
	// them. It stays in memory until the run ends.
	combined string
	// took is measured as the duration of the step is measured.
	took time.Duration
}

// newExecutions prepares the executions of a portfolio run on root, with the
// directory of its note files. The error says that the directory cannot be
// made: without it the run cannot tell a step that started Walden on the
// root, and lends nothing.
func newExecutions(root string) (*executions, error) {
	notes, err := os.MkdirTemp("", "walden-steps-")
	if err != nil {
		return nil, err
	}
	return &executions{root: proofchain.Root(root), notes: notes, byArgv: map[string][]execution{}}, nil
}

// close removes the note files of the run.
func (e *executions) close() {
	if e != nil {
		_ = os.RemoveAll(e.notes)
	}
}

// argvKey is the identity of a step's command: its argv and nothing else,
// encoded so that no two different vectors share a key.
func argvKey(argv []string) string {
	payload, _ := json.Marshal(argv)
	return string(payload)
}

// stepLender is what a portfolio run hands the proof of one task: the
// executions of the run, the feature of the task and the observer of a
// reuse. A nil lender holds no execution and keeps none: it is the lender of
// a named run.
type stepLender struct {
	runs    *executions
	feature string
	// reused observes a reuse when it happens, before the proof ends.
	reused func(ReusedStep)
}

// borrow returns the earliest execution of the command that ended within the
// timeout of the step about to take it, and counts the reuse.
func (l *stepLender) borrow(key string, step int, timeout time.Duration) (execution, bool) {
	if l == nil {
		return execution{}, false
	}
	for _, earlier := range l.runs.byArgv[key] {
		if earlier.took < timeout {
			l.runs.reused++
			if l.reused != nil {
				l.reused(ReusedStep{Step: step, From: earlier.origin})
			}
			return earlier, true
		}
	}
	return execution{}, false
}

// prepare makes the note file of a step about to execute and hands the step
// its name, last in the list the run inherited. Without the file the step
// executes as in a named run, and its execution is kept for no other step.
func (l *stepLender) prepare(ctx context.Context) (context.Context, string) {
	if l == nil {
		return ctx, ""
	}
	l.runs.count++
	notes := filepath.Join(l.runs.notes, strconv.Itoa(l.runs.count))
	if err := os.WriteFile(notes, nil, 0o600); err != nil {
		return ctx, ""
	}
	return shell.WithEnv(ctx, proofchain.RootsVar+"="+proofchain.NoteValue(notes)), notes
}

// keep lends the execution of a step to the steps after it. It keeps nothing
// of a step without a note file, of one whose file is gone, or of one whose
// file names the root of the run: a Walden command on that root reads the
// chain and the ledgers that the run is changing.
func (l *stepLender) keep(key, task string, step int, response shell.Response, took time.Duration, notes string) {
	if l == nil || notes == "" {
		return
	}
	if noted, err := proofchain.Noted(notes, l.runs.root); err != nil || noted {
		return
	}
	l.runs.byArgv[key] = append(l.runs.byArgv[key], execution{
		origin:   evidence.StepOrigin{Feature: l.feature, Task: task, Step: step},
		exit:     response.ExitCode,
		combined: response.Stdout + response.Stderr,
		took:     took,
	})
}
