package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/testutil"
)

// portfolioPlan is an approved plan of count top-level leaves. Each command
// names its feature and its task, so a test can tell whose proof ran. With
// done the boxes are checked and no ledger exists: the tasks read unrecorded
// and a run selects them.
func portfolioPlan(name string, count int, done bool) string {
	var plan strings.Builder
	plan.WriteString("---\nstatus: approved\napproved_at: 2026-03-23T10:00:00Z\nlast_modified: 2026-03-23T10:00:00Z\nsource_design_approved_at: 2026-03-23T09:30:00Z\n---\n\n# Implementation Plan\n\n")
	box := " "
	if done {
		box = "x"
	}
	for id := 1; id <= count; id++ {
		fmt.Fprintf(&plan, "- [%s] %d. Task %d\n  - Requirements: `R1`\n  - Design: Task Store\n  - Verification:\n    - command: [\"go\", \"test\", \"./%s/pkg%d\"]\n", box, id, id, name, id)
	}
	return plan.String()
}

// completeFeature writes an approved feature of count tasks and completes
// them under the identity runner of the moment.
func completeFeature(t *testing.T, root, name string, count int) {
	t.Helper()
	setupApprovedFeature(t, root, name, portfolioPlan(name, count, false))
	if _, err := CompleteAllTasks(context.Background(), root, name, passingRunner(count)); err != nil {
		t.Fatalf("complete %s: %v", name, err)
	}
}

// stalePortfolio returns a root whose features hold two completed tasks each,
// recorded under identityBefore, and leaves the identity runner at
// identityAfter: every task reads stale-code.
func stalePortfolio(t *testing.T, names ...string) string {
	t.Helper()
	root := t.TempDir()
	overrideIdentityRunner(t, identityYielding(identityBefore))
	for _, name := range names {
		completeFeature(t, root, name, 2)
	}
	overrideIdentityRunner(t, identityYielding(identityAfter))
	return root
}

// captureListings answers the git invocations behind a capture. Capture
// number n, counted from one, lists listings[n-1], and the last listing is
// repeated: a tree that changes at a chosen capture. It counts the captures.
type captureListings struct {
	listings []string
	captures int
}

func (r *captureListings) Run(_ context.Context, _ string, args ...string) (shell.Response, error) {
	if len(args) > 0 && args[0] == "--no-optional-locks" {
		args = args[1:]
	}
	// A capture lists its revision once.
	if len(args) >= 4 && args[2] == "ls-tree" && args[3] == "-r" {
		index := min(r.captures, len(r.listings)-1)
		r.captures++
		return shell.Response{ExitCode: 0, Stdout: r.listings[index]}, nil
	}
	return shell.Response{ExitCode: 0}, nil
}

// identityOf is the code identity of a tree that lists as listing.
func identityOf(t *testing.T, listing string) string {
	t.Helper()
	manifest, ok := evidence.CaptureManifest(context.Background(), identityYielding(listing), t.TempDir())
	if !ok {
		t.Fatal("the listing gives no manifest")
	}
	return manifest.Digest()
}

// waldenBytes reads every file under .walden, by path.
func waldenBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, ".walden"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read the files under .walden: %v", err)
	}
	return files
}

// changedFiles names the files under .walden that differ from before, from
// the root and in path order.
func changedFiles(t *testing.T, root string, before map[string]string) []string {
	t.Helper()
	after := waldenBytes(t, root)
	changed := []string{}
	for path, content := range after {
		if old, existed := before[path]; !existed || old != content {
			changed = append(changed, strings.TrimPrefix(path, root+string(filepath.Separator)))
		}
	}
	for path := range before {
		if _, exists := after[path]; !exists {
			changed = append(changed, strings.TrimPrefix(path, root+string(filepath.Separator)))
		}
	}
	sort.Strings(changed)
	return changed
}

// ledgerFile is the path of a ledger from the root, as changedFiles names it.
func ledgerFile(name string) string {
	return filepath.Join(".walden", "evidence", name+".json")
}

