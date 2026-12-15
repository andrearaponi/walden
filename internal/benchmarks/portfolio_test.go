// Package benchmarks measures portfolio work on disposable, committed inputs.
// These benchmarks intentionally have no absolute wall-clock pass threshold.
package benchmarks

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden/internal/adopt"
	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/release"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/workflow"
)

var portfolioSizes = []int{50, 100, 250, 400, 500}

type portfolio struct {
	root                         string
	features, leaves, superseded int
}

func git(tb testing.TB, root string, args ...string) string {
	tb.Helper()
	// Command-line config preserves caller GIT_CONFIG_* overrides.
	argv := append([]string{"-c", "core.hooksPath=" + filepath.Join(root, "no-hooks"), "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", argv...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		tb.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// newPortfolio creates independent pairs: each odd feature supersedes only
// R1.AC1 of its even predecessor. Every pair retains three live obligations.
// Completed is a synthetic input state for verify, not historical evidence.
func newPortfolio(tb testing.TB, count int, links, completed bool) portfolio {
	tb.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		tb.Fatal("benchmarks require Git:", err)
	}
	p := portfolio{root: tb.TempDir(), features: count, leaves: 2 * count}
	if links {
		p.superseded = count / 2
	}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("feature-%04d", i)
		impact := ""
		if links && i%2 == 1 {
			impact = fmt.Sprintf("\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Supersede | `feature-%04d#R1.AC1` | Successor owns the first marker. |\n", i-1)
		}
		req := "# Requirements Document\n\n## Introduction\n\nSynthetic portfolio markers.\n" + impact + "\n## Requirements\n\n### R1 Markers\n\n**User Story:** As a tester, I want markers, so that portfolio work is observable.\n\n#### Acceptance Criteria\n\n1. `R1.AC1` WHEN the first proof runs, the system SHALL print its marker.\n2. `R1.AC2` WHEN the second proof runs, the system SHALL print its marker.\n"
		design := "# Feature Design\n\n## Architecture\n\nOne independent marker command per leaf.\n\n## Options Considered\n\nReal marker commands rather than simulated proof durations.\n\n## Simplicity And Elegance Review\n\nNo service or dependency.\n\n## Failure Modes And Tradeoffs\n\nProcess startup is part of proof cost.\n\n## Verification Plan\n\nAssert each marker.\n\n## Requirement Coverage\n\n| Requirement | Covered By |\n| --- | --- |\n| `R1` | marker proofs |\n"
		tasks := "# Implementation Plan\n"
		box := " "
		if completed {
			box = "x"
		}
		for leaf := 1; leaf <= 2; leaf++ {
			marker := fmt.Sprintf("MARKER-%04d-%d", i, leaf)
			tasks += fmt.Sprintf("\n- [%s] %d. Print marker\n  - Requirements: `R1.AC%d`\n  - Design: Architecture\n  - Verification:\n    - command: [\"sh\", \"-c\", \"printf %s\"]\n      expect_output: \"%s\"\n      covers: [\"R1.AC%d\"]\n", box, leaf, leaf, marker, marker, leaf)
		}
		dir := filepath.Join(p.root, ".walden", "specs", name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			tb.Fatal(err)
		}
		for file, body := range map[string]string{"requirements": req, "design": design, "tasks": tasks} {
			if err := os.WriteFile(filepath.Join(dir, file+".md"), []byte("---\nstatus: draft\n---\n\n"+body), 0644); err != nil {
				tb.Fatal(err)
			}
		}
		for _, phase := range []workflow.Phase{workflow.PhaseRequirements, workflow.PhaseDesign, workflow.PhaseTasks} {
			if _, err := workflow.OpenReview(p.root, name, phase); err != nil {
				tb.Fatal(err)
			}
			if _, err := workflow.ApproveReview(p.root, name, phase); err != nil {
				tb.Fatal(err)
			}
		}
	}
	git(tb, p.root, "init", "-q")
	// Keep Git from launching background maintenance or filesystem monitors
	// inherited from the host during timing as well as temporary-repo removal.
	for key, value := range map[string]string{
		"gc.auto": "0", "maintenance.auto": "false",
		"core.fsmonitor": "false", "core.untrackedCache": "false",
	} {
		git(tb, p.root, "config", key, value)
	}
	git(tb, p.root, "add", ".")
	git(tb, p.root, "-c", "user.name=Benchmark", "-c", "user.email=benchmark@example.invalid", "commit", "-qm", "Synthetic portfolio")
	return p
}

func assertRelease(tb testing.TB, p portfolio, report release.ReleaseReport, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatal(err)
	}
	if err := checkRelease(p, report); err != nil {
		tb.Fatal(err)
	}
}

