package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
)

func stepOrigin(feature, task string, step int) evidence.StepOrigin {
	return evidence.StepOrigin{Feature: feature, Task: task, Step: step}
}

// lenders makes the executions of a run on root and returns them with the
// lender of each feature: one step against a lender, one feature per call.
func lenders(t *testing.T, root string) (*executions, func(feature string) *stepLender) {
	t.Helper()
	runs, err := newExecutions(root)
	if err != nil {
		t.Fatalf("the executions of the run: %v", err)
	}
	t.Cleanup(runs.close)
	return runs, func(feature string) *stepLender { return &stepLender{runs: runs, feature: feature} }
}

// rootsOf reads the files a step was handed in WALDEN_PROOF_ROOTS.
func rootsOf(ctx context.Context) []string {
	for _, entry := range shell.EnvFrom(ctx) {
		if value, found := strings.CutPrefix(entry, proofchain.RootsVar+"="); found {
			var files []string
			_ = json.Unmarshal([]byte(value), &files)
			return files
		}
	}
	return nil
}

// requireReuse fails the test unless the proof of a task with one step took
// the execution that origin names: the proof says so, and the record of the
// step holds the name, the exit code and the digest of that execution and no
// duration of its own.
func requireReuse(t *testing.T, name string, run proofRun, origin evidence.StepOrigin, executed evidence.StepResult) {
	t.Helper()
	if want := []ReusedStep{{Step: 1, From: origin}}; !reflect.DeepEqual(run.reused, want) {
		t.Errorf("%s reused %v, want %v", name, run.reused, want)
	}
	if len(run.steps) != 1 {
		t.Fatalf("%s recorded %d step(s), want 1", name, len(run.steps))
	}
	step := run.steps[0]
	if step.ReusedFrom == nil || *step.ReusedFrom != origin || step.DurationMS != nil {
		t.Errorf("%s recorded %+v, want the name %+v and no duration", name, step, origin)
	}
	if step.ActualExit != executed.ActualExit || step.OutputDigest != executed.OutputDigest {
		t.Errorf("%s recorded exit %d and %s, want those of the execution: %d and %s", name, step.ActualExit, step.OutputDigest, executed.ActualExit, executed.OutputDigest)
	}
}