// featureOf returns the entry of a feature in the result of a portfolio run.
// It fails the test when the result holds none, so no test reads a feature
// the run did not report.
func featureOf(t *testing.T, result PortfolioResult, name string) PortfolioFeature {
	t.Helper()
	for _, feature := range result.Features {
		if feature.Name == name {
			return feature
		}
	}
	t.Fatalf("the result holds no feature %s: features = %v", name, outcomeRows(result))
	return PortfolioFeature{}
}

// outcomeRows lists the features of a result as name=outcome, in the order
// the result holds them.
func outcomeRows(result PortfolioResult) []string {
	rows := []string{}
	for _, feature := range result.Features {
		rows = append(rows, feature.Name+"="+feature.Outcome)
	}
	return rows
}

func requireOutcomes(t *testing.T, label string, result PortfolioResult, want ...string) {
	t.Helper()
	if got := outcomeRows(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: features = %v, want %v", label, got, want)
	}
}

func loadLedger(t *testing.T, root, name string) evidence.Document {
	t.Helper()
	ledger, err := evidence.Load(root, name)
	if err != nil {
		t.Fatalf("load the ledger of %s: %v", name, err)
	}
	return ledger
}

// addOrphan copies the record of task 1 of a feature under an id that is not
// in its plan.
func addOrphan(t *testing.T, root, name string) {
	t.Helper()
	ledger := loadLedger(t, root, name)
	record, recorded := ledger.Tasks["1"]
	if !recorded {
		t.Fatalf("the ledger of %s holds no record of task 1", name)
	}
	ledger.Tasks["9"] = record
	if err := evidence.Save(root, ledger); err != nil {
		t.Fatalf("save the ledger of %s: %v", name, err)
	}
}

// maskedLedger reads a ledger as a generic object with the two fields that
// depend on the clock masked: when a record was verified and how long each
// step took.
func maskedLedger(t *testing.T, root, name string) any {
	t.Helper()
	data, err := os.ReadFile(evidence.DocumentPath(root, name))
	if err != nil {
		t.Fatalf("read the ledger of %s: %v", name, err)
	}
	var document any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode the ledger of %s: %v", name, err)
	}
	var mask func(value any)
	mask = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			for key, item := range typed {
				if key == "verified_at" || key == "duration_ms" {
					typed[key] = "masked"
					continue
				}
				mask(item)
			}
		case []any:
			for _, item := range typed {
				mask(item)
			}
		}
	}
	mask(document)
	return document
}

