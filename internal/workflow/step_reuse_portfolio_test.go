package workflow

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/testutil"
)

// sharedPlan is portfolioPlan with every task running one command: go test
// ./shared.
func sharedPlan(name string, count int) string {
	plan := portfolioPlan(name, count, false)
	for id := 1; id <= count; id++ {
		plan = strings.ReplaceAll(plan, fmt.Sprintf("./%s/pkg%d", name, id), "./shared")
	}
	return plan
}

// sharedPortfolio returns a root whose features hold the plans given, by
// name. Their tasks were completed under identityBefore, and the identity
// runner is left at identityAfter: every task reads stale-code.
func sharedPortfolio(t *testing.T, plans map[string]string) string {
	t.Helper()
	root := t.TempDir()
	overrideIdentityRunner(t, identityYielding(identityBefore))
	for _, name := range slices.Sorted(maps.Keys(plans)) {
		setupApprovedFeature(t, root, name, plans[name])
		if _, err := CompleteAllTasks(context.Background(), root, name, passingRunner(8)); err != nil {
			t.Fatalf("complete %s: %v", name, err)
		}
	}
	overrideIdentityRunner(t, identityYielding(identityAfter))
	return root
}

// ownTemporaryDirectory gives the test a temporary directory that nothing
// else writes to and returns it. os.TempDir reads TMPDIR on Unix, and TMP and
// TEMP on Windows.
func ownTemporaryDirectory(t *testing.T, dir string) string {
	t.Helper()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
	return dir
}

