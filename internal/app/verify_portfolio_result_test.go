package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
)

// ownCommands gives each of the two leaves of a plan a command of its own,
// which names its feature and its task. A portfolio run executes a command
// once and lends the result to the identical steps of later tasks, so a
// double that answers each start in turn reaches the step an answer is
// written for only where no two tasks share a command.
func ownCommands(name, tasks string) string {
	for _, id := range []string{"1.1", "1.2"} {
		tasks = strings.Replace(tasks, `command: ["sh", "-c", "true"]`, `command: ["sh", "-c", "true", "`+name+` `+id+`"]`, 1)
	}
	return tasks
}

// addOwnCommandsFeature is addReleasableFeature with a command of its own in
// each task.
func addOwnCommandsFeature(t *testing.T, root, name string) {
	t.Helper()
	addFeatureWithPlan(t, root, name, ownCommands(name, releasableTasks))
}

// ownMarkerWarning is markerWarning for a task of such a feature: the
// warning quotes the command.
func ownMarkerWarning(feature, id string) string {
	return strings.Replace(markerWarning(id), `["sh","-c","true"]`, `["sh","-c","true","`+feature+` `+id+`"]`, 1)
}

// stalePortfolioRepo enters a committed repository whose features hold the
// completed leaves 1.1 and 1.2 each, every leaf with a command of its own,
// and then changes the tree: every record is stale.
func stalePortfolioRepo(t *testing.T, names ...string) string {
	t.Helper()
	return stalePortfolioOf(t, func(name string) string { return ownCommands(name, releasableTasks) }, names...)
}

// stalePortfolioOf is stalePortfolioRepo with the plan that plan gives for
// each feature.
func stalePortfolioOf(t *testing.T, plan func(name string) string, names ...string) string {
	t.Helper()
	root := chdirContract(t)
	for _, name := range names {
		addFeatureWithPlan(t, root, name, plan(name))
	}
	gitify(t, root)
	for _, name := range names {
		completeReleasableFeature(t, name)
	}
	staleTree(t, root)
	return root
}

// stepPassed is the answer of a proof step that passes.
var stepPassed = shell.Response{Stdout: "ok"}

// answering installs a proof double: step n of a run, counted from 1, gets
// answer(n). It returns the counter, which a test sets to zero before a run.
func answering(t *testing.T, answer func(step int) shell.Response) *int {
	t.Helper()
	steps := 0
	previous := commandRunner
	commandRunner = integrityRunnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		steps++
		return answer(steps), nil
	})
	t.Cleanup(func() { commandRunner = previous })
	return &steps
}

// oneEnvelope runs an invocation of verify with --json and returns its
// result as the wire holds it. Standard output must be exactly one envelope,
// with nothing before it and nothing after, standard error must be empty,
// and ok, the exit status in the result and the one of the process must
// agree.
func oneEnvelope(t *testing.T, wantCode int, args ...string) map[string]any {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append(append([]string{}, args...), "--json"), &stdout, &stderr)
	text := stdout.String()
	decoder := json.NewDecoder(strings.NewReader(text))
	var envelope struct {
		SchemaVersion string         `json:"schema_version"`
		Command       string         `json:"command"`
		OK            *bool          `json:"ok"`
		Result        map[string]any `json:"result"`
	}
	if err := decoder.Decode(&envelope); err != nil || !strings.HasPrefix(text, "{") || decoder.More() {
		t.Fatalf("%v --json: standard output is not one envelope (%v):\n%s", args, err, text)
	}
	if stderr.Len() != 0 {
		t.Fatalf("%v --json wrote to standard error:\n%s", args, stderr.String())
	}
	if envelope.SchemaVersion != "v0beta1" || envelope.Command != "verify" || envelope.OK == nil || *envelope.OK != (code == 0) || envelope.Result["exit_code"] != float64(code) {
		t.Fatalf("%v --json exited %d and its envelope does not agree:\n%s", args, code, text)
	}
	if code != wantCode {
		t.Fatalf("%v --json exited %d, want %d:\n%s", args, code, wantCode, text)
	}
	return envelope.Result
}

// textRun runs an invocation in text mode.
func textRun(args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = Run(args, &out, &errs)
	return code, out.String(), errs.String()
}

// verifiedFeature reads a feature of result.verification. It fails the test
// when the object or the feature is missing.
func verifiedFeature(t *testing.T, result map[string]any, name string) map[string]any {
	t.Helper()
	verification, _ := result["verification"].(map[string]any)
	features, _ := verification["features"].([]any)
	for _, value := range features {
		if feature, _ := value.(map[string]any); feature["feature"] == name {
			return feature
		}
	}
	t.Fatalf("no feature %s in %v", name, result["verification"])
	return nil
}

// requireFeatures requires the features of result.verification, each as
// name=outcome, in the order of the result.
func requireFeatures(t *testing.T, result map[string]any, want ...string) {
	t.Helper()
	verification, _ := result["verification"].(map[string]any)
	features, _ := verification["features"].([]any)
	got := []string{}
	for _, value := range features {
		feature, _ := value.(map[string]any)
		name, _ := feature["feature"].(string)
		outcome, _ := feature["outcome"].(string)
		got = append(got, name+"="+outcome)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("features = %v, want %v", got, want)
	}
}

// wireList is a list of strings as a decoded result holds it.
func wireList(values ...string) []any {
	items := make([]any, 0, len(values))
	for _, value := range values {
		items = append(items, value)
	}
	return items
}