func TestPortfolioProvesEveryFeatureInOrder(t *testing.T) {
	t.Run("the proofs run in name order and plan order, on one code identity", func(t *testing.T) {
		// Three features written out of name order, every record stale-code.
		names := []string{"alpha", "beta", "gamma"}
		root := stalePortfolio(t, "beta", "alpha", "gamma")
		captures := &captureListings{listings: []string{identityAfter}}
		overrideIdentityRunner(t, captures)
		runner := passingRunner(6)
		result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		everyProof := []string{"./alpha/pkg1", "./alpha/pkg2", "./beta/pkg1", "./beta/pkg2", "./gamma/pkg1", "./gamma/pkg2"}
		if got := proofTargets(runner); !reflect.DeepEqual(got, everyProof) {
			t.Fatalf("proofs ran as %v, want %v", got, everyProof)
		}
		requireOutcomes(t, "the run", result, "alpha=proven", "beta=proven", "gamma=proven")
		// One capture before the first proof of the run, one after each
		// proof and one before each proof but the first: 2n for n proofs.
		if captures.captures != 12 {
			t.Errorf("the run captured the tree %d times, want 12 for 6 proofs", captures.captures)
		}
		current := identityOf(t, identityAfter)
		for _, name := range names {
			for id, record := range loadLedger(t, root, name).Tasks {
				if record.CodeIdentity != current || record.Result != evidence.ResultPassed {
					t.Errorf("%s task %s: recorded %s on %s, want a pass on the tree the run started from, %s", name, id, record.Result, record.CodeIdentity, current)
				}
			}
			if skipped := featureOf(t, result, name).Result.Skipped; len(skipped) != 0 {
				t.Errorf("%s: skipped %v, want every task proven", name, skipped)
			}
		}

		// The records are those the loop of named runs writes on the same
		// tree: no field and no mark of the run.
		twin := stalePortfolio(t, "beta", "alpha", "gamma")
		for _, name := range names {
			if _, err := Verify(context.Background(), twin, name, false, false, passingRunner(2)); err != nil {
				t.Fatalf("the named run of %s: %v", name, err)
			}
			if got, want := maskedLedger(t, root, name), maskedLedger(t, twin, name); !reflect.DeepEqual(got, want) {
				t.Errorf("the ledger of %s differs from the one a named run writes:\n got %v\nwant %v", name, got, want)
			}
		}

		// With every task verified no proof runs and the tree is captured
		// once, whatever the number of features.
		idleCaptures := &captureListings{listings: []string{identityAfter}}
		overrideIdentityRunner(t, idleCaptures)
		idle := passingRunner(0)
		result, err = VerifyPortfolio(context.Background(), root, false, false, idle, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the run with every task verified: %v", err)
		}
		if len(idle.Calls()) != 0 || idleCaptures.captures != 1 {
			t.Errorf("with every task verified: %d proofs and %d captures, want 0 and 1", len(idle.Calls()), idleCaptures.captures)
		}
		requireOutcomes(t, "with every task verified", result, "alpha=nothing-to-verify", "beta=nothing-to-verify", "gamma=nothing-to-verify")
		for _, name := range names {
			if skipped := featureOf(t, result, name).Result.Skipped; !reflect.DeepEqual(skipped, []string{"1", "2"}) {
				t.Errorf("%s: skipped %v, want both tasks skipped as verified", name, skipped)
			}
		}

		// With --all every completed task is proven again.
		forced := passingRunner(6)
		result, err = VerifyPortfolio(context.Background(), root, true, false, forced, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the run with --all: %v", err)
		}
		if got := proofTargets(forced); !reflect.DeepEqual(got, everyProof) {
			t.Fatalf("with --all proofs ran as %v, want %v", got, everyProof)
		}
		requireOutcomes(t, "with --all", result, "alpha=proven", "beta=proven", "gamma=proven")
	})

	t.Run("a probe runs once for all the features", func(t *testing.T) {
		root := stalePortfolio(t, "alpha", "beta", "gamma")
		writeProbes(t, root, "- tool: [\"tool\", \"--version\"]\n")
		probes := 0
		overrideProbeRunner(t, probeFunc(func(context.Context, string, ...string) (shell.Response, error) {
			probes++
			return shell.Response{Stdout: fmt.Sprintf("tool %d", probes)}, nil
		}))
		result, err := VerifyPortfolio(context.Background(), root, false, false, passingRunner(6), PortfolioOptions{})
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		requireOutcomes(t, "the run", result, "alpha=proven", "beta=proven", "gamma=proven")
		if probes != 1 {
			t.Fatalf("the probe ran %d times in a run over three features, want once", probes)
		}
		for _, name := range []string{"alpha", "beta", "gamma"} {
			for id, record := range loadLedger(t, root, name).Tasks {
				if record.Profile["tool"] != "tool 1" {
					t.Errorf("%s task %s: the record holds the probe value %q, want the one of the single execution", name, id, record.Profile["tool"])
				}
			}
		}
		// A run that selects no task is a new command run: one more
		// execution of the probe, whatever the number of features.
		resetProfileCaptureForTests()
		idle := passingRunner(0)
		result, err = VerifyPortfolio(context.Background(), root, false, false, idle, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the run with every task verified: %v", err)
		}
		requireOutcomes(t, "with every task verified", result, "alpha=nothing-to-verify", "beta=nothing-to-verify", "gamma=nothing-to-verify")
		if probes != 2 || len(idle.Calls()) != 0 {
			t.Errorf("with every task verified: the probe ran %d times in all and %d proofs ran, want 2 and 0", probes, len(idle.Calls()))
		}
	})

	t.Run("a command that tasks and features repeat runs each time", func(t *testing.T) {
		root := t.TempDir()
		overrideIdentityRunner(t, identityYielding(identityBefore))
		for _, name := range []string{"one", "two"} {
			// Every task of both features declares the same command.
			setupApprovedFeature(t, root, name, strings.ReplaceAll(strings.ReplaceAll(portfolioPlan(name, 2, false), "./"+name+"/pkg1", "./shared"), "./"+name+"/pkg2", "./shared"))
			if _, err := CompleteAllTasks(context.Background(), root, name, passingRunner(2)); err != nil {
				t.Fatalf("complete %s: %v", name, err)
			}
		}
		overrideIdentityRunner(t, identityYielding(identityAfter))
		runner := passingRunner(4)
		result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		if got, want := proofTargets(runner), []string{"./shared", "./shared", "./shared", "./shared"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("proofs ran as %v, want %v", got, want)
		}
		requireOutcomes(t, "the run", result, "one=proven", "two=proven")
	})
}