func checkRelease(p portfolio, report release.ReleaseReport) error {
	if len(report.Features) != p.features || report.Releasable() || len(report.WorktreeBlockers) != 0 || report.GitSkipped {
		return fmt.Errorf("unexpected release verdict: %+v", report)
	}
	pending, superseded := 0, 0
	for index, feature := range report.Features {
		if feature.Feature != fmt.Sprintf("feature-%04d", index) || len(feature.Criteria) != 4 {
			return fmt.Errorf("missing or duplicate feature/criteria: %+v", feature)
		}
		pending += len(feature.Pending)
		seen := map[string]bool{}
		for _, criterion := range feature.Criteria {
			if seen[criterion.Name] || (criterion.Name != "chain" && criterion.Name != "validation" && criterion.Name != "decisions" && criterion.Name != "evidence") {
				return fmt.Errorf("duplicate or unknown criterion: %+v", criterion)
			}
			seen[criterion.Name] = true
			if criterion.Passed != (criterion.Name != "evidence") {
				return fmt.Errorf("unexpected criterion: %+v", criterion)
			}
		}
		if len(feature.Evidence) != 2 {
			return fmt.Errorf("missing evidence entries: %+v", feature)
		}
		for _, entry := range feature.Evidence {
			switch entry.State {
			case evidence.StateSuperseded:
				superseded++
			case evidence.StatePending:
			default:
				return fmt.Errorf("unexpected evidence state: %+v", entry)
			}
		}
	}
	if pending != p.leaves-p.superseded || superseded != p.superseded || report.BlockerCount() != pending {
		return fmt.Errorf("pending=%d superseded=%d blockers=%d", pending, superseded, report.BlockerCount())
	}
	return nil
}

func cases(b *testing.B, run func(*testing.B, int, bool)) {
	for _, links := range []bool{false, true} {
		kind := "plain"
		if links {
			kind = "links"
		}
		for _, size := range portfolioSizes {
			b.Run(fmt.Sprintf("%s/N%d", kind, size), func(b *testing.B) {
				// Register first, run last: observe failures in fixture cleanup too.
				// Repeated B values can lack a parent in supported Go toolchains.
				b.Cleanup(func() {
					if b.Failed() {
						benchmarkFailed.Store(true)
					}
				})
				run(b, size, links)
			})
		}
	}
}

func BenchmarkPortfolioRelease(b *testing.B) {
	cases(b, func(b *testing.B, size int, links bool) {
		p := newPortfolio(b, size, links, false)
		var observed release.ReleaseReport
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			report, err := release.ReleaseCheck(context.Background(), p.root, "", release.Options{})
			assertRelease(b, p, report, err)
			observed = report
		}
		b.StopTimer()
		pending, superseded := 0, 0
		for _, feature := range observed.Features {
			pending += len(feature.Pending)
			for _, entry := range feature.Evidence {
				if entry.State == evidence.StateSuperseded {
					superseded++
				}
			}
		}
		b.ReportMetric(float64(len(observed.Features)), "features/op")
		b.ReportMetric(float64(pending), "pending/op")
		b.ReportMetric(float64(superseded), "superseded/op")
		if status := git(b, p.root, "status", "--porcelain"); status != "" {
			b.Fatal(status)
		}
	})
}