// requireFields fails the test for each field of an object that differs from
// the wanted value. A wanted nil is a field the object must not hold.
func requireFields(t *testing.T, label string, object map[string]any, want map[string]any) {
	t.Helper()
	keys := make([]string, 0, len(want))
	for key := range want {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		got, present := object[key]
		switch {
		case want[key] == nil && present:
			t.Errorf("%s holds %s = %v, want no such field", label, key, got)
		case want[key] != nil && !reflect.DeepEqual(got, want[key]):
			t.Errorf("%s: %s = %v, want %v", label, key, got, want[key])
		}
	}
}

// requireMeasured fails the test unless the object holds a duration under
// elapsed_ms: a whole number of milliseconds, zero or more.
func requireMeasured(t *testing.T, label string, object map[string]any) {
	t.Helper()
	if elapsed, measured := object["elapsed_ms"].(float64); !measured || elapsed < 0 || elapsed != float64(int64(elapsed)) {
		t.Errorf("%s: elapsed_ms = %v, want a duration in whole milliseconds", label, object["elapsed_ms"])
	}
}

// requireNamedEntries requires under a feature of a portfolio run the task
// entries that a run with the feature name gives on the same repository, as
// generic objects: the fields and their names are those of the wire. An
// entry of the portfolio run holds the duration of its proof besides.
func requireNamedEntries(t *testing.T, feature, named map[string]any) {
	t.Helper()
	got, _ := feature["evidence"].([]any)
	want, _ := named["evidence"].([]any)
	if len(want) == 0 || len(got) != len(want) {
		t.Fatalf("%v holds %d task entr(ies), the named run %d", feature["feature"], len(got), len(want))
	}
	for i := range got {
		entry, _ := got[i].(map[string]any)
		requireMeasured(t, "a task entry", entry)
		rest := map[string]any{}
		for key, value := range entry {
			if key != "elapsed_ms" {
				rest[key] = value
			}
		}
		if !reflect.DeepEqual(rest, want[i]) {
			t.Errorf("entry %d of %v differs from the one of the named run:\n  %v\n  %v", i, feature["feature"], rest, want[i])
		}
	}
}

// requireHolds fails the test for each text the output lacks.
func requireHolds(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q:\n%s", label, want, text)
		}
	}
}

// requireLines fails the test for each pattern that no line of the output
// matches. A pattern is anchored to a whole line.
func requireLines(t *testing.T, label, text string, patterns ...string) {
	t.Helper()
	for _, pattern := range patterns {
		if !regexp.MustCompile(`(?m)^` + pattern + `$`).MatchString(text) {
			t.Errorf("%s holds no line %s:\n%s", label, pattern, text)
		}
	}
}

// requireInOrder fails the test unless the output holds the texts one after
// the other.
func requireInOrder(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	rest := text
	for _, want := range wants {
		at := strings.Index(rest, want)
		if at < 0 {
			t.Errorf("%s does not hold %q after the texts before it:\n%s", label, want, text)
			return
		}
		rest = rest[at+len(want):]
	}
}

// addOrphanEntry copies the record of task 1.1 of a feature under the id 9,
// which its plan does not hold, and returns the path of the ledger.
func addOrphanEntry(t *testing.T, root, feature string) string {
	t.Helper()
	path := filepath.Join(root, ".walden", "evidence", feature+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the ledger of %s: %v", feature, err)
	}
	var ledger map[string]any
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatalf("decode the ledger of %s: %v", feature, err)
	}
	tasks, _ := ledger["tasks"].(map[string]any)
	if tasks["1.1"] == nil {
		t.Fatalf("the ledger of %s holds no record of task 1.1", feature)
	}
	tasks["9"] = tasks["1.1"]
	if data, err = json.MarshalIndent(ledger, "", "  "); err != nil {
		t.Fatalf("encode the ledger of %s: %v", feature, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write the ledger of %s: %v", feature, err)
	}
	return path
}

