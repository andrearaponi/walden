package workflow

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
)

// In this package a stop is a canceled context: the command that received a
// stop signal cancels the context it handed the workflow. The doubles below
// cancel it at the point a test names, as the signal would.

// cutShort is a proof runner whose step number at, counted from one, is the
// one a stop arrives in: it cancels the context and then answers as the step
// ended. Every other step passes. It returns the count of the steps run.
func cutShort(cancel context.CancelFunc, at int, ending shell.Response) (shell.Runner, *int) {
	steps := 0
	return runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		steps++
		if steps == at {
			cancel()
			return ending, nil
		}
		return shell.Response{Stdout: "ok", ExitCode: 0}, nil
	}), &steps
}

// stopFixture is the plan of writeChainFixture in a new root: task 1.1 has
// two steps, task 1.2 has one.
func stopFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeChainFixture(t, root)
	overrideIdentityRunner(t, identityYielding("100644 blob aaa\tmain.go\n"))
	return root
}

// completedStopFixture is stopFixture with both tasks completed, then made
// stale by a change of the code: a verify run selects both.
func completedStopFixture(t *testing.T) string {
	t.Helper()
	root := stopFixture(t)
	passing := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		return shell.Response{Stdout: "ok", ExitCode: 0}, nil
	})
	if _, err := CompleteAllTasks(context.Background(), root, "todo-app-demo", passing); err != nil {
		t.Fatalf("complete the fixture: %v", err)
	}
	overrideIdentityRunner(t, identityYielding("100644 blob bbb\tmain.go\n"))
	return root
}

func ledgerBytes(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(evidence.DocumentPath(root, "todo-app-demo"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	return data
}

func planBytes(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".walden", "specs", "todo-app-demo", "tasks.md"))
	if err != nil {
		t.Fatalf("read the plan: %v", err)
	}
	return data
}

// requireStopped fails unless the error is the one of a stop.
func requireStopped(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the command returned %v, want the error of a stop", err)
	}
}