// TestStepReuseWithinTimeout fixes which execution a step takes: the
// earliest one the run kept that ended within the step's own timeout. The
// timed cases run on the clock of a bubble. Each script holds a step for
// every task, as a run that reuses nothing needs, so a failure is an
// assertion and not an index out of range.
func TestStepReuseWithinTimeout(t *testing.T) {
	ctx := context.Background()

	t.Run("a step whose timeout the execution did not end within executes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, lender := lenders(t, t.TempDir())
			runner := &timedRunner{steps: []scriptedStep{{takes: 2 * time.Second}, {untilDeadline: true}, {takes: 2 * time.Second}, {takes: 2 * time.Second}}}
			first, err := executeProof(ctx, runner, proofTask(proofStep("10s")), lender("a"))
			if err != nil {
				t.Fatalf("a: %v", err)
			}
			assertDurations(t, first.steps, 2*time.Second)
			if len(first.reused) != 0 || first.steps[0].ReusedFrom != nil {
				t.Errorf("a, the first to run the command, reused %v and recorded %+v", first.reused, first.steps[0])
			}

			// An execution of 2 s is not one a step of 1 s can take: the
			// step executes, and fails by its timeout as in a named run.
			stopped, err := executeProof(ctx, runner, proofTask(proofStep("1s")), lender("b"))
			_, named := executeProof(ctx, &timedRunner{steps: []scriptedStep{{untilDeadline: true}}}, proofTask(proofStep("1s")), nil)
			if err == nil || named == nil || err.Error() != named.Error() {
				t.Fatalf("b: %v, want the failure of a named run: %v", err, named)
			}
			if len(stopped.reused) != 0 || len(stopped.steps) != 1 || stopped.steps[0].ReusedFrom != nil {
				t.Errorf("b reused %v and recorded %+v, want its own execution", stopped.reused, stopped.steps)
			}

			for _, task := range []struct{ name, timeout string }{{"c", "10s"}, {"d", ""}} {
				run, err := executeProof(ctx, runner, proofTask(proofStep(task.timeout)), lender(task.name))
				if err != nil {
					t.Fatalf("%s: %v", task.name, err)
				}
				requireReuse(t, task.name, run, stepOrigin("a", "1", 1), first.steps[0])
			}
			if runner.next != 2 {
				t.Errorf("the command started %d times, want 2", runner.next)
			}
		})
	})

	t.Run("an execution stopped by its timeout is lent to no step", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, lender := lenders(t, t.TempDir())
			runner := &timedRunner{steps: []scriptedStep{{untilDeadline: true}, {takes: 2 * time.Second}, {takes: 2 * time.Second}}}
			if _, err := executeProof(ctx, runner, proofTask(proofStep("1s")), lender("a")); err == nil {
				t.Fatal("a: want the failure by its timeout")
			}
			second, err := executeProof(ctx, runner, proofTask(proofStep("10s")), lender("b"))
			if err != nil {
				t.Fatalf("b: %v", err)
			}
			if len(second.reused) != 0 {
				t.Errorf("b reused %v, want its own execution", second.reused)
			}
			third, err := executeProof(ctx, runner, proofTask(proofStep("10s")), lender("c"))
			if err != nil {
				t.Fatalf("c: %v", err)
			}
			if runner.next != 2 {
				t.Fatalf("the command started %d times, want 2: a, then b, whose execution c reuses", runner.next)
			}
			requireReuse(t, "c", third, stepOrigin("b", "1", 1), second.steps[0])
		})
	})

	t.Run("the earliest execution that ended within the timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			_, lender := lenders(t, t.TempDir())
			runner := &timedRunner{steps: []scriptedStep{{takes: 2 * time.Second}, {takes: 500 * time.Millisecond, exit: 3}, {takes: time.Second}, {takes: time.Second, exit: 3}}}
			// a executes in 2 s. b, with a timeout of 1 s, cannot take that
			// execution and makes its own, of 500 ms, which exits with 3.
			executed := map[string]evidence.StepResult{}
			for _, task := range []struct {
				name, timeout string
				exit          int
			}{{"a", "10s", 0}, {"b", "1s", 3}} {
				step := proofStep(task.timeout)
				step.ExpectExit = &task.exit
				run, err := executeProof(ctx, runner, proofTask(step), lender(task.name))
				if err != nil {
					t.Fatalf("%s: %v", task.name, err)
				}
				if len(run.reused) != 0 {
					t.Errorf("%s reused %v, want its own execution", task.name, run.reused)
				}
				executed[task.name] = run.steps[0]
			}
			// c can take both and takes the earliest. d can take only the
			// second: each is judged against the exit code it took.
			for _, task := range []struct {
				name, timeout, from string
				exit                int
			}{{"c", "10s", "a", 0}, {"d", "1s", "b", 3}} {
				step := proofStep(task.timeout)
				step.ExpectExit = &task.exit
				run, err := executeProof(ctx, runner, proofTask(step), lender(task.name))
				if err != nil {
					t.Fatalf("%s: %v", task.name, err)
				}
				requireReuse(t, task.name, run, stepOrigin(task.from, "1", 1), executed[task.from])
			}
			if runner.next != 2 {
				t.Errorf("the command started %d times, want 2", runner.next)
			}
		})
	})

	t.Run("a command that could not be started is lent to no step", func(t *testing.T) {
		_, lender := lenders(t, t.TempDir())
		failure := errors.New(`exec: "prove": executable file not found in $PATH`)
		starts := 0
		runner := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
			starts++
			return shell.Response{ExitCode: 1}, failure
		})
		_, named := executeProof(ctx, runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
			return shell.Response{ExitCode: 1}, failure
		}), proofTask(proofStep("")), nil)
		if named == nil {
			t.Fatal("a named run of a command that cannot be started returned no error")
		}
		for _, name := range []string{"a", "b"} {
			run, err := executeProof(ctx, runner, proofTask(proofStep("")), lender(name))
			if err == nil || err.Error() != named.Error() {
				t.Errorf("%s: %v, want the failure of a named run: %v", name, err, named)
			}
			if len(run.reused) != 0 {
				t.Errorf("%s reused %v", name, run.reused)
			}
		}
		if starts != 2 {
			t.Errorf("the command was started %d times, want 2", starts)
		}
	})
}

// TestStepReuseRepeatInOwnTask: a step that repeats a step of its own task
// executes, and a step of a later task takes the first of the two executions.
func TestStepReuseRepeatInOwnTask(t *testing.T) {
	_, lender := lenders(t, t.TempDir())
	runner := passingRunner(3)
	ctx := context.Background()
	first, err := executeProof(ctx, runner, proofTask(proofStep(""), proofStep("")), lender("a"))
	if err != nil {
		t.Fatalf("a: %v", err)
	}
	if n := len(runner.Calls()); n != 2 || len(first.reused) != 0 {
		t.Fatalf("a task with two identical steps: %d starts and reused %v, want 2 starts and no reuse", n, first.reused)
	}
	for i, step := range first.steps {
		if step.ReusedFrom != nil || step.DurationMS == nil {
			t.Errorf("step %d of the task recorded %+v, want an execution of its own with its duration", i+1, step)
		}
	}
	later, err := executeProof(ctx, runner, proofTask(proofStep("")), lender("b"))
	if err != nil {
		t.Fatalf("b: %v", err)
	}
	if n := len(runner.Calls()); n != 2 {
		t.Fatalf("a step of a later task: %d starts in all, recorded %+v", n, later.steps[0])
	}
	requireReuse(t, "b", later, stepOrigin("a", "1", 1), first.steps[0])
}