// entriesOf lists a directory.
func entriesOf(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestPortfolioReusesIdenticalSteps: three features of two tasks share one
// command and every record is stale-code. The run executes the command once
// and lends that execution to the five later tasks.
func TestPortfolioReusesIdenticalSteps(t *testing.T) {
	root := sharedPortfolio(t, map[string]string{"a": sharedPlan("a", 2), "b": sharedPlan("b", 2), "c": sharedPlan("c", 2)})
	temp := ownTemporaryDirectory(t, t.TempDir())
	captures := &captureListings{listings: []string{identityAfter}}
	overrideIdentityRunner(t, captures)
	ctx := context.Background()

	starts := 0
	var during []string
	runner := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		starts++
		during = entriesOf(t, temp)
		return shell.Response{Stdout: "ok"}, nil
	})
	result, err := VerifyPortfolio(ctx, root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	if starts != 1 {
		t.Fatalf("the shared command ran %d times in a run over three features of two tasks, want once", starts)
	}
	requireOutcomes(t, "the run", result, "a=proven", "b=proven", "c=proven")
	if result.Reused != 5 || result.ReuseUnavailable != "" {
		t.Errorf("the run counts %d reused steps and says %q about its note files, want 5 and nothing", result.Reused, result.ReuseUnavailable)
	}

	// The step that executed holds its duration and names no execution.
	first := stepOrigin("a", "1", 1)
	executed := loadLedger(t, root, "a").Tasks["1"].Steps[0]
	if executed.ReusedFrom != nil || executed.DurationMS == nil {
		t.Errorf("the step that executed recorded %+v, want a duration and no name", executed)
	}
	command := []string{"go", "test", "./shared"}
	for _, name := range []string{"a", "b", "c"} {
		feature := featureOf(t, result, name)
		if len(feature.Result.NotRun) != 0 {
			t.Errorf("%s: not run %v, want every proof counted as run", name, feature.Result.NotRun)
		}
		if len(feature.Result.Outcomes) != 2 {
			t.Fatalf("%s: %d outcomes, want one for each of its two tasks", name, len(feature.Result.Outcomes))
		}
		for _, outcome := range feature.Result.Outcomes {
			if name == "a" && outcome.TaskID == "1" {
				if len(outcome.Reused) != 0 {
					t.Errorf("a task 1, which executed, reused %v", outcome.Reused)
				}
				continue
			}
			if want := []ReusedStep{{Step: 1, From: first}}; !reflect.DeepEqual(outcome.Reused, want) {
				t.Errorf("%s task %s reused %v, want %v", name, outcome.TaskID, outcome.Reused, want)
			}
			// The record holds the step's own command and expected exit,
			// the exit code and the digest of the execution, its name and
			// no duration.
			step := loadLedger(t, root, name).Tasks[outcome.TaskID].Steps[0]
			if !slices.Equal(step.Command, command) || step.ExpectedExit != 0 {
				t.Errorf("%s task %s recorded the command %v expecting %d", name, outcome.TaskID, step.Command, step.ExpectedExit)
			}
			if step.ReusedFrom == nil || *step.ReusedFrom != first || step.DurationMS != nil {
				t.Errorf("%s task %s recorded %+v, want the name %+v and no duration", name, outcome.TaskID, step, first)
			}
			if step.ActualExit != executed.ActualExit || step.OutputDigest != executed.OutputDigest {
				t.Errorf("%s task %s recorded exit %d and %s, want those of the execution", name, outcome.TaskID, step.ActualExit, step.OutputDigest)
			}
		}
	}

	// The captures are those of a run that reuses nothing: one before the
	// first proof of the run, one after each proof and one before each
	// proof but the first.
	if captures.captures != 12 {
		t.Errorf("the run captured the tree %d times, want 12 for its 6 proofs", captures.captures)
	}
	// The note files live in one directory, which the run removes.
	if len(during) != 1 || !strings.HasPrefix(during[0], "walden-steps-") {
		t.Errorf("while the step ran the temporary directory held %v, want the directory of the note files alone", during)
	}
	if left := entriesOf(t, temp); len(left) != 0 {
		t.Errorf("the run left %v in the temporary directory", left)
	}

	// No execution outlives its run: the next one starts the command again.
	again := passingRunner(6)
	if _, err := VerifyPortfolio(ctx, root, true, true, again, PortfolioOptions{}); err != nil {
		t.Fatalf("the second run: %v", err)
	}
	if n := len(again.Calls()); n != 1 {
		t.Errorf("the second run executed the shared command %d times, want once", n)
	}

	// A run whose proofs fail and a canceled run remove the directory too.
	failing := testutil.NewFakeRunner(testutil.Response{ExitCode: 3})
	failed, err := VerifyPortfolio(ctx, root, true, true, failing, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the failing run: %v", err)
	}
	// Each step fails its own expectation on the one execution.
	requireOutcomes(t, "the failing run", failed, "a=failed", "b=failed", "c=failed")
	if n := len(failing.Calls()); n != 1 || failed.Reused != 5 {
		t.Errorf("the failing run executed the command %d times and reused %d steps, want 1 and 5", n, failed.Reused)
	}
	if left := entriesOf(t, temp); len(left) != 0 {
		t.Errorf("the failing run left %v in the temporary directory", left)
	}
	canceled, cancel := context.WithCancel(ctx)
	stopping := runnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		cancel()
		return shell.Response{Stdout: "ok"}, nil
	})
	if _, err := VerifyPortfolio(canceled, root, true, true, stopping, PortfolioOptions{}); err == nil {
		t.Error("the canceled run returned no error")
	}
	if left := entriesOf(t, temp); len(left) != 0 {
		t.Errorf("the canceled run left %v in the temporary directory", left)
	}
}