func TestPortfolioReadsStatesAtTheTurn(t *testing.T) {
	root := stalePortfolio(t, "alpha", "beta")
	var ran []string
	var runner shell.Runner
	runner = runnerFunc(func(ctx context.Context, _ string, args ...string) (shell.Response, error) {
		target := args[len(args)-1]
		ran = append(ran, target)
		// The first proof of alpha runs a named run on beta, as a step that
		// starts walden verify beta does.
		if target == "./alpha/pkg1" {
			if _, err := Verify(ctx, root, "beta", false, false, runner); err != nil {
				t.Errorf("the named run of beta inside the proof of alpha: %v", err)
			}
		}
		return shell.Response{Stdout: "ok"}, nil
	})
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	// The proofs of beta ran once, inside the first proof of alpha.
	if want := []string{"./alpha/pkg1", "./beta/pkg1", "./beta/pkg2", "./alpha/pkg2"}; !reflect.DeepEqual(ran, want) {
		t.Fatalf("proofs ran as %v, want %v", ran, want)
	}
	requireOutcomes(t, "the run", result, "alpha=proven", "beta=nothing-to-verify")
	if beta := featureOf(t, result, "beta").Result; !reflect.DeepEqual(beta.Skipped, []string{"1", "2"}) || len(beta.Outcomes) != 0 {
		t.Errorf("at its turn beta skipped %v and proved %d task(s), want both skipped as verified", beta.Skipped, len(beta.Outcomes))
	}
}

func TestPortfolioTreatsDeliveryAsANamedRun(t *testing.T) {
	// The delivery feature of the attestation tests, in a real repository,
	// and a second feature after it in name order.
	root, _ := deliveryRepo(t)
	setupApprovedFeature(t, root, "zeta", portfolioPlan("zeta", 1, false))
	factsFile(t, root, "notes.txt", "released\nand announced\n")
	completeDelivery(t, root, "1")
	completeDelivery(t, root, "2")
	if _, err := CompleteAllTasks(context.Background(), root, "zeta", passingRunner(1)); err != nil {
		t.Fatalf("complete zeta: %v", err)
	}
	if record := deliveryRecord(t, root, "1"); record.Attestation != nil {
		t.Fatal("the fixture must complete the delivery on uncommitted work")
	}

	// With an uncommitted path the delivery task is verified and skipped.
	runner := testutil.NewFakeRunner()
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the run with an uncommitted path: %v", err)
	}
	requireOutcomes(t, "with an uncommitted path", result, deliveryFeature+"=nothing-to-verify", "zeta=nothing-to-verify")
	if skipped := featureOf(t, result, deliveryFeature).Result.Skipped; len(runner.Calls()) != 0 || !reflect.DeepEqual(skipped, []string{"1", "2"}) {
		t.Fatalf("with an uncommitted path: %d proofs ran, skipped %v, want none run and both skipped", len(runner.Calls()), skipped)
	}

	factsGit(t, root, "add", "-A")
	factsGit(t, root, "commit", "-qm", "the delivery")
	head := factsGit(t, root, "rev-parse", "HEAD")

	// The verify run of adoption does not attest: it would leave the task
	// unproven on the committed tree.
	runner = testutil.NewFakeRunner()
	if _, err := VerifyWithOptions(context.Background(), root, deliveryFeature, false, false, runner, VerifyOptions{}); err != nil {
		t.Fatalf("the verify run of adoption: %v", err)
	}
	if len(runner.Calls()) != 0 {
		t.Fatalf("the verify run of adoption ran %d proofs, want none", len(runner.Calls()))
	}

	// The portfolio run proves the delivery task and attests it, as walden
	// verify on the feature does.
	runner = passing()
	result, err = VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the run on the committed tree: %v", err)
	}
	if got := provedCommands(runner); !reflect.DeepEqual(got, []string{"grep"}) {
		t.Fatalf("on the committed tree: proofs run = %v, want the delivery proof alone", got)
	}
	requireOutcomes(t, "on the committed tree", result, deliveryFeature+"=proven", "zeta=nothing-to-verify")
	delivery := featureOf(t, result, deliveryFeature).Result
	if !reflect.DeepEqual(delivery.Skipped, []string{"2"}) || len(delivery.Outcomes) != 1 {
		t.Fatalf("on the committed tree: skipped %v, outcomes %+v", delivery.Skipped, delivery.Outcomes)
	}
	if outcome := delivery.Outcomes[0]; outcome.TaskID != "1" || outcome.State != evidence.StateDelivered || !outcome.Passed {
		t.Errorf("outcome %+v, want task 1 delivered", outcome)
	}
	if record := deliveryRecord(t, root, "1"); record.Attestation == nil || record.Attestation.Commit != head {
		t.Errorf("attestation %+v, want the commit %s", record.Attestation, head)
	}

	// From now on the task is kept.
	runner = testutil.NewFakeRunner()
	result, err = VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the run after the attestation: %v", err)
	}
	requireOutcomes(t, "after the attestation", result, deliveryFeature+"=nothing-to-verify", "zeta=nothing-to-verify")
	kept := featureOf(t, result, deliveryFeature).Result.Kept
	if len(runner.Calls()) != 0 || len(kept) != 1 || kept[0].TaskID != "1" || kept[0].Commit != head {
		t.Errorf("after the attestation: %d proofs ran, kept %+v, want task 1 kept at %s", len(runner.Calls()), kept, head)
	}
}