// TestStepReuseNestedWalden plays what a Walden command started by a step
// does: it appends the root it runs in to the files the step was handed. The
// run lends the execution of no step whose own file names the root of the
// run, or whose file is gone.
func TestStepReuseNestedWalden(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	outer := filepath.Join(t.TempDir(), "outer")
	if err := os.WriteFile(outer, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The run is itself under a step of a portfolio run, which listed a file.
	inherited, err := json.Marshal([]string{outer})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(proofchain.RootsVar, string(inherited))
	appendTo := func(t *testing.T, path, line string) {
		t.Helper()
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatalf("open the note file: %v", err)
		}
		if _, err := file.WriteString(line + "\n"); err != nil {
			t.Fatalf("write the note: %v", err)
		}
		if err := file.Close(); err != nil {
			t.Fatalf("close the note file: %v", err)
		}
	}
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		// first is what the first execution does with its own note file.
		first func(t *testing.T, own string)
		want  int
	}{
		{"a step that started Walden on the root", func(t *testing.T, own string) { appendTo(t, own, proofchain.Root(root)) }, 2},
		{"a step that started Walden in another root", func(t *testing.T, own string) { appendTo(t, own, proofchain.Root(elsewhere)) }, 1},
		{"a step that removed its note file", func(t *testing.T, own string) {
			if err := os.Remove(own); err != nil {
				t.Fatalf("remove the note file: %v", err)
			}
		}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs, lender := lenders(t, root)
			var handed []string
			runner := runnerFunc(func(ctx context.Context, _ string, _ ...string) (shell.Response, error) {
				files := rootsOf(ctx)
				if len(files) != 2 || files[0] != outer {
					t.Errorf("the step was handed %v, want the inherited file and a file of its own", files)
					handed = append(handed, "")
					return shell.Response{Stdout: "ok"}, nil
				}
				own := files[1]
				// The file of the step is in the directory of the run, and
				// it is empty when the step starts.
				if data, err := os.ReadFile(own); err != nil || len(data) != 0 || filepath.Dir(own) != runs.notes {
					t.Errorf("the file of the step, %s, holds %q (%v), want an empty file in %s", own, data, err, runs.notes)
				}
				handed = append(handed, own)
				if len(handed) == 1 {
					tc.first(t, own)
				}
				return shell.Response{Stdout: "ok"}, nil
			})
			var runsOf []proofRun
			for _, feature := range []string{"a", "b"} {
				run, err := executeProof(ctx, runner, proofTask(proofStep("")), lender(feature))
				if err != nil {
					t.Fatalf("%s: %v", feature, err)
				}
				runsOf = append(runsOf, run)
			}
			if len(handed) != tc.want {
				t.Fatalf("the command started %d times, want %d", len(handed), tc.want)
			}
			if tc.want == 1 {
				requireReuse(t, "b", runsOf[1], stepOrigin("a", "1", 1), runsOf[0].steps[0])
				return
			}
			if len(runsOf[1].reused) != 0 || runsOf[1].steps[0].ReusedFrom != nil {
				t.Errorf("b reused %v and recorded %+v, want its own execution", runsOf[1].reused, runsOf[1].steps[0])
			}
			if handed[0] == handed[1] {
				t.Errorf("both steps were handed %s, want a file for each", handed[0])
			}
		})
	}

	t.Run("a step that removed the directory of the note files", func(t *testing.T) {
		runs, lender := lenders(t, root)
		starts := 0
		runner := runnerFunc(func(ctx context.Context, _ string, _ ...string) (shell.Response, error) {
			starts++
			if starts == 1 {
				if err := os.RemoveAll(runs.notes); err != nil {
					t.Errorf("remove the directory: %v", err)
				}
			} else if files := rootsOf(ctx); len(files) != 0 {
				t.Errorf("start %d was handed %v, want no file", starts, files)
			}
			return shell.Response{Stdout: "ok"}, nil
		})
		// The first execution lost its file, and those after it have none:
		// no step can tell what they started, so each one executes.
		for _, feature := range []string{"a", "b", "c"} {
			run, err := executeProof(ctx, runner, proofTask(proofStep("")), lender(feature))
			if err != nil || len(run.reused) != 0 {
				t.Errorf("%s: %v, reused %v", feature, err, run.reused)
			}
		}
		if starts != 3 {
			t.Errorf("the command started %d times, want 3", starts)
		}
	})
}