// TestStepReuseJudgesOwnExpectations: one execution prints alpha and exits
// with 0. Each identical step is judged against it by its own expectations,
// and fails as it fails in a named run.
func TestStepReuseJudgesOwnExpectations(t *testing.T) {
	const head = "---\nstatus: approved\napproved_at: 2026-03-23T10:00:00Z\nlast_modified: 2026-03-23T10:00:00Z\nsource_design_approved_at: 2026-03-23T09:30:00Z\n---\n\n# Implementation Plan\n\n"
	const leaf = "- [ ] 1. Task 1\n  - Requirements: `R1`\n  - Design: Task Store\n  - Verification:\n    - command: [\"go\", \"test\", \"./shared\"]\n"
	root := t.TempDir()
	overrideIdentityRunner(t, identityYielding(identityBefore))
	for _, feature := range []struct {
		name, expectation string
		// done is the answer that satisfies the expectation at completion.
		done testutil.Response
	}{
		{"a", "      expect_output: \"alpha\"\n", testutil.Response{Stdout: "alpha"}},
		{"b", "      expect_output: \"beta\"\n", testutil.Response{Stdout: "beta"}},
		{"c", "      expect_exit: 1\n", testutil.Response{ExitCode: 1}},
	} {
		setupApprovedFeature(t, root, feature.name, head+leaf+feature.expectation)
		if _, err := CompleteAllTasks(context.Background(), root, feature.name, testutil.NewFakeRunner(feature.done)); err != nil {
			t.Fatalf("complete %s: %v", feature.name, err)
		}
	}
	overrideIdentityRunner(t, identityYielding(identityAfter))
	alpha := testutil.Response{Stdout: "alpha"}

	// The oracle: the failures of named runs on a copy, for the same answer.
	// Both sides select the one stale-code task of the feature.
	copyOf := t.TempDir()
	if err := os.CopyFS(copyOf, os.DirFS(root)); err != nil {
		t.Fatalf("copy the repository: %v", err)
	}
	named := map[string]string{}
	for _, name := range []string{"b", "c"} {
		result, err := Verify(context.Background(), copyOf, name, false, true, testutil.NewFakeRunner(alpha))
		if err != nil {
			t.Fatalf("the named run of %s: %v", name, err)
		}
		named[name] = result.Outcomes[0].Failure
		if !strings.HasSuffix(named[name], ": alpha") {
			t.Fatalf("the named run of %s failed with %q, want a failure that ends with the output", name, named[name])
		}
	}

	runner := testutil.NewFakeRunner(alpha, alpha, alpha)
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	if n := len(runner.Calls()); n != 1 {
		t.Fatalf("the command ran %d times, want once", n)
	}
	requireOutcomes(t, "the run", result, "a=proven", "b=failed", "c=failed")
	for _, name := range []string{"b", "c"} {
		feature := featureOf(t, result, name)
		outcome := feature.Result.Outcomes[0]
		if outcome.Failure != named[name] {
			t.Errorf("%s failed with %q, want the failure of a named run: %q", name, outcome.Failure, named[name])
		}
		if want := []ReusedStep{{Step: 1, From: stepOrigin("a", "1", 1)}}; !reflect.DeepEqual(outcome.Reused, want) {
			t.Errorf("%s reused %v, want %v", name, outcome.Reused, want)
		}
		// A proof whose step reused an execution and failed its own
		// expectation is a proof that ran.
		if len(feature.Result.NotRun) != 0 {
			t.Errorf("%s: not run %v", name, feature.Result.NotRun)
		}
	}
}