func TestStopRecordsNothing(t *testing.T) {
	// A step that a stop cuts short neither passed nor failed, however it
	// ended: with success, as a process that handles SIGTERM may, or killed.
	endings := []struct {
		name     string
		response shell.Response
	}{
		{"the step cut short ends with success", shell.Response{Stdout: "ok", ExitCode: 0}},
		{"the step cut short is killed", shell.Response{ExitCode: -1}},
	}
	for _, ending := range endings {
		t.Run(ending.name, func(t *testing.T) {
			t.Run("verify runs one step and leaves the ledger as it was", func(t *testing.T) {
				root := completedStopFixture(t)
				before := ledgerBytes(t, root)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				runner, steps := cutShort(cancel, 1, ending.response)

				_, err := Verify(ctx, root, "todo-app-demo", false, false, runner)

				requireStopped(t, err)
				if *steps != 1 {
					t.Errorf("%d steps ran, want the one the stop arrived in", *steps)
				}
				if !bytes.Equal(ledgerBytes(t, root), before) {
					t.Error("the interrupted run changed the ledger")
				}
			})

			t.Run("task complete checks no box and records nothing", func(t *testing.T) {
				root := stopFixture(t)
				before := planBytes(t, root)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				runner, steps := cutShort(cancel, 1, ending.response)

				_, err := CompleteTask(ctx, root, "todo-app-demo", "1.1", runner)

				requireStopped(t, err)
				if *steps != 1 {
					t.Errorf("%d steps ran, want the one the stop arrived in", *steps)
				}
				if !bytes.Equal(planBytes(t, root), before) {
					t.Error("the interrupted task changed the plan")
				}
				if ledger := ledgerBytes(t, root); ledger != nil {
					t.Errorf("the interrupted task left a ledger: %s", ledger)
				}
			})

			t.Run("task complete-all keeps the task it had completed", func(t *testing.T) {
				root := stopFixture(t)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				// Steps one and two prove task 1.1; the stop arrives in the
				// third, the step of task 1.2.
				runner, steps := cutShort(cancel, 3, ending.response)

				result, err := CompleteAllTasks(ctx, root, "todo-app-demo", runner)

				requireStopped(t, err)
				if *steps != 3 {
					t.Errorf("%d steps ran, want three", *steps)
				}
				if !reflect.DeepEqual(result.CompletedLeafTasks, []string{"1.1"}) {
					t.Errorf("the batch reports %v as completed, want 1.1 alone", result.CompletedLeafTasks)
				}
				plan := string(planBytes(t, root))
				if !strings.Contains(plan, "- [x] 1.1 ") || !strings.Contains(plan, "- [ ] 1.2 ") {
					t.Errorf("the plan does not keep 1.1 checked and 1.2 open:\n%s", plan)
				}
				ledger, loadErr := evidence.Load(root, "todo-app-demo")
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				if _, kept := ledger.Tasks["1.1"]; !kept || len(ledger.Tasks) != 1 {
					t.Errorf("the ledger holds %d record(s), want the one of task 1.1", len(ledger.Tasks))
				}
			})
		})
	}

	// A stop can arrive after the proof has ended, while git reads the tree
	// or just before the write: the proof is not recorded then either.
	t.Run("the stop arrives in the capture that follows the proof", func(t *testing.T) {
		// armed is set by the last step of the proof: the next git call,
		// the capture after it, cancels the context.
		capturing := func(t *testing.T, cancel context.CancelFunc, listing string) *bool {
			t.Helper()
			armed := false
			inner := identityYielding(listing)
			overrideIdentityRunner(t, runnerFunc(func(ctx context.Context, name string, args ...string) (shell.Response, error) {
				if armed {
					cancel()
				}
				return inner.Run(ctx, name, args...)
			}))
			return &armed
		}
		proving := func(armed *bool, last int) (shell.Runner, *int) {
			steps := 0
			return runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
				steps++
				*armed = steps == last
				return shell.Response{Stdout: "ok", ExitCode: 0}, nil
			}), &steps
		}

		t.Run("task complete", func(t *testing.T) {
			root := stopFixture(t)
			before := planBytes(t, root)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner, steps := proving(capturing(t, cancel, "100644 blob aaa\tmain.go\n"), 2)

			_, err := CompleteTask(ctx, root, "todo-app-demo", "1.1", runner)

			requireStopped(t, err)
			if *steps != 2 {
				t.Fatalf("%d steps ran, want the two of the proof: the stop did not arrive after it", *steps)
			}
			if !bytes.Equal(planBytes(t, root), before) || ledgerBytes(t, root) != nil {
				t.Error("a proof whose capture was interrupted was recorded")
			}
		})

		t.Run("verify", func(t *testing.T) {
			root := completedStopFixture(t)
			before := ledgerBytes(t, root)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner, steps := proving(capturing(t, cancel, "100644 blob bbb\tmain.go\n"), 2)

			_, err := Verify(ctx, root, "todo-app-demo", false, false, runner)

			requireStopped(t, err)
			if *steps != 2 {
				t.Errorf("%d steps ran, want the two of the first proof: no further proof starts", *steps)
			}
			if !bytes.Equal(ledgerBytes(t, root), before) {
				t.Error("the interrupted run changed the ledger")
			}
		})
	})

	t.Run("the stop arrives after the last proof, before the ledger is saved", func(t *testing.T) {
		root := completedStopFixture(t)
		before := ledgerBytes(t, root)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		steps, finished := 0, 0
		runner := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
			steps++
			return shell.Response{Stdout: "ok", ExitCode: 0}, nil
		})
		options := VerifyOptions{TaskFinished: func(VerifyTaskFinish) {
			if finished++; finished == 2 {
				cancel()
			}
		}}

		_, err := VerifyWithOptions(ctx, root, "todo-app-demo", false, false, runner, options)

		requireStopped(t, err)
		if steps != 3 || finished != 2 {
			t.Fatalf("%d steps ran and %d proofs finished, want three and two: the stop did not arrive after the last proof", steps, finished)
		}
		if !bytes.Equal(ledgerBytes(t, root), before) {
			t.Error("the interrupted run changed the ledger")
		}
	})

	// The control: a failure is not a stop. Without the cancellation a
	// failing first proof lets the other run, and the run is recorded.
	t.Run("control: a failing first proof lets the other run", func(t *testing.T) {
		root := completedStopFixture(t)
		before := ledgerBytes(t, root)
		runner, steps := cutShort(func() {}, 1, shell.Response{Stderr: "boom", ExitCode: 1})

		result, err := Verify(context.Background(), root, "todo-app-demo", false, false, runner)

		if err != nil {
			t.Fatalf("Verify returned %v", err)
		}
		// The first step of task 1.1 fails, so its second does not run;
		// the step of task 1.2 does.
		if *steps != 2 || !reflect.DeepEqual(result.Failed, []string{"1.1"}) || len(result.Outcomes) != 2 {
			t.Errorf("%d steps ran, failed %v, %d outcomes; want two steps, 1.1 failed, two outcomes", *steps, result.Failed, len(result.Outcomes))
		}
		ledger, loadErr := evidence.Load(root, "todo-app-demo")
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		if bytes.Equal(ledgerBytes(t, root), before) || ledger.Tasks["1.1"].Result != evidence.ResultFailed || ledger.Tasks["1.2"].Result != evidence.ResultPassed {
			t.Errorf("the run was not recorded: 1.1 %q, 1.2 %q", ledger.Tasks["1.1"].Result, ledger.Tasks["1.2"].Result)
		}
	})

	t.Run("a deadline is not a stop", func(t *testing.T) {
		if err := Stopped(context.Background()); err != nil {
			t.Errorf("a live context is reported as stopped: %v", err)
		}
		expired, cancelExpired := context.WithTimeout(context.Background(), time.Nanosecond)
		defer cancelExpired()
		<-expired.Done()
		if err := Stopped(expired); err != nil {
			t.Errorf("an expired deadline is reported as a stop: %v", err)
		}
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		if err := Stopped(canceled); !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled context gives %v, want the error of a stop", err)
		}
		// The timeout of a step inside a stopped command is still a stop.
		step, cancelStep := context.WithTimeout(canceled, time.Hour)
		defer cancelStep()
		if err := Stopped(step); !errors.Is(err, context.Canceled) {
			t.Errorf("the context of a step under a stopped command gives %v, want the error of a stop", err)
		}
	})
}

