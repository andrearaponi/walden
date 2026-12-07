package workflow

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

const draftRequirements = "---\nstatus: draft\n---\n\n# Requirements Document\n"

// A plan with a checked box and a step that is no argument vector.
const unparsablePlanBody = "# Implementation Plan\n\n- [x] 1. Task\n  - Requirements: `R1`\n  - Design: Task Store\n  - Verification:\n    - command: go test ./...\n"

// editRequirements adds a line to the approved requirements of a feature: the
// document no longer matches the fingerprint of its approval.
func editRequirements(t *testing.T, root, name string) {
	t.Helper()
	path := filepath.Join(root, ".walden", "specs", name, "requirements.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the requirements of %s: %v", name, err)
	}
	if err := os.WriteFile(path, append(data, []byte("\nEdited after approval.\n")...), 0o644); err != nil {
		t.Fatalf("edit the requirements of %s: %v", name, err)
	}
}

func conflictLedger(t *testing.T, root, name string) {
	t.Helper()
	path := evidence.DocumentPath(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create the evidence directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(conflictedLedger), 0o644); err != nil {
		t.Fatalf("write the ledger of %s: %v", name, err)
	}
}

func TestPortfolioOutcomes(t *testing.T) {
	t.Run("a feature that cannot be verified gets its outcome and the run goes on", func(t *testing.T) {
		root := t.TempDir()
		overrideIdentityRunner(t, identityYielding(identityBefore))
		// After each feature that cannot be verified comes one stale task
		// to prove.
		for _, name := range []string{"a-then", "b-then", "c-then", "d-then", "e-then", "f-then", "g-then"} {
			completeFeature(t, root, name, 1)
		}
		// A directory whose name is no feature name, an empty one, and a
		// file, which is no feature.
		for _, dir := range []string{"Bad_Name", "emptydir"} {
			if err := os.MkdirAll(filepath.Join(root, ".walden", "specs", dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, ".walden", "specs", "a-file.md"), []byte("no feature\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// A draft, and approved requirements edited before any completion.
		// Neither ledger can be read, and neither is.
		writeFeatureDoc(t, root, "a-draft", "requirements.md", draftRequirements)
		conflictLedger(t, root, "a-draft")
		setupApprovedFeature(t, root, "b-edited-early", portfolioPlan("b-edited-early", 2, false))
		editRequirements(t, root, "b-edited-early")
		conflictLedger(t, root, "b-edited-early")
		// Approved requirements edited after the completions.
		completeFeature(t, root, "c-edited-late", 2)
		editRequirements(t, root, "c-edited-late")
		// A plan that cannot be parsed: a draft one, and one whose three
		// documents are approved and fresh.
		setupApprovedFeature(t, root, "d-badplan", portfolioPlan("d-badplan", 1, false))
		writeFeatureDoc(t, root, "d-badplan", "tasks.md", "---\nstatus: draft\n---\n\n"+unparsablePlanBody)
		setupApprovedFeature(t, root, "d-sealed", "---\nstatus: approved\napproved_at: 2026-03-23T10:00:00Z\nlast_modified: 2026-03-23T10:00:00Z\nsource_design_approved_at: 2026-03-23T09:30:00Z\n---\n\n"+unparsablePlanBody)
		// A ledger that cannot be read.
		completeFeature(t, root, "e-conflict", 2)
		conflictLedger(t, root, "e-conflict")
		// A failing proof, and a ledger that cannot be saved: the leaves of
		// g-nosave are written as done, so it has no ledger yet.
		completeFeature(t, root, "f-fails", 2)
		setupApprovedFeature(t, root, "g-nosave", portfolioPlan("g-nosave", 2, true))
		overrideIdentityRunner(t, identityYielding(identityAfter))

		// The error a named run gives for each feature it cannot verify.
		named := map[string]string{}
		for _, name := range []string{"Bad_Name", "a-draft", "c-edited-late", "d-sealed", "e-conflict"} {
			_, err := Verify(context.Background(), root, name, false, false, passingRunner(0))
			if err == nil {
				t.Fatalf("the named run of %s was not refused", name)
			}
			named[name] = err.Error()
		}
		if named["a-draft"] != "requirements.md must be approved and fresh before execution" {
			t.Fatalf("the named run of the draft is refused with %q", named["a-draft"])
		}
		draftPlan, err := spec.LoadFeature(root, "d-badplan")
		if err != nil {
			t.Fatal(err)
		}
		_, parseErr := spec.ParseTaskTree(draftPlan.Tasks)
		if parseErr == nil {
			t.Fatal("the plan of d-badplan can be parsed: the fixture is wrong")
		}

		before := waldenBytes(t, root)
		ran := []string{}
		runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
			target := args[len(args)-1]
			ran = append(ran, target)
			switch target {
			case "./f-fails/pkg1":
				return shell.Response{ExitCode: 1, Stderr: "boom"}, nil
			case "./g-nosave/pkg1":
				// A directory at the path of the ledger: it cannot be saved.
				if err := os.MkdirAll(evidence.DocumentPath(root, "g-nosave"), 0o755); err != nil {
					t.Errorf("make the ledger of g-nosave impossible to write: %v", err)
				}
			}
			return shell.Response{Stdout: "ok"}, nil
		})
		result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})

		// No proof of a blocked feature runs, and the features after each
		// of them are proven. A proof that fails without contaminating lets
		// the other proofs of the run execute.
		wantRan := []string{
			"./a-then/pkg1", "./b-then/pkg1", "./c-then/pkg1", "./d-then/pkg1", "./e-then/pkg1",
			"./f-fails/pkg1", "./f-fails/pkg2", "./f-then/pkg1", "./g-nosave/pkg1", "./g-nosave/pkg2", "./g-then/pkg1",
		}
		if !reflect.DeepEqual(ran, wantRan) {
			t.Errorf("proofs ran as %v, want %v", ran, wantRan)
		}
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		requireOutcomes(t, "the run", result,
			"Bad_Name=blocked",
			"a-draft=nothing-to-verify", "a-then=proven",
			"b-edited-early=nothing-to-verify", "b-then=proven",
			"c-edited-late=blocked", "c-then=proven",
			"d-badplan=blocked", "d-sealed=blocked", "d-then=proven",
			"e-conflict=blocked", "e-then=proven",
			"emptydir=nothing-to-verify",
			"f-fails=failed", "f-then=proven",
			"g-nosave=blocked", "g-then=proven",
		)
		if result.Contamination != nil {
			t.Errorf("contamination = %+v, want none: no proof changed the tree", result.Contamination)
		}

		// A blocked feature is reported with the cause a named run gives.
		causes := map[string]string{}
		for _, feature := range result.Features {
			if feature.Cause != "" {
				causes[feature.Name] = feature.Cause
			}
		}
		saveFailure := causes["g-nosave"]
		delete(causes, "g-nosave")
		wantCauses := map[string]string{
			"Bad_Name":      named["Bad_Name"],
			"c-edited-late": "requirements.md is stale: content does not match approval fingerprint",
			"d-badplan":     "tasks.md: " + parseErr.Error(),
			"d-sealed":      "tasks.md: " + named["d-sealed"],
			"e-conflict":    named["e-conflict"],
		}
		if !reflect.DeepEqual(causes, wantCauses) {
			t.Errorf("causes = %v\n  want %v", causes, wantCauses)
		}
		if named["c-edited-late"] != wantCauses["c-edited-late"] || !strings.Contains(named["e-conflict"], evidence.DocumentPath(root, "e-conflict")) || !strings.HasPrefix(wantCauses["d-badplan"], "tasks.md: line ") {
			t.Errorf("the causes of the named runs: %v", named)
		}

		// A ledger that cannot be saved blocks its feature, and the outcome
		// of each of its proofs is reported, marked as not persisted.
		unsaved := featureOf(t, result, "g-nosave").Result
		if !strings.HasPrefix(saveFailure, "persist refreshed evidence: ") || !strings.Contains(saveFailure, evidence.DocumentPath(root, "g-nosave")) {
			t.Errorf("g-nosave: cause %q, want the error of the save, with the path of the ledger", saveFailure)
		}
		if len(unsaved.Outcomes) != 2 || !unsaved.Outcomes[0].Passed || !unsaved.Outcomes[1].Passed || unsaved.EvidencePersisted == nil || *unsaved.EvidencePersisted {
			t.Errorf("g-nosave: outcomes %+v, persisted %v, want its two passes and the mark that they were not saved", unsaved.Outcomes, unsaved.EvidencePersisted)
		}

		// Each failed task is listed under its feature, beside the pass of
		// the task after it.
		fails := featureOf(t, result, "f-fails").Result
		if !reflect.DeepEqual(fails.Failed, []string{"1"}) || len(fails.Outcomes) != 2 || fails.Outcomes[0].Passed || !fails.Outcomes[1].Passed {
			t.Errorf("f-fails: failed %v, outcomes %+v, want task 1 failed and task 2 proven", fails.Failed, fails.Outcomes)
		}

		// The documents and the ledgers of the features that were not
		// proven are byte for byte what they were: the ledgers the run
		// saved are the only files that changed.
		wantChanged := []string{}
		for _, name := range []string{"a-then", "b-then", "c-then", "d-then", "e-then", "f-fails", "f-then", "g-then"} {
			wantChanged = append(wantChanged, ledgerFile(name))
		}
		if changed := changedFiles(t, root, before); !reflect.DeepEqual(changed, wantChanged) {
			t.Errorf("the run changed %v under .walden\n  want %v", changed, wantChanged)
		}
		current := identityOf(t, identityAfter)
		for _, name := range []string{"a-then", "b-then", "c-then", "d-then", "e-then", "f-then", "g-then"} {
			if record := loadLedger(t, root, name).Tasks["1"]; record.Result != evidence.ResultPassed || record.CodeIdentity != current {
				t.Errorf("%s: recorded %s on %s, want a pass saved on %s", name, record.Result, record.CodeIdentity, current)
			}
		}
	})

	t.Run("a proof that fails in the first task of the first feature ends nothing", func(t *testing.T) {
		root := stalePortfolio(t, "alpha", "beta", "gamma")
		ran := []string{}
		runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
			target := args[len(args)-1]
			ran = append(ran, target)
			if target == "./alpha/pkg1" {
				return shell.Response{ExitCode: 7, Stderr: "boom"}, nil
			}
			return shell.Response{Stdout: "ok"}, nil
		})
		result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		if want := []string{"./alpha/pkg1", "./alpha/pkg2", "./beta/pkg1", "./beta/pkg2", "./gamma/pkg1", "./gamma/pkg2"}; !reflect.DeepEqual(ran, want) {
			t.Fatalf("proofs ran as %v, want %v", ran, want)
		}
		requireOutcomes(t, "the run", result, "alpha=failed", "beta=proven", "gamma=proven")
		if failed := featureOf(t, result, "alpha").Result.Failed; !reflect.DeepEqual(failed, []string{"1"}) || result.Contamination != nil {
			t.Errorf("alpha: failed tasks %v, contamination %+v, want task 1 and none", failed, result.Contamination)
		}
	})

	t.Run("one feature for each outcome, each listed once in name order", func(t *testing.T) {
		root := t.TempDir()
		overrideIdentityRunner(t, identityYielding(identityBefore))
		// Written out of name order.
		completeFeature(t, root, "e-not-run", 2)
		completeFeature(t, root, "c-proven", 2)
		writeFeatureDoc(t, root, "a-nothing", "requirements.md", draftRequirements)
		completeFeature(t, root, "d-failed", 2)
		completeFeature(t, root, "b-blocked", 2)
		conflictLedger(t, root, "b-blocked")
		captures := &captureListings{listings: []string{identityAfter}}
		overrideIdentityRunner(t, captures)
		runner := runnerFunc(func(_ context.Context, _ string, args ...string) (shell.Response, error) {
			// The first proof of d-failed changes the tree: the feature
			// after it is not run.
			if args[len(args)-1] == "./d-failed/pkg1" {
				captures.listings = []string{identityLater}
			}
			return shell.Response{Stdout: "ok"}, nil
		})
		result, err := VerifyPortfolio(context.Background(), root, false, false, runner, PortfolioOptions{})
		if err != nil {
			t.Fatalf("the portfolio run: %v", err)
		}
		requireOutcomes(t, "the run", result, "a-nothing=nothing-to-verify", "b-blocked=blocked", "c-proven=proven", "d-failed=failed", "e-not-run=not-run")
	})
}