func TestPortfolioCheckWritesNothing(t *testing.T) {
	// alpha holds two stale tasks. beta is completed on the tree the run
	// finds, so only --all selects its tasks.
	fixture := func(t *testing.T) string {
		t.Helper()
		root := stalePortfolio(t, "alpha")
		completeFeature(t, root, "beta", 2)
		return root
	}
	// The first proof of alpha fails in the failing runs.
	proofs := func(failing bool) shell.Runner {
		return runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
			if failing && args[len(args)-1] == "./alpha/pkg1" {
				return shell.Response{ExitCode: 1, Stderr: "boom"}, nil
			}
			return shell.Response{Stdout: "ok"}, nil
		})
	}
	cases := []struct {
		name     string
		all      bool
		failing  bool
		outcomes []string
		saved    []string
	}{
		{"passing", false, false, []string{"alpha=proven", "beta=nothing-to-verify"}, []string{ledgerFile("alpha")}},
		{"passing with --all", true, false, []string{"alpha=proven", "beta=proven"}, []string{ledgerFile("alpha"), ledgerFile("beta")}},
		{"failing", false, true, []string{"alpha=failed", "beta=nothing-to-verify"}, []string{ledgerFile("alpha")}},
		{"failing with --all", true, true, []string{"alpha=failed", "beta=proven"}, []string{ledgerFile("alpha"), ledgerFile("beta")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t)
			before := waldenBytes(t, root)
			checked, err := VerifyPortfolio(context.Background(), root, tc.all, true, proofs(tc.failing), PortfolioOptions{})
			if err != nil {
				t.Fatalf("the run with --check: %v", err)
			}
			requireOutcomes(t, "with --check", checked, tc.outcomes...)
			if changed := changedFiles(t, root, before); len(changed) != 0 {
				t.Fatalf("the run with --check changed %v under .walden", changed)
			}
			if !checked.Checked {
				t.Error("the result of a run with --check does not say so")
			}

			// The same run without the flag has the same outcomes, and it
			// is the one that writes.
			result, err := VerifyPortfolio(context.Background(), root, tc.all, false, proofs(tc.failing), PortfolioOptions{})
			if err != nil {
				t.Fatalf("the run without --check: %v", err)
			}
			requireOutcomes(t, "without --check", result, tc.outcomes...)
			if changed := changedFiles(t, root, before); !reflect.DeepEqual(changed, tc.saved) {
				t.Errorf("the run without --check changed %v under .walden, want %v", changed, tc.saved)
			}
		})
	}
}

