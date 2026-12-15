package benchmarks

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/andrearaponi/walden/internal/adopt"
	"github.com/andrearaponi/walden/internal/evidence"
)

var benchmarkFailed atomic.Bool

func TestMain(m *testing.M) {
	code := m.Run()
	if benchmarkFailed.Load() {
		fmt.Fprintln(os.Stderr, "FAIL: a benchmark repetition failed; this output is not a pass")
		code = 1
	}
	os.Exit(code)
}

// Probe the real cases wrapper in a subprocess: Go's benchmark repetitions
// after the first do not reliably propagate failure to M.Run's exit status.
func TestBenchmarkRepetitionFailureExit(t *testing.T) {
	for _, mode := range []string{"clean", "assertion", "cleanup"} {
		t.Run(mode, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(exe, "-test.run=^$", "-test.bench=^BenchmarkFailureGuardProbe/plain/N50$", "-test.benchtime=1x", "-test.count=3")
			cmd.Env = append(os.Environ(), "WALDEN_BENCHMARK_GUARD_TEST="+mode)
			output, err := cmd.CombinedOutput()
			out := string(output)
			if mode == "clean" {
				if err != nil || strings.Count(out, " ns/op") != 3 || strings.Contains(out, "FAIL") {
					t.Fatalf("clean repetitions: %v\n%s", err, out)
				}
			} else if err == nil || !strings.Contains(out, "benchmark repetition failed") || !strings.Contains(out, "injected "+mode) {
				t.Fatalf("failed repetitions must exit nonzero: %v\n%s", err, out)
			}
		})
	}
}

func BenchmarkFailureGuardProbe(b *testing.B) {
	mode := os.Getenv("WALDEN_BENCHMARK_GUARD_TEST")
	if mode == "" {
		b.Skip("subprocess-only failure guard probe")
	}
	calls := 0
	cases(b, func(b *testing.B, _ int, _ bool) {
		calls++
		if calls > 1 {
			switch mode {
			case "assertion":
				b.Fatal("injected assertion")
			case "cleanup":
				b.Cleanup(func() { b.Fatal("injected cleanup") })
			}
		}
		for i := 0; i < b.N; i++ {
		}
	})
}

func TestAdoptValidationNegativeControls(t *testing.T) {
	p := newPortfolio(t, 2, true, false)
	for _, mutation := range []struct {
		name  string
		apply func(*adopt.PlanReport)
	}{
		{"blocked-total", func(r *adopt.PlanReport) { r.Totals.Blocked = 1 }},
		{"feature-class", func(r *adopt.PlanReport) { r.Features[0].Class = adopt.ClassBlocked }},
		{"complete-total", func(r *adopt.PlanReport) { r.Totals.Complete-- }},
		{"wrong-state", func(r *adopt.PlanReport) { r.Features[0].Evidence[0].State = evidence.StateVerified }},
		{"missing-evidence", func(r *adopt.PlanReport) { r.Features[0].Evidence = nil }},
		{"wrong-superseded-total", func(r *adopt.PlanReport) {
			for i := range r.Features {
				for j := range r.Features[i].Evidence {
					if r.Features[i].Evidence[j].State == evidence.StateSuperseded {
						r.Features[i].Evidence[j].State = evidence.StatePending
					}
				}
			}
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			report, err := adopt.Plan(context.Background(), p.root, "")
			if err != nil {
				t.Fatal(err)
			}
			mutation.apply(&report)
			if err := checkAdopt(p, report); err == nil {
				t.Fatal("accepted incorrect adoption output")
			}
		})
	}
}

func TestAdoptValidationPlainNegativeControls(t *testing.T) {
	p := newPortfolio(t, 2, false, false)
	for _, mutation := range []struct {
		name  string
		apply func(*adopt.PlanReport)
	}{
		{"duplicate-feature", func(r *adopt.PlanReport) { r.Features[1] = r.Features[0] }},
		{"missing-feature", func(r *adopt.PlanReport) { r.Features = r.Features[:1] }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			report, err := adopt.Plan(context.Background(), p.root, "")
			if err != nil {
				t.Fatal(err)
			}
			mutation.apply(&report)
			if err := checkAdopt(p, report); err == nil {
				t.Fatal("accepted incorrect plain adoption output")
			}
		})
	}
}

func TestGitPreservesCallerConfig(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "benchmark.caller")
	t.Setenv("GIT_CONFIG_VALUE_0", "preserved")
	if got := strings.TrimSpace(git(t, t.TempDir(), "config", "--get", "benchmark.caller")); got != "preserved" {
		t.Fatalf("caller config=%q", got)
	}
}
