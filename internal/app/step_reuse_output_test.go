package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
)

// sharedPortfolioRepo is stalePortfolioRepo with the plan that
// addReleasableFeature writes: the two leaves of every feature run one
// command, ["sh", "-c", "true"].
func sharedPortfolioRepo(t *testing.T, names ...string) string {
	t.Helper()
	return stalePortfolioOf(t, func(string) string { return releasableTasks }, names...)
}

// reusedOf reads the reused entry of a task of a portfolio result, and
// whether the task entry holds one.
func reusedOf(t *testing.T, result map[string]any, feature, task string) (any, bool) {
	t.Helper()
	entries, _ := verifiedFeature(t, result, feature)["evidence"].([]any)
	for _, value := range entries {
		entry, _ := value.(map[string]any)
		if entry["task_id"] == task {
			reused, present := entry["reused"]
			return reused, present
		}
	}
	t.Fatalf("%s has no entry for task %s", feature, task)
	return nil, false
}

// reusedSteps reads verification.reused_steps of a portfolio result, and
// whether the result holds it.
func reusedSteps(result map[string]any) (any, bool) {
	verification, _ := result["verification"].(map[string]any)
	count, present := verification["reused_steps"]
	return count, present
}

// measuredElapsed stands for the measured duration in the line that ends a
// proof.
var measuredElapsed = regexp.MustCompile(`elapsed=\d+ ms$`)