func TestStoppedProbeCaptureIsNotKept(t *testing.T) {
	// A process captures the profile of a root once: this root is new, and
	// the override below empties what the process has captured so far.
	root := stopFixture(t)
	writeProbes(t, root, "- first: [\"first-tool\"]\n- second: [\"second-tool\"]\n")
	var ran []string
	var stop context.CancelFunc // set when a stop is to arrive in the first probe
	overrideProbeRunner(t, probeFunc(func(_ context.Context, name string, _ ...string) (shell.Response, error) {
		ran = append(ran, name)
		if name == "first-tool" && stop != nil {
			stop()
		}
		return shell.Response{Stdout: name + " 1.0", ExitCode: 0}, nil
	}))
	// capture runs what evidence status runs and returns the probes it ran.
	capture := func(stopInFirst bool) ([]string, error) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ran, stop = nil, nil
		if stopInFirst {
			stop = cancel
		}
		_, err := ReadEvidence(ctx, root, "todo-app-demo")
		return ran, err
	}

	// The stop arrives in the first probe: the second does not start, and
	// the command returns the stop.
	probes, err := capture(true)
	requireStopped(t, err)
	if !reflect.DeepEqual(probes, []string{"first-tool"}) {
		t.Errorf("under the stop the probes that ran are %v, want the first alone", probes)
	}

	// The capture that was cut short is not the profile of the root: the
	// next call takes it again, whole.
	probes, err = capture(false)
	if err != nil {
		t.Fatalf("the call after the stop returned %v", err)
	}
	if !reflect.DeepEqual(probes, []string{"first-tool", "second-tool"}) {
		t.Errorf("after the stop the probes that ran are %v, want both", probes)
	}

	// The control: a whole capture is kept, and not taken again.
	probes, err = capture(false)
	if err != nil {
		t.Fatalf("the third call returned %v", err)
	}
	if len(probes) != 0 {
		t.Errorf("a whole capture was taken again: %v", probes)
	}
}