// TestStepReuseDeliveryProof: the steps of a delivery proof neither take an
// execution nor lend one, whichever of the two features comes first.
func TestStepReuseDeliveryProof(t *testing.T) {
	for _, other := range []string{"aaa", "zzz"} {
		t.Run("with "+other+" beside the delivery feature", func(t *testing.T) {
			root, _ := deliveryRepo(t)
			// The other feature holds one task, which runs the command of
			// the delivery task.
			plan := strings.Replace(portfolioPlan(other, 1, false), `["go", "test", "./`+other+`/pkg1"]`, `["grep", "-q", "released", "notes.txt"]`, 1)
			setupApprovedFeature(t, root, other, plan)
			// The delivery task passes on a tree with an uncommitted path:
			// it holds no attestation, and the commit below makes its pass
			// one that a run can attest.
			factsFile(t, root, "notes.txt", "released\nand announced\n")
			completeDelivery(t, root, "1")
			completeDelivery(t, root, "2")
			if _, err := CompleteAllTasks(context.Background(), root, other, passingRunner(1)); err != nil {
				t.Fatalf("complete %s: %v", other, err)
			}
			if record := deliveryRecord(t, root, "1"); record.Attestation != nil {
				t.Fatalf("the delivery task holds the attestation %+v before the run", record.Attestation)
			}
			factsGit(t, root, "add", "-A")
			factsGit(t, root, "commit", "-qm", "the delivery")
			head := factsGit(t, root, "rev-parse", "HEAD")

			runner := passingRunner(3)
			result, err := VerifyPortfolio(context.Background(), root, true, false, runner, PortfolioOptions{})
			if err != nil {
				t.Fatalf("the portfolio run: %v", err)
			}
			grep := 0
			for _, name := range provedCommands(runner) {
				if name == "grep" {
					grep++
				}
			}
			if grep != 2 {
				t.Errorf("the command of the delivery proof started %d times, want 2: %v", grep, provedCommands(runner))
			}
			want := []string{deliveryFeature + "=proven", other + "=proven"}
			slices.Sort(want)
			requireOutcomes(t, "the run", result, want...)
			if result.Reused != 0 {
				t.Errorf("the run counts %d reused steps, want none", result.Reused)
			}
			// The delivery task is attested by its own execution.
			record := deliveryRecord(t, root, "1")
			if record.Attestation == nil || record.Attestation.Commit != head {
				t.Errorf("the delivery task holds the attestation %+v, want one at %s", record.Attestation, head)
			}
			if step := record.Steps[0]; step.ReusedFrom != nil || step.DurationMS == nil {
				t.Errorf("the step of the delivery proof recorded %+v, want an execution of its own", step)
			}
			if step := loadLedger(t, root, other).Tasks["1"].Steps[0]; step.ReusedFrom != nil || step.DurationMS == nil {
				t.Errorf("the step of %s recorded %+v, want an execution of its own", other, step)
			}
		})
	}
}

// TestStepReuseWithoutNoteFiles: a run that cannot make the directory of its
// note files cannot tell a step that started Walden on its root. It executes
// every step and says why.
func TestStepReuseWithoutNoteFiles(t *testing.T) {
	root := sharedPortfolio(t, map[string]string{"a": sharedPlan("a", 2), "b": sharedPlan("b", 2)})
	missing := ownTemporaryDirectory(t, filepath.Join(t.TempDir(), "missing"))
	runner := passingRunner(4)
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	requireOutcomes(t, "the run", result, "a=proven", "b=proven")
	if n := len(runner.Calls()); n != 4 || result.Reused != 0 {
		t.Errorf("without note files: %d starts and %d reused steps, want 4 and 0", n, result.Reused)
	}
	if !strings.Contains(result.ReuseUnavailable, missing) {
		t.Errorf("the run says %q about its note files, want the cause naming the missing directory", result.ReuseUnavailable)
	}
	for _, name := range []string{"a", "b"} {
		for id, record := range loadLedger(t, root, name).Tasks {
			if step := record.Steps[0]; step.ReusedFrom != nil || step.DurationMS == nil {
				t.Errorf("%s task %s recorded %+v, want an execution of its own", name, id, step)
			}
		}
	}
}