// committedPortfolio is a real repository whose features hold two tasks each,
// completed on its first commit. A second commit of code makes every record
// stale-code. .walden is committed with the code, and the identity runner is
// the real one.
func committedPortfolio(t *testing.T, names ...string) string {
	t.Helper()
	root := factsRepo(t)
	factsFile(t, root, "main.go", "package main\n")
	factsGit(t, root, "add", ".")
	factsGit(t, root, "commit", "-qm", "base")
	for _, name := range names {
		completeFeature(t, root, name, 2)
	}
	factsFile(t, root, "main.go", "package main\n\n// changed\n")
	factsGit(t, root, "add", "-A")
	factsGit(t, root, "commit", "-qm", "a change of the code")
	return root
}

func TestPortfolioSavesEachFeatureBeforeTheNext(t *testing.T) {
	root := committedPortfolio(t, "alpha", "beta")
	stale := loadLedger(t, root, "alpha").Tasks["1"].CodeIdentity
	source := filepath.Join(root, "main.go")
	var seen []string
	runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
		switch args[len(args)-1] {
		case "./beta/pkg1":
			// A proof of the second feature reads the ledger of the first.
			ledger, err := evidence.Load(root, "alpha")
			if err != nil {
				t.Errorf("a proof of beta reads the ledger of alpha: %v", err)
			}
			seen = append(seen, ledger.Tasks["1"].CodeIdentity, ledger.Tasks["2"].CodeIdentity)
		case "./beta/pkg2":
			// A change made and undone inside a proof is between two
			// captures: the manifests around the proof are equal.
			content, err := os.ReadFile(source)
			if err != nil {
				t.Errorf("read the source: %v", err)
			}
			for _, bytes := range [][]byte{[]byte("package main\n\n// scratch\n"), content} {
				if err := os.WriteFile(source, bytes, 0o644); err != nil {
					t.Errorf("write the source: %v", err)
				}
			}
		}
		return shell.Response{Stdout: "ok"}, nil
	})
	result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	requireOutcomes(t, "the run", result, "alpha=proven", "beta=proven")
	fresh := loadLedger(t, root, "alpha").Tasks["1"].CodeIdentity
	if fresh == "" || fresh == stale {
		t.Fatalf("the run left the identity %q in the ledger of alpha, recorded before as %q", fresh, stale)
	}
	if !reflect.DeepEqual(seen, []string{fresh, fresh}) {
		t.Fatalf("the first proof of beta read %v in the ledger of alpha, want the records the run had just written, on %s", seen, fresh)
	}
	// The ledger of alpha was saved between two proofs, under .walden, and
	// that is outside the manifest: every proof of beta is accepted as pure.
	for _, name := range []string{"alpha", "beta"} {
		for id, record := range loadLedger(t, root, name).Tasks {
			if record.Result != evidence.ResultPassed || record.Execution == nil || record.Execution.Integrity != "pure" || record.CodeIdentity != fresh {
				t.Errorf("%s task %s: recorded %s on %s with execution %+v, want an accepted pure pass on %s", name, id, record.Result, record.CodeIdentity, record.Execution, fresh)
			}
		}
	}
}