func BenchmarkPortfolioAdoptPlan(b *testing.B) {
	cases(b, func(b *testing.B, size int, links bool) {
		p := newPortfolio(b, size, links, false)
		var observed adopt.PlanReport
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			report, err := adopt.Plan(context.Background(), p.root, "")
			if err != nil {
				b.Fatal(err)
			}
			if err := checkAdopt(p, report); err != nil {
				b.Fatal(err)
			}
			observed = report
		}
		b.StopTimer()
		superseded := 0
		for _, feature := range observed.Features {
			for _, entry := range feature.Evidence {
				if entry.State == evidence.StateSuperseded {
					superseded++
				}
			}
		}
		b.ReportMetric(float64(len(observed.Features)), "features/op")
		b.ReportMetric(float64(superseded), "superseded/op")
		if status := git(b, p.root, "status", "--porcelain"); status != "" {
			b.Fatal(status)
		}
	})
}

func checkAdopt(p portfolio, report adopt.PlanReport) error {
	if len(report.Features) != p.features || report.Totals.Complete != p.features || report.Totals.Blocked != 0 {
		return fmt.Errorf("unexpected adoption verdict: %+v", report.Totals)
	}
	pending, superseded := 0, 0
	for index, feature := range report.Features {
		if feature.Name != fmt.Sprintf("feature-%04d", index) || feature.Class != adopt.ClassComplete || len(feature.Evidence) != 2 {
			return fmt.Errorf("unexpected adoption feature: %+v", feature)
		}
		for _, entry := range feature.Evidence {
			switch entry.State {
			case evidence.StatePending:
				pending++
			case evidence.StateSuperseded:
				superseded++
			default:
				return fmt.Errorf("unexpected adoption evidence: %+v", entry)
			}
		}
	}
	if superseded != p.superseded || pending != p.leaves-p.superseded {
		return fmt.Errorf("adoption pending=%d superseded=%d", pending, superseded)
	}
	return nil
}

// proofRunner observes only actual proof commands, not Git or judgment time.
// Markers are unique per leaf, so portfolio step reuse cannot make this a no-op.
type proofRunner struct {
	runner  shell.Runner
	calls   int
	elapsed time.Duration
}

func (r *proofRunner) Run(ctx context.Context, name string, args ...string) (shell.Response, error) {
	start := time.Now()
	response, err := r.runner.Run(ctx, name, args...)
	r.elapsed += time.Since(start)
	r.calls++
	return response, err
}

func verify(tb testing.TB, p portfolio) (time.Duration, int) {
	tb.Helper()
	runner := &proofRunner{runner: shell.NewExecRunner()}
	result, err := workflow.VerifyPortfolio(context.Background(), p.root, true, true, runner, workflow.PortfolioOptions{})
	if err != nil {
		tb.Fatal(err)
	}
	if len(result.Features) != p.features || result.Contamination != nil || result.Reused != 0 {
		tb.Fatalf("unexpected verification: %+v", result)
	}
	proved, superseded := 0, 0
	for _, feature := range result.Features {
		if feature.Outcome != workflow.OutcomeProven {
			tb.Fatalf("feature not proven: %+v", feature)
		}
		for _, task := range feature.Result.Outcomes {
			if !task.Passed {
				tb.Fatalf("proof failed: %+v", task)
			}
			proved++
		}
		superseded += len(feature.Result.Superseded)
	}
	if proved != p.leaves-p.superseded || superseded != p.superseded || runner.calls != proved {
		tb.Fatalf("proved=%d superseded=%d actual calls=%d", proved, superseded, runner.calls)
	}
	return runner.elapsed, runner.calls
}

func BenchmarkPortfolioVerifyProofs(b *testing.B) {
	cases(b, func(b *testing.B, size int, links bool) {
		p := newPortfolio(b, size, links, true)
		var proofTime time.Duration
		calls := 0
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			elapsed, n := verify(b, p)
			proofTime += elapsed
			calls += n
		}
		b.StopTimer()
		b.ReportMetric(float64(proofTime.Nanoseconds())/float64(b.N), "proof-ns/op")
		b.ReportMetric(float64(calls)/float64(b.N), "proof-calls/op")
		b.ReportMetric(float64(p.features), "features/op")
		if status := git(b, p.root, "status", "--porcelain"); status != "" {
			b.Fatal(status)
		}
		if _, err := os.Stat(filepath.Join(p.root, ".walden", "evidence")); !os.IsNotExist(err) {
			b.Fatalf("check mode persisted evidence: %v", err)
		}
	})
}

