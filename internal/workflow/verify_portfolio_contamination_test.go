package workflow

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
)

// failingCaptures lists one tree until capture failFrom, counted from one,
// and fails from that capture on: git that stops answering.
type failingCaptures struct {
	listing  string
	failFrom int
	captures int
}

func (r *failingCaptures) Run(_ context.Context, _ string, args ...string) (shell.Response, error) {
	if len(args) > 0 && args[0] == "--no-optional-locks" {
		args = args[1:]
	}
	if len(args) >= 4 && args[2] == "ls-tree" && args[3] == "-r" {
		r.captures++
		if r.captures >= r.failFrom {
			return shell.Response{}, errors.New("git unavailable")
		}
		return shell.Response{ExitCode: 0, Stdout: r.listing}, nil
	}
	return shell.Response{ExitCode: 0}, nil
}

const conflictedLedger = "<<<<<<< HEAD\n{}\n=======\n{}\n>>>>>>> other\n"

// contaminationPortfolio holds four features. alpha and beta have two stale
// tasks each. gamma is completed on the tree the run finds, so it has nothing
// to prove. The ledger of zeta cannot be read. alpha, beta and gamma each
// hold an entry of a task id that is not in their plan. It returns the bytes
// the ledger of zeta had while it could be read.
func contaminationPortfolio(t *testing.T) (root string, zeta []byte) {
	t.Helper()
	root = stalePortfolio(t, "alpha", "beta")
	for _, name := range []string{"gamma", "zeta"} {
		completeFeature(t, root, name, 2)
	}
	for _, name := range []string{"alpha", "beta", "gamma"} {
		addOrphan(t, root, name)
	}
	zeta, err := os.ReadFile(evidence.DocumentPath(root, "zeta"))
	if err != nil {
		t.Fatalf("read the ledger of zeta: %v", err)
	}
	if err := os.WriteFile(evidence.DocumentPath(root, "zeta"), []byte(conflictedLedger), 0o644); err != nil {
		t.Fatalf("write the ledger of zeta: %v", err)
	}
	return root, zeta
}