func TestPortfolioRemovesOrphans(t *testing.T) {
	// alpha holds two stale tasks. beta is completed on the tree the run
	// finds: it has nothing to prove. Each ledger holds an entry of a task
	// id that is not in its plan.
	root := stalePortfolio(t, "alpha")
	completeFeature(t, root, "beta", 2)
	names := []string{"alpha", "beta"}
	for _, name := range names {
		addOrphan(t, root, name)
	}

	// With --check both entries stay.
	before := waldenBytes(t, root)
	checked, err := VerifyPortfolio(context.Background(), root, false, true, passingRunner(2), PortfolioOptions{})
	if err != nil {
		t.Fatalf("the run with --check: %v", err)
	}
	requireOutcomes(t, "with --check", checked, "alpha=proven", "beta=nothing-to-verify")
	if changed := changedFiles(t, root, before); len(changed) != 0 {
		t.Fatalf("the run with --check changed %v under .walden", changed)
	}

	result, err := VerifyPortfolio(context.Background(), root, false, false, passingRunner(2), PortfolioOptions{})
	if err != nil {
		t.Fatalf("the portfolio run: %v", err)
	}
	requireOutcomes(t, "the run", result, "alpha=proven", "beta=nothing-to-verify")
	for _, name := range names {
		// The result names the removal under its feature, also where no
		// proof ran.
		if removed := featureOf(t, result, name).Result.Pruned; !reflect.DeepEqual(removed, []string{"9"}) {
			t.Errorf("%s: the result names the removal of %v, want [9]", name, removed)
		}
		ledger := loadLedger(t, root, name)
		if _, kept := ledger.Tasks["9"]; kept || len(ledger.Tasks) != 2 {
			t.Errorf("the ledger of %s holds %d entries, the orphaned one kept = %v, want the two tasks of the plan", name, len(ledger.Tasks), kept)
		}
	}
}

func TestPortfolioStopKeepsFinishedFeatures(t *testing.T) {
	root := stalePortfolio(t, "alpha", "beta", "gamma")
	before := waldenBytes(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The stop arrives in the first proof of the second feature.
	runner, steps := cutShort(cancel, 3, shell.Response{ExitCode: -1})
	_, err := VerifyPortfolio(ctx, root, false, false, runner, PortfolioOptions{})
	requireStopped(t, err)
	if *steps != 3 {
		t.Fatalf("%d steps ran, want 3: the two of alpha and the one the stop arrived in", *steps)
	}
	// The ledger of the feature the run had finished is the one written.
	if changed := changedFiles(t, root, before); !reflect.DeepEqual(changed, []string{ledgerFile("alpha")}) {
		t.Fatalf("the stopped run changed %v under .walden, want the ledger of alpha alone", changed)
	}

	// The next run skips the tasks of the first feature and proves the rest.
	again := passingRunner(4)
	result, err := VerifyPortfolio(context.Background(), root, false, false, again, PortfolioOptions{})
	if err != nil {
		t.Fatalf("the next run: %v", err)
	}
	if got, want := proofTargets(again), []string{"./beta/pkg1", "./beta/pkg2", "./gamma/pkg1", "./gamma/pkg2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the next run proved %v, want %v", got, want)
	}
	requireOutcomes(t, "the next run", result, "alpha=nothing-to-verify", "beta=proven", "gamma=proven")
	if skipped := featureOf(t, result, "alpha").Result.Skipped; !reflect.DeepEqual(skipped, []string{"1", "2"}) {
		t.Errorf("the next run skipped %v in alpha, want both tasks", skipped)
	}
}

func TestPortfolioMalformedProbeDeclaration(t *testing.T) {
	root := stalePortfolio(t, "alpha", "beta")
	writeProbes(t, root, "- malformed\n")
	before := waldenBytes(t, root)
	// The completions of the fixture captured the profile of this root:
	// without the reset the process answers from its cache and never reads
	// the declaration.
	t.Cleanup(resetProfileCaptureForTests)
	resetProfileCaptureForTests()
	_, named := Verify(context.Background(), root, "alpha", false, false, passingRunner(0))
	if named == nil {
		t.Fatal("the named run accepted the declaration: the fixture is not malformed")
	}
	resetProfileCaptureForTests()
	runner := passingRunner(0)
	_, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
	if err == nil || err.Error() != named.Error() {
		t.Fatalf("portfolio: %v\nnamed: %v", err, named)
	}
	if errors.Is(err, ErrNoFeatures) {
		t.Fatalf("the error is the one of a root without features: %v", err)
	}
	if len(runner.Calls()) != 0 {
		t.Errorf("%d proofs ran, want none", len(runner.Calls()))
	}
	if changed := changedFiles(t, root, before); len(changed) != 0 {
		t.Errorf("the run changed %v under .walden", changed)
	}
}