func TestVerifyPortfolioReuseOutput(t *testing.T) {
	outsideAChain(t)
	t.Setenv(proofchain.RootsVar, "")
	const portfolioTasks = "verification passed for the portfolio of %d feature(s): %d proven, 0 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: %d re-proven, 0 failed, 0 skipped as verified"
	const checkMode = " (check mode: nothing persisted)"

	t.Run("one command for every task", func(t *testing.T) {
		names := []string{"alpha", "beta", "gamma"}
		sharedPortfolioRepo(t, names...)
		steps := answering(t, func(int) shell.Response { return stepPassed })
		summary := fmt.Sprintf(portfolioTasks, 3, 3, 6) + "; steps: 5 reused"

		// In text mode a reuse is a line between the two that frame the
		// proof of its task.
		code, stdout, stderr := textRun("verify", "--check")
		if code != 0 || *steps != 1 {
			t.Fatalf("verify --check exited %d after %d executions:\n%s%s", code, *steps, stdout, stderr)
		}
		var want []string
		for i, name := range names {
			for j, task := range []string{"1.1", "1.2"} {
				at := fmt.Sprintf("verifying %s (%d/3) task %s (%d/2): ", name, i+1, task, j+1)
				want = append(want, at+"starting proof")
				if name != "alpha" || task != "1.1" {
					want = append(want, at+"step 1 reused the execution of alpha task 1.1 step 1")
				}
				want = append(want, fmt.Sprintf("  %s task %s: execution accepted, assertion=passed, integrity=pure, elapsed=N ms", name, task))
			}
		}
		for _, line := range want {
			if strings.Contains(line, "reused") && !strings.Contains(stdout, line+"\n") {
				t.Errorf("standard output lacks %q", line+"\n")
			}
		}
		got := strings.Split(stdout, "\n")
		if len(got) > len(want) {
			got = got[:len(want)]
		}
		for i := range got {
			got[i] = measuredElapsed.ReplaceAllString(got[i], "elapsed=N ms")
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the lines of the proofs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if !strings.Contains(stdout, summary+checkMode+"\n") {
			t.Errorf("standard output lacks %q:\n%s", summary+checkMode, stdout)
		}

		// With --json the count is in the result and each task entry lists
		// the steps that took an execution.
		*steps = 0
		result := oneEnvelope(t, 0, "verify", "--check")
		if count, _ := reusedSteps(result); count != float64(5) || *steps != 1 {
			t.Errorf("reused_steps = %v after %d executions, want 5 after one", count, *steps)
		}
		if result["summary"] != summary+checkMode {
			t.Errorf("summary = %q, want %q", result["summary"], summary+checkMode)
		}
		shared := []any{map[string]any{"step": float64(1), "from": map[string]any{"feature": "alpha", "task": "1.1", "step": float64(1)}}}
		for _, name := range names {
			for _, task := range []string{"1.1", "1.2"} {
				reused, present := reusedOf(t, result, name, task)
				if name == "alpha" && task == "1.1" {
					if present {
						t.Errorf("the task that executed holds reused = %v", reused)
					}
					continue
				}
				if !reflect.DeepEqual(reused, shared) {
					t.Errorf("%s task %s: reused = %v, want %v", name, task, reused, shared)
				}
			}
		}

		// A named run executes every step: its result gains no field.
		*steps = 0
		named := oneEnvelope(t, 0, "verify", "alpha", "--all", "--check")
		if *steps != 2 {
			t.Errorf("the named run executed %d steps, want 2", *steps)
		}
		if wire, err := json.Marshal(named); err != nil || strings.Contains(string(wire), "reused") {
			t.Errorf("the result of the named run names a reuse (%v):\n%s", err, wire)
		}

		// A run that persists states the count before nothing else.
		*steps = 0
		persisted := oneEnvelope(t, 0, "verify")
		if count, _ := reusedSteps(persisted); persisted["summary"] != summary || count != float64(5) || *steps != 1 {
			t.Errorf("the run that persists: summary = %q and reused_steps = %v after %d executions, want %q and 5 after one", persisted["summary"], count, *steps, summary)
		}
	})

	t.Run("a command of its own for every task", func(t *testing.T) {
		stalePortfolioRepo(t, "alpha", "beta")
		steps := answering(t, func(int) shell.Response { return stepPassed })
		// The summary is the one of v0.17.0.
		summary := fmt.Sprintf(portfolioTasks, 2, 2, 4) + checkMode
		code, stdout, stderr := textRun("verify", "--check")
		if code != 0 || *steps != 4 {
			t.Fatalf("verify --check exited %d after %d executions:\n%s%s", code, *steps, stdout, stderr)
		}
		if strings.Contains(stdout, "reused") || !strings.Contains(stdout, summary+"\n") {
			t.Errorf("standard output names a reuse or lacks %q:\n%s", summary, stdout)
		}
		*steps = 0
		result := oneEnvelope(t, 0, "verify", "--check")
		if count, present := reusedSteps(result); !present || count != float64(0) || *steps != 4 {
			t.Errorf("reused_steps = %v (present: %v) after %d executions, want 0 after four", count, present, *steps)
		}
		if result["summary"] != summary {
			t.Errorf("summary = %q, want %q", result["summary"], summary)
		}
		for _, name := range []string{"alpha", "beta"} {
			for _, task := range []string{"1.1", "1.2"} {
				if reused, present := reusedOf(t, result, name, task); present {
					t.Errorf("%s task %s holds reused = %v", name, task, reused)
				}
			}
		}
	})
}

func TestVerifyPortfolioReuseWarnings(t *testing.T) {
	outsideAChain(t)
	t.Setenv(proofchain.RootsVar, "")

	t.Run("an empty test run", func(t *testing.T) {
		// The four tasks of two features run one go test, which runs no
		// test.
		stalePortfolioOf(t, func(string) string {
			return strings.ReplaceAll(releasableTasks, `command: ["sh", "-c", "true"]`, `command: ["go", "test", "./internal/spec"]`)
		}, "alpha", "beta")
		steps := answering(t, func(int) shell.Response { return shell.Response{Stdout: emptyPackageOutput} })
		// The oracle: the warnings of the named runs, each with its feature
		// in front. Both sides select the two stale-code tasks of a feature.
		var want []any
		for _, name := range []string{"alpha", "beta"} {
			warnings, _ := oneEnvelope(t, 0, "verify", name, "--check")["warnings"].([]any)
			for _, warning := range warnings {
				text, _ := warning.(string)
				if !strings.Contains(text, emptyRunPhrase) {
					t.Fatalf("the named run of %s warns %q, want the warning of an empty test run", name, text)
				}
				want = append(want, name+": "+text)
			}
		}
		if len(want) != 4 || *steps != 4 {
			t.Fatalf("the named runs gave %d warnings after %d executions, want 4 after four", len(want), *steps)
		}
		*steps = 0
		result := oneEnvelope(t, 0, "verify", "--check")
		if got := result["warnings"]; !reflect.DeepEqual(got, want) || *steps != 1 {
			t.Errorf("warnings = %v after %d executions, want %v after one", got, *steps, want)
		}
	})

	t.Run("no directory for the note files", func(t *testing.T) {
		sharedPortfolioRepo(t, "alpha", "beta")
		steps := answering(t, func(int) shell.Response { return stepPassed })
		// os.TempDir reads TMPDIR on Unix, and TMP and TEMP on Windows.
		missing := filepath.Join(t.TempDir(), "missing")
		for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(name, missing)
		}
		const prefix = "no step reused an execution: "
		result := oneEnvelope(t, 0, "verify", "--check")
		warnings, _ := result["warnings"].([]any)
		last, _ := lastOf(warnings).(string)
		if *steps != 4 || len(warnings) != 1 || !strings.HasPrefix(last, prefix) || !strings.Contains(last, missing) {
			t.Errorf("warnings = %v after %d executions, want the warning alone after four", warnings, *steps)
		}
		if count, present := reusedSteps(result); !present || count != float64(0) {
			t.Errorf("reused_steps = %v (present: %v), want 0", count, present)
		}

		// The warning comes after those of the features.
		*steps = 0
		answering(t, func(step int) shell.Response {
			if step == 1 {
				return shell.Response{Stdout: emptyPackageOutput}
			}
			return stepPassed
		})
		warnings, _ = oneEnvelope(t, 0, "verify", "--check")["warnings"].([]any)
		first, _ := firstOf(warnings).(string)
		last, _ = lastOf(warnings).(string)
		if len(warnings) != 2 || first != "alpha: "+markerWarning("1.1") || !strings.HasPrefix(last, prefix) {
			t.Errorf("warnings = %v, want the warning of alpha and then the one of the note files", warnings)
		}
	})
}

func firstOf(values []any) any {
	if len(values) == 0 {
		return nil
	}
	return values[0]
}

func lastOf(values []any) any {
	if len(values) == 0 {
		return nil
	}
	return values[len(values)-1]
}
