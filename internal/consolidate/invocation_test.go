package consolidate_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/adopt"
	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/release"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
	"github.com/andrearaponi/walden/internal/workflow"
)

func invocationGit(t *testing.T, root string, args ...string) {
	t.Helper()
	argv := append([]string{"-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + filepath.Join(root, "no-hooks"), "-c", "user.name=Synthetic Test", "-c", "user.email=test@example.invalid"}, args...)
	c := exec.Command("git", argv...)
	c.Dir = root
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// Each odd feature owns its even predecessor's first criterion and retains
// its own second criterion. Completed leaves are synthetic test inputs.
func invocationFixture(t *testing.T, count int, links, completed bool) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("feature-%04d", i)
		impact := ""
		if links && i%2 == 1 {
			impact = fmt.Sprintf("\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Supersede | `feature-%04d#R1.AC1` | Owner retains an obligation. |\n", i-1)
		}
		req := "# Requirements Document\n\n## Introduction\n\nSynthetic portfolio.\n" + impact + "\n## Requirements\n\n### R1 Markers\n\n**User Story:** As a tester, I want markers, so that execution is visible.\n\n#### Acceptance Criteria\n\n1. `R1.AC1` WHEN the first proof runs, the system SHALL print its marker.\n2. `R1.AC2` WHEN the second proof runs, the system SHALL print its marker.\n"
		des := "# Feature Design\n\n## Architecture\n\nIndependent markers.\n\n## Options Considered\n\nLocal shell.\n\n## Simplicity And Elegance Review\n\nNo service.\n\n## Failure Modes And Tradeoffs\n\nObserve actual proof output.\n\n## Verification Plan\n\nAssert the marker.\n\n## Requirement Coverage\n\n| Requirement | Covered By |\n| --- | --- |\n| `R1` | markers |\n"
		box := " "
		if completed {
			box = "x"
		}
		tasks := "# Implementation Plan\n"
		for leaf := 1; leaf <= 2; leaf++ {
			tasks += fmt.Sprintf("\n- [%s] %d. Print marker\n  - Requirements: `R1.AC%d`\n  - Design: Architecture\n  - Verification:\n    - command: [\"sh\", \"-c\", \"printf MARKER-%d-%d\"]\n      expect_output: \"MARKER-%d-%d\"\n      covers: [\"R1.AC%d\"]\n", box, leaf, leaf, i, leaf, i, leaf, leaf)
		}
		dir := filepath.Join(root, ".walden", "specs", name)
		for file, body := range map[string]string{"requirements": req, "design": des, "tasks": tasks} {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, file+".md"), []byte("---\nstatus: draft\n---\n\n"+body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		for _, phase := range []workflow.Phase{workflow.PhaseRequirements, workflow.PhaseDesign, workflow.PhaseTasks} {
			if _, err := workflow.OpenReview(root, name, phase); err != nil {
				t.Fatal(err)
			}
			if _, err := workflow.ApproveReview(root, name, phase); err != nil {
				t.Fatal(err)
			}
		}
	}
	invocationGit(t, root, "init", "-q")
	// Product Git calls do not use invocationGit: persist isolation before
	// staging/committing so they cannot inherit host background facilities.
	for key, value := range map[string]string{
		"core.fsmonitor": "false", "core.untrackedCache": "false",
		"gc.auto": "0", "maintenance.auto": "false",
	} {
		invocationGit(t, root, "config", key, value)
	}
	invocationGit(t, root, "add", ".")
	invocationGit(t, root, "commit", "-qm", "Synthetic portfolio")
	return root
}

func TestInvocationFixtureGitIsolation(t *testing.T) {
	root := invocationFixture(t, 2, false, false)
	for key, want := range map[string]string{
		"core.fsmonitor": "false", "core.untrackedCache": "false",
		"gc.auto": "0", "maintenance.auto": "false",
	} {
		// --local reads the fixture configuration even when the test runner
		// supplies process-level overrides with the same values.
		output, err := exec.Command("git", "-C", root, "config", "--local", "--get", key).CombinedOutput()
		if err != nil || strings.TrimSpace(string(output)) != want {
			t.Errorf("fixture %s = %q (%v), want local %q", key, output, err, want)
		}
	}
}

func TestInvocationLinkWork(t *testing.T) {
	ctx := context.Background()
	for _, links := range []bool{false, true} {
		for _, count := range []int{2, 8} {
			for _, command := range []string{"release", "strict-release", "verify", "named-verify", "task-status", "adopt-plan", "adopt-apply"} {
				t.Run(fmt.Sprintf("%s/links=%v/N%d", command, links, count), func(t *testing.T) {
					root := invocationFixture(t, count, links, command == "adopt-apply")
					operations := map[string]int{}
					reads := map[string]int{}
					restore := consolidate.ObserveSnapshotWork(func(op, path string) {
						operations[op]++
						if op == "link-read" {
							reads[path]++
						}
					})
					defer restore()
					var err error
					switch command {
					case "release", "strict-release":
						var report release.ReleaseReport
						report, err = release.ReleaseCheck(ctx, root, "", release.Options{Strict: command == "strict-release"})
						if err == nil && (len(report.Features) != count || report.Releasable()) {
							t.Fatalf("unexpected release: %+v", report)
						}
					case "verify":
						var report workflow.PortfolioResult
						report, err = workflow.VerifyPortfolio(ctx, root, false, true, shell.NewExecRunner(), workflow.PortfolioOptions{})
						if err == nil && len(report.Features) != count {
							t.Fatalf("features=%d", len(report.Features))
						}
					case "named-verify":
						_, err = workflow.Verify(ctx, root, "feature-0000", false, true, shell.NewExecRunner())
					case "task-status":
						_, err = workflow.LoadExecutionReadiness(root, "feature-0000")
					case "adopt-plan":
						var report adopt.PlanReport
						report, err = adopt.Plan(ctx, root, "")
						if err == nil && len(report.Features) != count {
							t.Fatalf("features=%d", len(report.Features))
						}
					case "adopt-apply":
						var report adopt.ApplyReport
						report, err = adopt.Apply(ctx, root, "", shell.NewExecRunner(), nil)
						want := 2 * count
						if links {
							want -= count / 2
						}
						if err == nil && (report.Totals.Verified != want || report.Totals.Errors != 0 || report.Totals.Failed != 0) {
							t.Fatalf("apply=%+v want verified=%d", report.Totals, want)
						}
					}
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("actual link work: operations=%v reads=%v", operations, reads)
					if operations["scan"] != 1 || operations["link-read"] != count || operations["index-build"] != 1 {
						t.Errorf("want one acquisition/index and %d link reads; got %v", count, operations)
					}
					if len(reads) != count {
						t.Errorf("distinct requirements=%d want %d", len(reads), count)
					}
					for path, n := range reads {
						if n != 1 {
							t.Errorf("link read %s=%d want 1", path, n)
						}
					}
				})
			}
		}
	}
}

func TestInvocationAdoptionSeals(t *testing.T) {
	for _, ownerFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("owner-first=%v", ownerFirst), func(t *testing.T) {
			root := invocationFixture(t, 2, false, true)
			owner, target := "feature-0000", "feature-0001"
			if !ownerFirst {
				owner, target = target, owner
			}
			feature, err := spec.LoadFeature(root, owner)
			if err != nil {
				t.Fatal(err)
			}
			feature.Requirements.Body += fmt.Sprintf("\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Supersede | `%s#R1.AC1`, `%s#R1.AC2` | Owner retains live obligations. |\n", target, target)
			feature.Requirements.Fields["approved_fingerprint"] = ""
			feature.Design.Fields["source_requirements_fingerprint"] = spec.Fingerprint(feature.Requirements.Path, feature.Requirements.Body)
			feature.Tasks.Body = strings.ReplaceAll(feature.Tasks.Body, "- [x]", "- [ ]")
			for _, doc := range []spec.Document{feature.Requirements, feature.Design, feature.Tasks} {
				if err := spec.SaveDocument(doc); err != nil {
					t.Fatal(err)
				}
			}
			invocationGit(t, root, "add", ".")
			invocationGit(t, root, "commit", "-qm", "Synthetic legacy owner")
			operations := map[string]int{}
			restore := consolidate.ObserveSnapshotWork(func(op, _ string) { operations[op]++ })
			defer restore()
			report, err := adopt.Apply(context.Background(), root, "", shell.NewExecRunner(), nil)
			if err != nil {
				t.Fatal(err)
			}
			wantVerified := 0
			if !ownerFirst {
				wantVerified = 2
			}
			if report.Totals.Verified != wantVerified || report.Totals.SealedDocs != 1 || report.Totals.Errors != 0 || report.Totals.Failed != 0 || report.Totals.Skipped != 0 {
				t.Fatalf("apply=%+v", report)
			}
			if report.Workload == nil || report.Workload.AssessedTasks != 2 || report.Workload.AssessedSteps != 2 {
				t.Fatalf("initial workload changed: %+v", report.Workload)
			}
			_, ledgerErr := os.Stat(filepath.Join(root, ".walden", "evidence", target+".json"))
			if ownerFirst && !os.IsNotExist(ledgerErr) {
				t.Fatalf("obsolete target ledger exists: %v", ledgerErr)
			}
			if !ownerFirst && ledgerErr != nil {
				t.Fatalf("earlier target proof not recorded: %v", ledgerErr)
			}
			if operations["scan"] != 1 || operations["link-read"] != 2 || operations["index-build"] != 1 || operations["index-update"] != 1 {
				t.Fatalf("actual work=%v", operations)
			}
			t.Logf("actual link work with seal: %v; verified=%d", operations, report.Totals.Verified)
		})
	}
	t.Run("multiple seals", func(t *testing.T) {
		root := invocationFixture(t, 8, true, true)
		for i := 0; i < 8; i++ {
			feature, err := spec.LoadFeature(root, fmt.Sprintf("feature-%04d", i))
			if err != nil {
				t.Fatal(err)
			}
			feature.Requirements.Fields["approved_fingerprint"] = ""
			if err := spec.SaveDocument(feature.Requirements); err != nil {
				t.Fatal(err)
			}
		}
		invocationGit(t, root, "add", ".")
		invocationGit(t, root, "commit", "-qm", "Synthetic multiple legacy approvals")
		operations := map[string]int{}
		restore := consolidate.ObserveSnapshotWork(func(op, _ string) { operations[op]++ })
		defer restore()
		report, err := adopt.Apply(context.Background(), root, "", shell.NewExecRunner(), nil)
		if err != nil {
			t.Fatal(err)
		}
		// Every older target is processed before its owner: no retroactive skip.
		if report.Totals.Verified != 16 || report.Totals.SealedDocs != 8 || report.Totals.Errors != 0 || report.Totals.Failed != 0 {
			t.Fatalf("apply=%+v", report.Totals)
		}
		if operations["scan"] != 1 || operations["link-read"] != 8 || operations["index-build"] != 1 || operations["index-update"] != 8 {
			t.Fatalf("actual work=%v", operations)
		}
		t.Logf("actual link work with multiple seals: %v", operations)
	})
}

// An invocation must not borrow a previous command's link facts.
func TestInvocationLinkFactsRefresh(t *testing.T) {
	root := invocationFixture(t, 2, true, false)
	first, err := workflow.LoadExecutionReadiness(root, "feature-0000")
	if err != nil {
		t.Fatal(err)
	}
	if first.NextTask == nil || first.NextTask.ID != "2" {
		t.Fatalf("first=%+v", first)
	}
	feature, err := spec.LoadFeature(root, "feature-0001")
	if err != nil {
		t.Fatal(err)
	}
	doc := feature.Requirements
	doc.Fields["status"] = "draft"
	if err := spec.SaveDocument(doc); err != nil {
		t.Fatal(err)
	}
	second, err := workflow.LoadExecutionReadiness(root, "feature-0000")
	if err != nil {
		t.Fatal(err)
	}
	if second.NextTask == nil || second.NextTask.ID != "1" {
		t.Fatalf("second=%+v", second)
	}
}