// holdsOrphan reports whether a ledger holds a record under the id 9.
func holdsOrphan(t *testing.T, path string) bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var ledger struct {
		Tasks map[string]json.RawMessage `json:"tasks"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	_, held := ledger.Tasks["9"]
	return held
}

const (
	portfolioGuarantee = "walden/evidence-integrity/v2"
	checkSuffix        = " (check mode: nothing persisted)"
	contaminatedSuffix = "; the run is contaminated and started no further proof: a new run is needed"

	actionAfterContamination = "Remove the cause of the contamination and rerun walden verify"
	actionAfterFailure       = "Fix the failing proofs and rerun walden verify"
	actionAfterBlock         = "Resolve what blocks each blocked feature and rerun walden verify"
	actionForAdoption        = "Review walden adopt: it can seal the recorded pass of each task left for adoption"
)

func TestVerifyPortfolioResult(t *testing.T) {
	outsideAChain(t)

	t.Run("a passing run", func(t *testing.T) {
		// alpha and beta hold two stale tasks each, gamma two tasks verified
		// on the tree the run finds, and a-draft is the feature that walden
		// feature init makes. alpha and gamma hold an orphaned entry each.
		root := stalePortfolioRepo(t, "alpha", "beta")
		addOwnCommandsFeature(t, root, "gamma")
		completeReleasableFeature(t, "gamma")
		integrityMustCLI(t, "feature", "init", "a-draft")
		orphans := []string{addOrphanEntry(t, root, "alpha"), addOrphanEntry(t, root, "gamma")}
		// The first step of a run, the first proof of alpha, passes without
		// running any test.
		steps := answering(t, func(step int) shell.Response {
			if step == 1 {
				return shell.Response{Stdout: emptyPackageOutput}
			}
			return stepPassed
		})
		warning := ownMarkerWarning("alpha", "1.1")
		const summary = "verification passed for the portfolio of 4 feature(s): 2 proven, 0 failed, 0 blocked, 0 not run, 2 with nothing to verify; tasks: 4 re-proven, 0 failed, 2 skipped as verified"
		before := waldenFiles(t, root)

		// The reference: the run with the feature name, on the same
		// repository. Its warning names no feature.
		named := oneEnvelope(t, 0, "verify", "alpha", "--check")
		requireFields(t, "the named run", named, map[string]any{"warnings": wireList(warning)})
		namedScope, _ := named["scope"].(map[string]any)

		*steps = 0
		checked := oneEnvelope(t, 0, "verify", "--check")
		if *steps != 4 {
			t.Errorf("%d steps ran, want the four of alpha and beta", *steps)
		}
		requireFeatures(t, checked, "a-draft=nothing-to-verify", "alpha=proven", "beta=proven", "gamma=nothing-to-verify")
		requireFields(t, "the result", checked, map[string]any{
			"summary": summary + checkSuffix,
			"scope": map[string]any{
				"kind": "portfolio", "features": wireList("a-draft", "alpha", "beta", "gamma"), "guarantee": portfolioGuarantee,
			},
			// The warning of a feature names it. A run with --check removes
			// no orphaned entry and names no removal.
			"warnings": wireList("alpha: " + warning),
			// The fields of a named run stay its own.
			"evidence": nil, "kept": nil, "left_for_adoption": nil, "next_action": nil,
		})
		if namedScope["guarantee"] != portfolioGuarantee {
			t.Errorf("the named run reports the guarantee %v, the portfolio run %s", namedScope["guarantee"], portfolioGuarantee)
		}
		verification, _ := checked["verification"].(map[string]any)
		requireMeasured(t, "the run", verification)
		requireFields(t, "result.verification", verification, map[string]any{"contamination": nil})

		alpha := verifiedFeature(t, checked, "alpha")
		requireNamedEntries(t, alpha, named)
		requireMeasured(t, "alpha", alpha)
		requireFields(t, "alpha", alpha, map[string]any{
			"skipped": float64(0), "reason": nil, "not_run": nil, "kept": nil, "left_for_adoption": nil,
			"evidence_persisted": nil, // nothing was to be saved
		})
		// Nothing is timed where no proof ran.
		requireFields(t, "gamma", verifiedFeature(t, checked, "gamma"), map[string]any{
			"skipped": float64(2), "evidence": nil, "elapsed_ms": nil, "evidence_persisted": nil,
		})
		requireFields(t, "a-draft", verifiedFeature(t, checked, "a-draft"), map[string]any{
			"skipped": float64(0), "evidence": nil, "elapsed_ms": nil, "reason": nil,
		})

		// In text mode a run that passes prints its result on standard
		// output.
		*steps = 0
		code, stdout, stderr := textRun("verify", "--check")
		if code != 0 || stderr != "" {
			t.Fatalf("verify --check exited %d with standard error:\n%s", code, stderr)
		}
		requireHolds(t, "standard output", stdout,
			"Summary: "+summary+checkSuffix+"\n",
			"Scope: portfolio: a-draft, alpha, beta, gamma; guarantee: "+portfolioGuarantee+"\n",
			"Verification:\n",
			"- a-draft: nothing-to-verify\n",
			"Warnings:\n- alpha: "+warning+"\n",
			"Exit code: 0\n",
		)
		requireLines(t, "standard output", stdout,
			`Verification elapsed: \d+ ms`,
			`- alpha: proven re-proven=2 failed=0 skipped=0 elapsed=\d+ ms`,
			`- beta: proven re-proven=2 failed=0 skipped=0 elapsed=\d+ ms`,
			`- gamma: nothing-to-verify re-proven=0 failed=0 skipped=2`,
			`  - 1\.1: verified .*passed=true elapsed=\d+ ms .*`,
			`  - 1\.2: verified .*passed=true elapsed=\d+ ms .*`,
		)
		requireInOrder(t, "standard output", stdout, "- a-draft: ", "- alpha: ", "- beta: ", "- gamma: ")
		if strings.Contains(stdout, "Next action:") || strings.Contains(stdout, "orphaned") {
			t.Errorf("a passing run with --check proposes an action or names a removal:\n%s", stdout)
		}
		if !reflect.DeepEqual(waldenFiles(t, root), before) {
			t.Error("the runs with --check changed a file under .walden")
		}

		// Without --check the run saves, removes the orphaned entries and
		// names each removal with its feature, also where no proof ran.
		*steps = 0
		saved := oneEnvelope(t, 0, "verify")
		requireFeatures(t, saved, "a-draft=nothing-to-verify", "alpha=proven", "beta=proven", "gamma=nothing-to-verify")
		requireFields(t, "the result", saved, map[string]any{
			"summary": summary,
			"warnings": wireList(
				"alpha: pruned 1 orphaned evidence entry no longer in the plan: 9",
				"alpha: "+warning,
				"gamma: pruned 1 orphaned evidence entry no longer in the plan: 9",
			),
		})
		for _, name := range []string{"alpha", "beta", "gamma"} {
			requireFields(t, name, verifiedFeature(t, saved, name), map[string]any{"evidence_persisted": true})
		}
		requireFields(t, "a-draft", verifiedFeature(t, saved, "a-draft"), map[string]any{"evidence_persisted": nil})
		for _, path := range orphans {
			if holdsOrphan(t, path) {
				t.Errorf("the orphaned entry is still in %s", path)
			}
		}
		// No duration of the run reaches a ledger.
		for path, content := range waldenFiles(t, root) {
			if strings.Contains(content, "elapsed") {
				t.Errorf("%s holds a duration of the run", path)
			}
		}

		// The next run finds every task verified: it exits 0 and proves
		// nothing.
		*steps = 0
		idle := oneEnvelope(t, 0, "verify")
		requireFeatures(t, idle, "a-draft=nothing-to-verify", "alpha=nothing-to-verify", "beta=nothing-to-verify", "gamma=nothing-to-verify")
		requireFields(t, "the result", idle, map[string]any{
			"summary": "verification passed for the portfolio of 4 feature(s): 0 proven, 0 failed, 0 blocked, 0 not run, 4 with nothing to verify; tasks: 0 re-proven, 0 failed, 6 skipped as verified",
		})
		// With nothing to report the warnings stay null, as in a named run.
		if warnings, reported := idle["warnings"]; !reported || warnings != nil {
			t.Errorf("warnings = %v, want null", warnings)
		}
		if *steps != 0 {
			t.Errorf("%d steps ran with every task verified", *steps)
		}
	})

	t.Run("a failing run", func(t *testing.T) {
		root := stalePortfolioRepo(t, "alpha", "beta")
		// Step 1, the first proof of alpha, passes without running any
		// test. Step 3, the first proof of beta, exits with an unexpected
		// code.
		portfolioAnswers := func(step int) shell.Response {
			switch step {
			case 1:
				return shell.Response{Stdout: emptyPackageOutput}
			case 3:
				return shell.Response{ExitCode: 7, Stderr: "boom"}
			}
			return stepPassed
		}
		warning := ownMarkerWarning("alpha", "1.1")
		const summary = "verification failed for the portfolio of 2 feature(s): 1 proven, 1 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: 3 re-proven, 1 failed, 0 skipped as verified" + checkSuffix
		before := waldenFiles(t, root)

		// The reference for beta: the named run, whose first step fails.
		answering(t, func(step int) shell.Response {
			if step == 1 {
				return shell.Response{ExitCode: 7, Stderr: "boom"}
			}
			return stepPassed
		})
		named := oneEnvelope(t, 1, "verify", "beta", "--check")

		steps := answering(t, portfolioAnswers)
		failed := oneEnvelope(t, 1, "verify", "--check")
		if *steps != 4 {
			t.Errorf("%d steps ran, want four: a failed proof ends nothing", *steps)
		}
		requireFeatures(t, failed, "alpha=proven", "beta=failed")
		requireFields(t, "the result", failed, map[string]any{
			"summary":     summary,
			"next_action": actionAfterFailure,
			"warnings":    wireList("alpha: " + warning),
		})
		verification, _ := failed["verification"].(map[string]any)
		requireFields(t, "result.verification", verification, map[string]any{"contamination": nil})
		beta := verifiedFeature(t, failed, "beta")
		requireNamedEntries(t, beta, named)
		entries, _ := beta["evidence"].([]any)
		first, _ := entries[0].(map[string]any)
		failure, _ := first["failure"].(string)
		if first["task_id"] != "1.1" || first["state"] != "failed" || first["passed"] != false || !strings.Contains(failure, "exited with code 7") {
			t.Errorf("the failed task of beta reads %v", first)
		}
		second, _ := entries[1].(map[string]any)
		if second["task_id"] != "1.2" || second["state"] != "verified" || second["passed"] != true {
			t.Errorf("the task after the failed one reads %v", second)
		}

		// In text mode a run that fails prints the whole result on standard
		// error, its warnings included.
		*steps = 0
		code, stdout, stderr := textRun("verify", "--check")
		if code != 1 {
			t.Fatalf("verify --check exited %d, want 1:\n%s", code, stderr)
		}
		for _, part := range []string{"Summary:", "Verification:", "Next action:", "Warnings:", "Exit code:"} {
			if strings.Contains(stdout, part) {
				t.Errorf("standard output holds %q of the result of a run that fails:\n%s", part, stdout)
			}
		}
		requireHolds(t, "standard error", stderr,
			"Summary: "+summary+"\n",
			"Scope: portfolio: alpha, beta; guarantee: "+portfolioGuarantee+"\n",
			"Verification:\n",
			"Next action: "+actionAfterFailure+"\n",
			"Warnings:\n- alpha: "+warning+"\n",
			"Exit code: 1\n",
		)
		requireLines(t, "standard error", stderr,
			`Verification elapsed: \d+ ms`,
			`- alpha: proven re-proven=2 failed=0 skipped=0 elapsed=\d+ ms`,
			`- beta: failed re-proven=1 failed=1 skipped=0 elapsed=\d+ ms`,
			`  - 1\.1: failed \(.*exited with code 7.*\) .*passed=false elapsed=\d+ ms .*`,
		)
		if !reflect.DeepEqual(waldenFiles(t, root), before) {
			t.Error("the runs with --check changed a file under .walden")
		}
	})

	t.Run("a contaminated run", func(t *testing.T) {
		// One feature for each outcome, written out of name order. a-nothing
		// is a draft, the ledger of b-blocked holds conflict markers, and
		// the first proof of d-failed changes the tree.
		root := chdirContract(t)
		names := []string{"e-not-run", "c-proven", "d-failed", "b-blocked"}
		for _, name := range names {
			addOwnCommandsFeature(t, root, name)
		}
		gitify(t, root)
		for _, name := range names {
			completeReleasableFeature(t, name)
		}
		staleTree(t, root)
		integrityMustCLI(t, "feature", "init", "a-nothing")
		conflicted := filepath.Join(root, ".walden", "evidence", "b-blocked.json")
		if err := os.WriteFile(conflicted, []byte("<<<<<<< HEAD\n{}\n=======\n{}\n>>>>>>> other\n"), 0o644); err != nil {
			t.Fatalf("write the conflicted ledger: %v", err)
		}
		late := filepath.Join(root, "late")
		// b-blocked runs no proof and c-proven two: step 3 is the first
		// proof of d-failed.
		steps := answering(t, func(step int) shell.Response {
			if step == 3 {
				if err := os.WriteFile(late, []byte("changed by a proof"), 0o644); err != nil {
					t.Errorf("change the tree: %v", err)
				}
			}
			return stepPassed
		})
		const summary = "verification failed for the portfolio of 5 feature(s): 1 proven, 1 failed, 1 blocked, 1 not run, 1 with nothing to verify; tasks: 2 re-proven, 1 failed, 0 skipped as verified" + checkSuffix
		const warning = "proof side effects of task 1.1 of d-failed modified the repository: late" + contaminatedSuffix
		before := waldenFiles(t, root)

		// The cause of the block is the error of the named run on the same
		// feature, which names the ledger.
		code, _, namedError := textRun("verify", "b-blocked", "--check")
		cause := strings.TrimSpace(namedError)
		if code != 1 || !strings.Contains(cause, "b-blocked.json") || *steps != 0 {
			t.Fatalf("the named run on b-blocked exited %d after %d steps: %s", code, *steps, cause)
		}

		result := oneEnvelope(t, 1, "verify", "--check")
		if *steps != 3 {
			t.Errorf("%d steps ran, want three: no proof starts once the run is contaminated", *steps)
		}
		requireFeatures(t, result, "a-nothing=nothing-to-verify", "b-blocked=blocked", "c-proven=proven", "d-failed=failed", "e-not-run=not-run")
		requireFields(t, "the result", result, map[string]any{
			"summary": summary,
			"scope": map[string]any{
				"kind": "portfolio", "features": wireList("a-nothing", "b-blocked", "c-proven", "d-failed", "e-not-run"), "guarantee": portfolioGuarantee,
			},
			"next_action": actionAfterContamination,
			"warnings":    wireList(warning),
		})
		verification, _ := result["verification"].(map[string]any)
		requireFields(t, "result.verification", verification, map[string]any{
			"contamination": map[string]any{"feature": "d-failed", "task": "1.1", "cause": "proof-changed-tree", "paths": wireList("late")},
		})
		requireFields(t, "b-blocked", verifiedFeature(t, result, "b-blocked"), map[string]any{
			"reason": cause, "evidence": nil, "skipped": float64(0), "elapsed_ms": nil,
		})
		contaminated := verifiedFeature(t, result, "d-failed")
		requireFields(t, "d-failed", contaminated, map[string]any{"not_run": wireList("1.2"), "skipped": float64(0)})
		entries, _ := contaminated["evidence"].([]any)
		if len(entries) != 1 {
			t.Fatalf("d-failed holds %d task entr(ies), want the one of the proof that ran", len(entries))
		}
		entry, _ := entries[0].(map[string]any)
		failure, _ := entry["failure"].(string)
		if entry["task_id"] != "1.1" || entry["state"] != "failed" || entry["passed"] != false ||
			!strings.Contains(failure, "working tree changed while task 1.1 proof ran") || !strings.Contains(failure, "late") {
			t.Errorf("the task that changed the tree reads %v", entry)
		}
		requireFields(t, "e-not-run", verifiedFeature(t, result, "e-not-run"), map[string]any{
			"evidence": nil, "skipped": float64(0), "elapsed_ms": nil, "reason": nil,
		})

		// In text mode: the five lines in name order and the warning, on
		// standard error.
		if err := os.Remove(late); err != nil {
			t.Fatalf("restore the tree: %v", err)
		}
		*steps = 0
		code, stdout, stderr := textRun("verify", "--check")
		if code != 1 || strings.Contains(stdout, "Summary:") || strings.Contains(stdout, "Warnings:") {
			t.Fatalf("verify --check exited %d with standard output:\n%s", code, stdout)
		}
		requireHolds(t, "standard error", stderr,
			"Summary: "+summary+"\n",
			"Scope: portfolio: a-nothing, b-blocked, c-proven, d-failed, e-not-run; guarantee: "+portfolioGuarantee+"\n",
			"Next action: "+actionAfterContamination+"\n",
			"Warnings:\n- "+warning+"\n",
			"Exit code: 1\n",
		)
		requireInOrder(t, "standard error", stderr,
			"- a-nothing: nothing-to-verify\n",
			"- b-blocked: blocked ("+cause+")\n",
			"- c-proven: proven re-proven=2 failed=0 skipped=0 elapsed=",
			"- d-failed: failed re-proven=0 failed=1 skipped=0 elapsed=",
			"  not run: 1.2\n",
			"- e-not-run: not-run\n",
		)
		requireLines(t, "standard error", stderr,
			`  - 1\.1: failed \(.*working tree changed while task 1\.1 proof ran.*late.*\) .*passed=false elapsed=\d+ ms assertion=passed integrity=mutated cause=1\.1 changed=late`,
		)
		if err := os.Remove(late); err != nil {
			t.Fatalf("restore the tree: %v", err)
		}
		if !reflect.DeepEqual(waldenFiles(t, root), before) {
			t.Error("the runs with --check changed a file under .walden")
		}
	})

	t.Run("a ledger that cannot be saved", func(t *testing.T) {
		// alpha holds two leaves written as done and no ledger; beta holds
		// two stale tasks.
		root := chdirContract(t)
		writeRawFeatureFile(t, root, "alpha", "requirements.md", releasableRequirements)
		writeRawFeatureFile(t, root, "alpha", "design.md", releasableDesign)
		writeRawFeatureFile(t, root, "alpha", "tasks.md", strings.ReplaceAll(ownCommands("alpha", releasableTasks), "- [ ]", "- [x]"))
		for _, phase := range []string{"requirements", "design", "tasks"} {
			integrityMustCLI(t, "review", "open", "alpha", "--phase", phase)
			integrityMustCLI(t, "review", "approve", "alpha", "--phase", phase)
		}
		addOwnCommandsFeature(t, root, "beta")
		gitify(t, root)
		completeReleasableFeature(t, "beta")
		staleTree(t, root)
		ledger := filepath.Join(root, ".walden", "evidence", "alpha.json")
		// A proof leaves a directory where the ledger goes: the save fails.
		steps := answering(t, func(int) shell.Response {
			if err := os.MkdirAll(ledger, 0o755); err != nil {
				t.Errorf("make the directory: %v", err)
			}
			return stepPassed
		})

		result := oneEnvelope(t, 1, "verify")
		if *steps != 4 {
			t.Errorf("%d steps ran, want four: the feature after the blocked one is proven", *steps)
		}
		requireFeatures(t, result, "alpha=blocked", "beta=proven")
		requireFields(t, "the result", result, map[string]any{
			"summary":     "verification failed for the portfolio of 2 feature(s): 1 proven, 0 failed, 1 blocked, 0 not run, 0 with nothing to verify; tasks: 4 re-proven, 0 failed, 0 skipped as verified",
			"next_action": actionAfterBlock,
		})
		alpha := verifiedFeature(t, result, "alpha")
		requireFields(t, "alpha", alpha, map[string]any{"evidence_persisted": false})
		requireMeasured(t, "alpha", alpha)
		reason, _ := alpha["reason"].(string)
		if !strings.HasPrefix(reason, "persist refreshed evidence: ") || !strings.Contains(reason, "alpha.json") {
			t.Errorf("the cause of the block is %q, want the error of the save, which names the ledger", reason)
		}
		// The outcome of each proof that ran is reported.
		entries, _ := alpha["evidence"].([]any)
		ids := []any{}
		for _, value := range entries {
			entry, _ := value.(map[string]any)
			if entry["passed"] != true {
				t.Errorf("task %v of alpha reads %v, and its proof passed", entry["task_id"], entry)
			}
			ids = append(ids, entry["task_id"])
		}
		if !reflect.DeepEqual(ids, wireList("1.1", "1.2")) {
			t.Errorf("alpha reports the tasks %v, want the two whose proofs ran", ids)
		}
		requireFields(t, "beta", verifiedFeature(t, result, "beta"), map[string]any{"evidence_persisted": true})

		// In text mode the feature says that its results were not saved.
		// beta was saved by the run above and has nothing to verify now.
		if err := os.Remove(ledger); err != nil {
			t.Fatalf("remove the directory: %v", err)
		}
		*steps = 0
		code, _, stderr := textRun("verify")
		if code != 1 || *steps != 2 {
			t.Fatalf("verify exited %d after %d steps, want 1 after the two of alpha:\n%s", code, *steps, stderr)
		}
		requireHolds(t, "standard error", stderr,
			"Summary: verification failed for the portfolio of 2 feature(s): 0 proven, 0 failed, 1 blocked, 0 not run, 1 with nothing to verify; tasks: 2 re-proven, 0 failed, 2 skipped as verified\n",
			"  evidence not persisted; task results describe this attempt only\n",
			"Next action: "+actionAfterBlock+"\n",
		)
		requireLines(t, "standard error", stderr,
			`- alpha: blocked re-proven=2 failed=0 skipped=0 \(persist refreshed evidence: .*alpha\.json.*\) elapsed=\d+ ms`,
			`- beta: nothing-to-verify re-proven=0 failed=0 skipped=2`,
		)
	})

	t.Run("a root below the top level of its repository", func(t *testing.T) {
		// The delivery task 1.1 of subdirectory-demo is attested, its task
		// 1.2 and the two of zeta are verified.
		top, root := layoutRepo(t, "pkg/app", subdirectoryTasks, passingFiles)
		addOwnCommandsFeature(t, root, "zeta")
		integrityMustCLI(t, "task", "complete", subdirectoryFeature, "1.1")
		integrityMustCLI(t, "task", "complete", subdirectoryFeature, "1.2")
		completeReleasableFeature(t, "zeta")
		commitEverything(t, top, "evidence")
		status := filepath.Join(root, "status.txt")
		previous := commandRunner
		t.Cleanup(func() { commandRunner = previous })
		// Every proof appends to a file of the root.
		commandRunner = appendingRunner{path: status}
		const warning = "proof side effects of task 1.2 of " + subdirectoryFeature + " modified the repository: status.txt" + contaminatedSuffix

		result := oneEnvelope(t, 1, "verify", "--all", "--check")
		requireFeatures(t, result, subdirectoryFeature+"=failed", "zeta=not-run")
		requireFields(t, "the result", result, map[string]any{
			"warnings":    wireList(warning),
			"next_action": actionAfterContamination,
		})
		verification, _ := result["verification"].(map[string]any)
		// The path is named from the root, not from the top level.
		requireFields(t, "result.verification", verification, map[string]any{
			"contamination": map[string]any{"feature": subdirectoryFeature, "task": "1.2", "cause": "proof-changed-tree", "paths": wireList("status.txt")},
		})
		if text, err := json.Marshal(result); err != nil || strings.Contains(string(text), "pkg/app/status.txt") {
			t.Errorf("the result names the path from the top level (%v): %s", err, text)
		}

		if err := os.WriteFile(status, []byte(passingFiles["status.txt"]), 0o644); err != nil {
			t.Fatalf("restore the file: %v", err)
		}
		code, _, stderr := textRun("verify", "--all", "--check")
		if code != 1 || strings.Contains(stderr, "pkg/app/status.txt") {
			t.Fatalf("verify --all --check exited %d:\n%s", code, stderr)
		}
		requireHolds(t, "standard error", stderr, "Warnings:\n- "+warning+"\n", "- zeta: not-run\n")
		requireLines(t, "standard error", stderr,
			`- `+subdirectoryFeature+`: failed re-proven=0 failed=1 skipped=0 elapsed=\d+ ms`,
			`  - 1\.2: failed .* cause=1\.2 changed=status\.txt`,
		)
	})

	t.Run("a refused run", func(t *testing.T) {
		// Inside the proof of a task of the root the run is refused: one
		// envelope with the error, and no object of a run.
		root := stalePortfolioRepo(t, "alpha")
		steps := passingRunner(t)
		t.Setenv(proofchain.EnvVar, proofchain.Chain{{Root: root, Feature: "alpha", Task: "1.1"}}.Encode())

		result := oneEnvelope(t, 1, "verify")
		refusal, _ := result["summary"].(string)
		if !strings.HasPrefix(refusal, "task 1.1 of alpha is running its proof above this command") {
			t.Errorf("the refused run answers %q", refusal)
		}
		requireFields(t, "the result", result, map[string]any{"verification": nil, "scope": nil})
		code, stdout, stderr := textRun("verify")
		if code != 1 || stdout != "" || stderr != refusal+"\n" {
			t.Errorf("in text mode the refused run exited %d with standard output %q and standard error:\n%s", code, stdout, stderr)
		}

		// A rejected invocation gives one envelope too.
		t.Setenv(proofchain.EnvVar, "")
		rejected := oneEnvelope(t, 1, "verify", "--task", "1.1")
		requireFields(t, "the result", rejected, map[string]any{
			"summary": "--task needs a feature name: run 'walden verify --help'", "verification": nil,
		})
		if *steps != 0 {
			t.Errorf("%d steps ran in a refused and in a rejected run", *steps)
		}
	})
}

func TestVerifyPortfolioKeepsAndLeaves(t *testing.T) {
	outsideAChain(t)
	// namedSteps runs the named run of a feature and returns its result
	// with the number of steps it ran.
	namedRun := func(t *testing.T, steps *int, args ...string) (map[string]any, int) {
		t.Helper()
		*steps = 0
		result := oneEnvelope(t, 0, append([]string{"verify"}, args...)...)
		return result, *steps
	}

	t.Run("a delivered task is kept", func(t *testing.T) {
		// Task 1.1 of markers is delivered at the commit, its task 1.2 and
		// the two of zeta are verified.
		root, head := deliveredStatusRepo(t)
		addOwnCommandsFeature(t, root, "zeta")
		completeReleasableFeature(t, "zeta")
		steps := passingRunner(t)
		kept := []any{map[string]any{"task_id": "1.1", "commit": head, "sealed": false}}

		// With every task verified a plain run proves nothing.
		named, _ := namedRun(t, steps, verifyTaskFeature, "--check")
		requireFields(t, "the named run", named, map[string]any{"kept": kept})
		*steps = 0
		plain := oneEnvelope(t, 0, "verify", "--check")
		if *steps != 0 {
			t.Errorf("%d steps ran with every task verified or delivered", *steps)
		}
		requireFeatures(t, plain, "markers=nothing-to-verify", "zeta=nothing-to-verify")
		requireFields(t, "the result", plain, map[string]any{
			"summary": "verification passed for the portfolio of 2 feature(s): 0 proven, 0 failed, 0 blocked, 0 not run, 2 with nothing to verify; tasks: 0 re-proven, 0 failed, 3 skipped as verified" + checkSuffix,
			"kept":    nil, "next_action": nil,
		})
		requireFields(t, "markers", verifiedFeature(t, plain, verifyTaskFeature), map[string]any{
			"kept": named["kept"], "skipped": float64(1), "left_for_adoption": nil, "elapsed_ms": nil,
		})
		code, stdout, stderr := textRun("verify", "--check")
		if code != 0 || stderr != "" {
			t.Fatalf("verify --check exited %d: %s", code, stderr)
		}
		requireInOrder(t, "standard output", stdout,
			"- markers: nothing-to-verify re-proven=0 failed=0 skipped=1\n",
			"  kept as delivered: 1.1 at "+head+"\n",
			"- zeta: nothing-to-verify re-proven=0 failed=0 skipped=2\n",
		)

		// With --all the run proves what the named runs prove: every
		// completed task, the delivered one aside.
		named, markerSteps := namedRun(t, steps, verifyTaskFeature, "--all", "--check")
		_, zetaSteps := namedRun(t, steps, "zeta", "--all", "--check")
		*steps = 0
		all := oneEnvelope(t, 0, "verify", "--all", "--check")
		if markerSteps != 1 || zetaSteps != 2 || *steps != markerSteps+zetaSteps {
			t.Errorf("with --all the run ran %d steps, the named runs %d and %d, want 1 and 2", *steps, markerSteps, zetaSteps)
		}
		requireFeatures(t, all, "markers=proven", "zeta=proven")
		markers := verifiedFeature(t, all, verifyTaskFeature)
		requireFields(t, "markers", markers, map[string]any{"kept": named["kept"], "skipped": float64(0)})
		requireNamedEntries(t, markers, named)

		// The tree moves on: the delivered task stays kept at its commit,
		// and the run proves the three that are stale.
		diagnosticsFile(t, root, "notes.txt", "superseded\n")
		integrityGit(t, root, "commit", "-qam", "the notes move on")
		named, markerSteps = namedRun(t, steps, verifyTaskFeature, "--check")
		requireFields(t, "the named run", named, map[string]any{"kept": kept})
		*steps = 0
		moved := oneEnvelope(t, 0, "verify", "--check")
		if markerSteps != 1 || *steps != 3 {
			t.Errorf("on the new tree the run ran %d steps and the named run of markers %d, want 3 and 1", *steps, markerSteps)
		}
		requireFeatures(t, moved, "markers=proven", "zeta=proven")
		requireFields(t, "the result", moved, map[string]any{
			"summary": "verification passed for the portfolio of 2 feature(s): 2 proven, 0 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: 3 re-proven, 0 failed, 0 skipped as verified" + checkSuffix,
		})
		markers = verifiedFeature(t, moved, verifyTaskFeature)
		requireFields(t, "markers", markers, map[string]any{"kept": kept})
		requireNamedEntries(t, markers, named)
	})

	t.Run("a pass that awaits adoption is left", func(t *testing.T) {
		// Task 1.1 of markers passed before the plan declared its proof as
		// a delivery proof; its task 1.2 and the two of zeta are verified.
		root, _ := awaitingAdoptionRepo(t, true)
		addOwnCommandsFeature(t, root, "zeta")
		completeReleasableFeature(t, "zeta")
		steps := passingRunner(t)

		named, _ := namedRun(t, steps, verifyTaskFeature, "--check")
		requireFields(t, "the named run", named, map[string]any{"left_for_adoption": wireList("1.1")})
		*steps = 0
		plain := oneEnvelope(t, 0, "verify", "--check")
		if *steps != 0 {
			t.Errorf("%d steps ran: a pass that awaits adoption is not proven", *steps)
		}
		requireFeatures(t, plain, "markers=nothing-to-verify", "zeta=nothing-to-verify")
		// The next action keeps the portfolio as its scope.
		requireFields(t, "the result", plain, map[string]any{"next_action": actionForAdoption, "left_for_adoption": nil})
		requireFields(t, "markers", verifiedFeature(t, plain, verifyTaskFeature), map[string]any{
			"left_for_adoption": named["left_for_adoption"], "skipped": float64(1), "kept": nil,
		})
		code, stdout, stderr := textRun("verify", "--check")
		if code != 0 || stderr != "" {
			t.Fatalf("verify --check exited %d: %s", code, stderr)
		}
		requireInOrder(t, "standard output", stdout,
			"- markers: nothing-to-verify re-proven=0 failed=0 skipped=1\n",
			"  left for adoption: 1.1 — walden adopt markers\n",
			"- zeta: nothing-to-verify re-proven=0 failed=0 skipped=2\n",
			"Next action: "+actionForAdoption+"\n",
		)

		// With --all the pass stays left, and as many steps run as in the
		// named runs.
		named, markerSteps := namedRun(t, steps, verifyTaskFeature, "--all", "--check")
		_, zetaSteps := namedRun(t, steps, "zeta", "--all", "--check")
		*steps = 0
		all := oneEnvelope(t, 0, "verify", "--all", "--check")
		if markerSteps != 1 || zetaSteps != 2 || *steps != markerSteps+zetaSteps {
			t.Errorf("with --all the run ran %d steps, the named runs %d and %d, want 1 and 2", *steps, markerSteps, zetaSteps)
		}
		requireFeatures(t, all, "markers=proven", "zeta=proven")
		requireFields(t, "the result", all, map[string]any{"next_action": actionForAdoption})
		markers := verifiedFeature(t, all, verifyTaskFeature)
		requireFields(t, "markers", markers, map[string]any{"left_for_adoption": named["left_for_adoption"]})
		requireNamedEntries(t, markers, named)
	})
}

func TestNamedRunGainsNothing(t *testing.T) {
	outsideAChain(t)
	stalePortfolioRepo(t, "alpha", "beta")
	passingRunner(t)
	// The fields a run with a feature name gives, as of v0.16.3.
	fields := map[string]bool{
		"summary": true, "changed_files": true, "skipped_files": true, "warnings": true, "exit_code": true,
		"evidence": true, "scope": true, "next_action": true, "kept": true, "left_for_adoption": true,
	}
	for _, tc := range []struct {
		args []string
		kind string
	}{
		{[]string{"verify", "alpha", "--check"}, "feature"},
		{[]string{"verify", "alpha", "--all", "--check"}, "feature"},
		{[]string{"verify", "alpha", "--task", "1.1", "--check"}, "task"},
		{[]string{"verify", "alpha"}, "feature"},
		{[]string{"verify", "beta", "--task", "1.2"}, "task"},
	} {
		result := oneEnvelope(t, 0, tc.args...)
		for key := range result {
			if !fields[key] {
				t.Errorf("%v: the result holds %q, which a named run does not give", tc.args, key)
			}
		}
		scope, _ := result["scope"].(map[string]any)
		if scope["kind"] != tc.kind || scope["guarantee"] != portfolioGuarantee {
			t.Errorf("%v: scope = %v, want the kind %s", tc.args, scope, tc.kind)
		}
		entries, _ := result["evidence"].([]any)
		if len(entries) == 0 {
			t.Errorf("%v: the result holds no task entry under evidence", tc.args)
		}
	}
}