// TestNamedRunsReuseNothing: a run with a feature name, and the run that
// adoption makes for each feature, execute every step and name no execution.
func TestNamedRunsReuseNothing(t *testing.T) {
	root := sharedPortfolio(t, map[string]string{"a": sharedPlan("a", 2), "b": sharedPlan("b", 2)})
	for _, run := range []struct {
		name, feature string
		call          func(runner shell.Runner) (VerifyResult, error)
	}{
		{"a named run", "a", func(runner shell.Runner) (VerifyResult, error) {
			return Verify(context.Background(), root, "a", false, false, runner)
		}},
		{"the run of adoption", "b", func(runner shell.Runner) (VerifyResult, error) {
			return VerifyWithOptions(context.Background(), root, "b", false, false, runner, VerifyOptions{
				StepReused: func(event VerifyStepReuse) { t.Errorf("the run of adoption observed the reuse %+v", event) },
			})
		}},
	} {
		runner := passingRunner(2)
		result, err := run.call(runner)
		if err != nil {
			t.Fatalf("%s: %v", run.name, err)
		}
		if n := len(runner.Calls()); n != 2 {
			t.Errorf("%s: %d starts, want 2", run.name, n)
		}
		if len(result.Outcomes) != 2 {
			t.Fatalf("%s: %d outcomes, want one for each of the two tasks", run.name, len(result.Outcomes))
		}
		for _, outcome := range result.Outcomes {
			if len(outcome.Reused) != 0 {
				t.Errorf("%s: task %s reused %v", run.name, outcome.TaskID, outcome.Reused)
			}
			if step := loadLedger(t, root, run.feature).Tasks[outcome.TaskID].Steps[0]; step.ReusedFrom != nil || step.DurationMS == nil {
				t.Errorf("%s: task %s recorded %+v, want an execution of its own", run.name, outcome.TaskID, step)
			}
		}
	}
}

// TestPortfolioReuseEvents: a reuse is observed when it happens, between the
// start and the end of the proof of its task. The hooks and the double write
// one log.
func TestPortfolioReuseEvents(t *testing.T) {
	// The task of b holds a step that a has run and a step of its own.
	const head = "---\nstatus: approved\napproved_at: 2026-03-23T10:00:00Z\nlast_modified: 2026-03-23T10:00:00Z\nsource_design_approved_at: 2026-03-23T09:30:00Z\n---\n\n# Implementation Plan\n\n"
	const mixed = head + "- [ ] 1. Task 1\n  - Requirements: `R1`\n  - Design: Task Store\n  - Verification:\n    - command: [\"go\", \"test\", \"./shared\"]\n    - command: [\"go\", \"test\", \"./b/own\"]\n"
	root := sharedPortfolio(t, map[string]string{"a": sharedPlan("a", 1), "b": mixed})
	var log []string
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
		log = append(log, "run "+args[len(args)-1])
		return shell.Response{Stdout: "ok"}, nil
	})
	options := PortfolioOptions{
		TaskStarted: func(e PortfolioTaskStart) {
			log = append(log, fmt.Sprintf("start %s (%d/%d) task %s (%d/%d)", e.Feature, e.FeatureIndex, e.FeatureTotal, e.TaskID, e.Index, e.Total))
		},
		TaskFinished: func(e PortfolioTaskFinish) {
			log = append(log, fmt.Sprintf("end %s task %s", e.Feature, e.TaskID))
		},
		StepReused: func(e PortfolioStepReuse) {
			log = append(log, fmt.Sprintf("reuse %s (%d/%d) task %s (%d/%d) step %d from %s %s %d", e.Feature, e.FeatureIndex, e.FeatureTotal, e.TaskID, e.Index, e.Total, e.Step, e.From.Feature, e.From.Task, e.From.Step))
		},
	}
	if _, err := VerifyPortfolio(context.Background(), root, false, false, runner, options); err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	want := []string{
		"start a (1/2) task 1 (1/1)", "run ./shared", "end a task 1",
		"start b (2/2) task 1 (1/1)", "reuse b (2/2) task 1 (1/1) step 1 from a 1 1", "run ./b/own", "end b task 1",
	}
	if !reflect.DeepEqual(log, want) {
		t.Errorf("events and commands:\n%s\nwant:\n%s", strings.Join(log, "\n"), strings.Join(want, "\n"))
	}
}