func TestPortfolioFixtures(t *testing.T) {
	for _, links := range []bool{false, true} {
		t.Run(fmt.Sprintf("links=%t", links), func(t *testing.T) {
			p := newPortfolio(t, 4, links, false)
			for key, want := range map[string]string{
				"gc.auto": "0", "maintenance.auto": "false",
				"core.fsmonitor": "false", "core.untrackedCache": "false",
			} {
				if got := strings.TrimSpace(git(t, p.root, "config", "--local", "--get", key)); got != want {
					t.Fatalf("fixture Git config %s=%q, want %q", key, got, want)
				}
			}
			snapshot, err := consolidate.LoadSnapshot(p.root)
			if err != nil {
				t.Fatal(err)
			}
			effective, findings := consolidate.EffectiveStatementLinks(snapshot)
			if len(effective) != p.superseded || len(findings) != 0 {
				t.Fatalf("links=%+v findings=%+v", effective, findings)
			}
			report, err := release.ReleaseCheck(context.Background(), p.root, "", release.Options{})
			assertRelease(t, p, report, err)
			plan, err := adopt.Plan(context.Background(), p.root, "")
			if err != nil {
				t.Fatal(err)
			}
			if err := checkAdopt(p, plan); err != nil {
				t.Fatal(err)
			}
			if status := git(t, p.root, "status", "--porcelain"); strings.TrimSpace(status) != "" {
				t.Fatal(status)
			}
		})
	}
}

// Reject incomplete or duplicate outputs instead of timing a fast partial result.
func TestReleaseValidationNegativeControls(t *testing.T) {
	p := newPortfolio(t, 2, false, false)
	for _, mutation := range []struct {
		name  string
		apply func(*release.ReleaseReport)
	}{
		{"missing-feature", func(r *release.ReleaseReport) { r.Features = r.Features[:1] }},
		{"duplicate-feature", func(r *release.ReleaseReport) { r.Features[1] = r.Features[0] }},
		{"missing-criteria", func(r *release.ReleaseReport) { r.Features[0].Criteria = r.Features[0].Criteria[3:] }},
		{"missing-evidence", func(r *release.ReleaseReport) { r.Features[0].Evidence = nil }},
		{"wrong-state", func(r *release.ReleaseReport) { r.Features[0].Evidence[0].State = evidence.StateVerified }},
		{"git-skipped", func(r *release.ReleaseReport) { r.GitSkipped = true }},
		{"criterion-verdict", func(r *release.ReleaseReport) { r.Features[0].Criteria[0].Passed = false }},
		{"superseded-total", func(r *release.ReleaseReport) { r.Features[0].Evidence[0].State = evidence.StateSuperseded }},
		{"pending-total", func(r *release.ReleaseReport) { r.Features[0].Pending = nil }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			r, err := release.ReleaseCheck(context.Background(), p.root, "", release.Options{})
			if err != nil {
				t.Fatal(err)
			}
			mutation.apply(&r)
			if err := checkRelease(p, r); err == nil {
				t.Fatal("accepted incomplete or incorrect output")
			}
		})
	}
}

func TestPortfolioVerifyExecutesProofs(t *testing.T) {
	for _, links := range []bool{false, true} {
		t.Run(fmt.Sprintf("links=%t", links), func(t *testing.T) {
			p := newPortfolio(t, 2, links, true)
			elapsed, calls := verify(t, p)
			if elapsed <= 0 || calls != p.leaves-p.superseded {
				t.Fatalf("elapsed=%v calls=%d", elapsed, calls)
			}
			if _, err := os.Stat(filepath.Join(p.root, ".walden", "evidence")); !os.IsNotExist(err) {
				t.Fatalf("check mode persisted evidence: %v", err)
			}
			if status := git(t, p.root, "status", "--porcelain"); status != "" {
				t.Fatal(status)
			}
		})
	}
}