func TestPortfolioStopsAtAContamination(t *testing.T) {
	const tail = "; the run is contaminated and started no further proof: a new run is needed"
	steady := func() shell.Runner { return &captureListings{listings: []string{identityAfter}} }
	type written struct{ result, integrity string }
	cases := []struct {
		name     string
		identity func() shell.Runner
		// mutating is the proof that changes the tree, when one does.
		mutating string
		proofs   []string
		outcomes []string
		failed   []string // the failed tasks of alpha
		notRun   map[string][]string
		cause    Contamination
		warning  string
		// records holds what the run wrote, by feature and task. Every other
		// record must be the one the ledger held before the run.
		records map[string]written
		// orphans names the features whose orphaned entry is still there.
		orphans  []string
		captures int
	}{
		{
			name: "a proof changes the tree in the first task of the first feature", identity: steady, mutating: "./alpha/pkg1",
			proofs:   []string{"./alpha/pkg1"},
			outcomes: []string{"alpha=failed", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			failed:   []string{"1"}, notRun: map[string][]string{"alpha": {"2"}},
			cause:   Contamination{Feature: "alpha", Task: "1", Cause: ContaminationProof, Paths: []string{"main.go"}},
			warning: "proof side effects of task 1 of alpha modified the repository: main.go" + tail,
			records: map[string]written{"alpha/1": {evidence.ResultFailed, "mutated"}},
			orphans: []string{"alpha", "beta", "gamma"},
		},
		{
			name: "a proof changes the tree in the second task of the first feature", identity: steady, mutating: "./alpha/pkg2",
			proofs:   []string{"./alpha/pkg1", "./alpha/pkg2"},
			outcomes: []string{"alpha=failed", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			failed:   []string{"2"}, notRun: map[string][]string{},
			cause:   Contamination{Feature: "alpha", Task: "2", Cause: ContaminationProof, Paths: []string{"main.go"}},
			warning: "proof side effects of task 2 of alpha modified the repository: main.go" + tail,
			records: map[string]written{"alpha/1": {evidence.ResultPassed, "pure"}, "alpha/2": {evidence.ResultFailed, "mutated"}},
			// Every selected proof of alpha ran: the run finished the feature.
			orphans: []string{"beta", "gamma"},
		},
		{
			// Captures 1 to 4 belong to alpha: the start, after its first
			// proof, before and after its second. Capture 5 precedes the
			// first proof of beta and finds another tree.
			name: "the tree changes between two features",
			identity: func() shell.Runner {
				return &captureListings{listings: []string{identityAfter, identityAfter, identityAfter, identityAfter, identityLater}}
			},
			proofs:   []string{"./alpha/pkg1", "./alpha/pkg2"},
			outcomes: []string{"alpha=proven", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			notRun:   map[string][]string{"beta": {"1", "2"}},
			cause:    Contamination{Feature: "beta", Task: "1", Cause: ContaminationBoundary, Paths: []string{"main.go"}},
			warning:  "the working tree changed before the proof of task 1 of beta: main.go" + tail,
			records:  map[string]written{"alpha/1": {evidence.ResultPassed, "pure"}, "alpha/2": {evidence.ResultPassed, "pure"}},
			orphans:  []string{"beta", "gamma"},
			// The second task of beta costs no capture.
			captures: 5,
		},
		{
			name:     "no identity before the first proof",
			identity: func() shell.Runner { return &failingCaptures{listing: identityAfter, failFrom: 1} },
			proofs:   []string{},
			outcomes: []string{"alpha=not-run", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			notRun:   map[string][]string{"alpha": {"1", "2"}},
			cause:    Contamination{Feature: "alpha", Task: "1", Cause: ContaminationIdentity},
			warning:  "no code identity could be captured for the proof of task 1 of alpha: restore usable Git" + tail,
			records:  map[string]written{},
			orphans:  []string{"alpha", "beta", "gamma"},
		},
		{
			name:     "no identity after a proof",
			identity: func() shell.Runner { return &failingCaptures{listing: identityAfter, failFrom: 2} },
			proofs:   []string{"./alpha/pkg1"},
			outcomes: []string{"alpha=failed", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			failed:   []string{"1"}, notRun: map[string][]string{"alpha": {"2"}},
			cause:   Contamination{Feature: "alpha", Task: "1", Cause: ContaminationIdentity},
			warning: "no code identity could be captured for the proof of task 1 of alpha: restore usable Git" + tail,
			records: map[string]written{"alpha/1": {evidence.ResultFailed, "identity-unavailable"}},
			orphans: []string{"alpha", "beta", "gamma"},
		},
		{
			name:     "no identity before a later proof",
			identity: func() shell.Runner { return &failingCaptures{listing: identityAfter, failFrom: 3} },
			proofs:   []string{"./alpha/pkg1"},
			outcomes: []string{"alpha=not-run", "beta=not-run", "gamma=not-run", "zeta=not-run"},
			notRun:   map[string][]string{"alpha": {"2"}},
			cause:    Contamination{Feature: "alpha", Task: "2", Cause: ContaminationIdentity},
			warning:  "no code identity could be captured for the proof of task 2 of alpha: restore usable Git" + tail,
			records:  map[string]written{"alpha/1": {evidence.ResultPassed, "pure"}},
			orphans:  []string{"alpha", "beta", "gamma"},
		},
	}
	readable := []string{"alpha", "beta", "gamma"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, zeta := contaminationPortfolio(t)
			identity := tc.identity()
			overrideIdentityRunner(t, identity)
			before := waldenBytes(t, root)
			recorded := map[string]evidence.Document{}
			for _, name := range readable {
				recorded[name] = loadLedger(t, root, name)
			}
			ran := []string{}
			runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
				target := args[len(args)-1]
				ran = append(ran, target)
				if target == tc.mutating {
					// The proof changes the tree: every later capture lists it.
					identity.(*captureListings).listings = []string{identityLater}
				}
				return shell.Response{Stdout: "ok"}, nil
			})
			result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})

			// No proof starts once the run is contaminated.
			if !reflect.DeepEqual(ran, tc.proofs) {
				t.Errorf("proofs ran as %v, want %v", ran, tc.proofs)
			}
			if err != nil {
				t.Fatalf("the portfolio run: %v", err)
			}
			requireOutcomes(t, "the run", result, tc.outcomes...)

			// The contamination names the feature, the task and the paths.
			if result.Contamination == nil {
				t.Fatal("the result names no contamination")
			}
			if got := *result.Contamination; !reflect.DeepEqual(got, tc.cause) {
				t.Errorf("contamination = %+v, want %+v", got, tc.cause)
			}
			if got := result.Contamination.Warning(); got != tc.warning {
				t.Errorf("warning = %q, want %q", got, tc.warning)
			}
			if listings, counted := identity.(*captureListings); counted && tc.captures != 0 && listings.captures != tc.captures {
				t.Errorf("the run captured the tree %d times, want %d", listings.captures, tc.captures)
			}

			// The tasks not run are listed under the feature the run was in.
			// A later feature is not read: the run says nothing about it.
			for _, feature := range result.Features {
				verified := feature.Result
				if want := tc.notRun[feature.Name]; len(verified.NotRun) != len(want) || (len(want) > 0 && !reflect.DeepEqual(verified.NotRun, want)) {
					t.Errorf("%s: tasks not run = %v, want %v", feature.Name, verified.NotRun, want)
				}
				if feature.Cause != "" || len(verified.Warnings) != 0 {
					t.Errorf("%s: cause %q and warnings %v, want none: the warning of the contamination is the one of the run", feature.Name, feature.Cause, verified.Warnings)
				}
				if feature.Name != tc.cause.Feature && feature.Outcome == OutcomeNotRun && (len(verified.Outcomes) != 0 || len(verified.Skipped) != 0 || len(verified.Pruned) != 0) {
					t.Errorf("%s was read after the contamination: %+v", feature.Name, verified)
				}
			}
			alpha := featureOf(t, result, "alpha").Result
			if len(alpha.Failed) != len(tc.failed) || (len(tc.failed) > 0 && !reflect.DeepEqual(alpha.Failed, tc.failed)) {
				t.Errorf("alpha: failed tasks = %v, want %v", alpha.Failed, tc.failed)
			}
			if tc.mutating != "" {
				// The proof passed its assertions and is rejected for what
				// it did to the tree, with the path it changed.
				outcome := alpha.Outcomes[len(alpha.Outcomes)-1]
				want := "verification policy: working tree changed while task " + tc.cause.Task + " proof ran: modified paths: main.go"
				if outcome.Passed || outcome.Failure != want {
					t.Errorf("the outcome of the proof that changed the tree: passed = %v, failure %q, want %q", outcome.Passed, outcome.Failure, want)
				}
				record := loadLedger(t, root, "alpha").Tasks[tc.cause.Task]
				if record.Execution == nil || record.Execution.AssertionResult != evidence.ResultPassed || !reflect.DeepEqual(record.Execution.ChangedPaths, []string{"main.go"}) {
					t.Errorf("the record of the proof that changed the tree: execution %+v, want passed assertions and the changed path", record.Execution)
				}
			}

			// Nothing changes but the records of the proofs that ran: the
			// other records, the orphaned entries of the features the run
			// did not finish, and every later ledger byte for byte.
			wantChanged := []string{}
			if len(tc.records) > 0 {
				wantChanged = []string{ledgerFile("alpha")}
			}
			if changed := changedFiles(t, root, before); !reflect.DeepEqual(changed, wantChanged) {
				t.Errorf("the run changed %v under .walden, want %v", changed, wantChanged)
			}
			kept := map[string]bool{}
			for _, name := range tc.orphans {
				kept[name] = true
			}
			for _, name := range readable {
				ledger := loadLedger(t, root, name)
				for _, id := range []string{"1", "2"} {
					record := ledger.Tasks[id]
					want, rewritten := tc.records[name+"/"+id]
					switch {
					case !rewritten:
						if !reflect.DeepEqual(record, recorded[name].Tasks[id]) {
							t.Errorf("%s task %s: the record changed, and its proof did not run", name, id)
						}
					case record.Result != want.result || record.Execution == nil || record.Execution.Integrity != want.integrity:
						t.Errorf("%s task %s: recorded %s with execution %+v, want %s and %s", name, id, record.Result, record.Execution, want.result, want.integrity)
					}
				}
				_, present := ledger.Tasks["9"]
				removed := featureOf(t, result, name).Result.Pruned
				if present != kept[name] || (len(removed) > 0) == kept[name] {
					t.Errorf("%s: the orphaned entry is present = %v and the result names the removal of %v, want present = %v", name, present, removed, kept[name])
				}
			}

			if tc.mutating != "./alpha/pkg2" {
				return
			}
			// The file is restored: the next run skips the first task of
			// alpha, whose pass was accepted and saved, and proves the
			// second again. The ledger of zeta is given back first: what a
			// run does with a ledger it cannot read is not the matter here.
			if err := os.WriteFile(evidence.DocumentPath(root, "zeta"), zeta, 0o644); err != nil {
				t.Fatalf("restore the ledger of zeta: %v", err)
			}
			overrideIdentityRunner(t, identityYielding(identityAfter))
			again := passingRunner(3)
			result, err = VerifyPortfolio(context.Background(), root, false, false, again, PortfolioOptions{})
			if err != nil {
				t.Fatalf("the run on the restored tree: %v", err)
			}
			if got, want := proofTargets(again), []string{"./alpha/pkg2", "./beta/pkg1", "./beta/pkg2"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("the run on the restored tree proved %v, want %v", got, want)
			}
			requireOutcomes(t, "on the restored tree", result, "alpha=proven", "beta=proven", "gamma=nothing-to-verify", "zeta=nothing-to-verify")
			if skipped := featureOf(t, result, "alpha").Result.Skipped; !reflect.DeepEqual(skipped, []string{"1"}) || result.Contamination != nil {
				t.Errorf("on the restored tree: alpha skipped %v and the contamination is %+v, want task 1 skipped and none", skipped, result.Contamination)
			}
		})
	}

	t.Run("the warning lists ten paths, then the number of the others", func(t *testing.T) {
		paths := []string{"a01", "a02", "a03", "a04", "a05", "a06", "a07", "a08", "a09", "a10", "a11", "a12"}
		got := Contamination{Feature: "alpha", Task: "1.2", Cause: ContaminationBoundary, Paths: paths}.Warning()
		want := "the working tree changed before the proof of task 1.2 of alpha: a01, a02, a03, a04, a05, a06, a07, a08, a09, a10, +2 more" + tail
		if got != want {
			t.Errorf("warning = %q, want %q", got, want)
		}
	})
}
