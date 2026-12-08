package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
)

// sharedLeaves gives the two tasks of every feature of the portfolio one
// command: the step that leaves the line "shared".
func sharedLeaves(out string) map[string][]proofLeaf {
	leaves := []proofLeaf{{done: true, argv: lineStep(out, "shared")}, {done: true, argv: lineStep(out, "shared")}}
	return map[string][]proofLeaf{"aaa": leaves, "ledger-demo": leaves, "zzz": leaves}
}

// firstShared is the step that executes in a run over sharedLeaves: the
// others take its execution.
var firstShared = evidence.StepOrigin{Feature: "aaa", Task: "1.1", Step: 1}

// ledgerFile is the ledger of a feature as its file holds it.
func ledgerFile(t *testing.T, root, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(evidence.DocumentPath(root, name))
	if err != nil {
		t.Fatalf("read the ledger of %s: %v", name, err)
	}
	var ledger map[string]any
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatalf("decode the ledger of %s: %v", name, err)
	}
	return ledger
}

// ledgerSteps are the steps of the record of a task as the file holds them.
func ledgerSteps(t *testing.T, root, name, task string) []map[string]any {
	t.Helper()
	tasks, _ := ledgerFile(t, root, name)["tasks"].(map[string]any)
	record, _ := tasks[task].(map[string]any)
	values, _ := record["steps"].([]any)
	if len(values) == 0 {
		t.Fatalf("the ledger of %s holds no step for task %s", name, task)
	}
	steps := make([]map[string]any, 0, len(values))
	for _, value := range values {
		step, _ := value.(map[string]any)
		steps = append(steps, step)
	}
	return steps
}

// wireValue is a value as a decoded JSON document holds it.
func wireValue(t *testing.T, value any) any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode %v: %v", value, err)
	}
	var wire any
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return wire
}

// requireReusedRecords fails the test unless the ledgers of a portfolio whose
// tasks share one command hold what a run that executed it once writes. The
// step that executed has its duration and no name. Every other step has its
// own command and expected exit, the exit code and the digest of that
// execution, its name, and no duration.
func requireReusedRecords(t *testing.T, root string, command []string) {
	t.Helper()
	executed := ledgerSteps(t, root, firstShared.Feature, firstShared.Task)[0]
	if _, timed := executed["duration_ms"]; !timed || executed["reused_from"] != nil {
		t.Errorf("the step that executed is recorded as %v, want a duration and no name", executed)
	}
	for _, name := range portfolioNames {
		for _, task := range []string{"1.1", "1.2"} {
			if name == firstShared.Feature && task == firstShared.Task {
				continue
			}
			steps := ledgerSteps(t, root, name, task)
			step := steps[0]
			want := map[string]any{
				"command":       wireValue(t, command),
				"expected_exit": float64(0),
				"actual_exit":   executed["actual_exit"],
				"output_digest": executed["output_digest"],
				"reused_from":   wireValue(t, firstShared),
			}
			if len(steps) != 1 || !reflect.DeepEqual(step, want) {
				t.Errorf("%s task %s is recorded as %v, want one step: %v", name, task, steps, want)
			}
		}
	}
}

// reading names one state that a command derives from a ledger: the
// command, the feature, the task and, for a proof step that covers a
// statement in a trace, the statement and the step.
type reading struct {
	command, feature, task, covering string
}

// ledgerReadings are the states that the commands that read a ledger derive
// for the tasks of the portfolio: walden evidence status and walden release
// check for each task, and walden trace, for a binary that has it, for each
// leaf and for each proof step that covers a statement.
func ledgerReadings(t *testing.T, binary, root string, trace bool) map[reading]string {
	t.Helper()
	readings := map[reading]string{}
	for _, name := range portfolioNames {
		for id, entry := range statesOf(t, binary, root, name) {
			readings[reading{"evidence status", name, id, ""}] = entry.State
		}
	}
	judgment, _ := nativeResult(t, binary, root, "release", "check")
	if judgment.Release == nil {
		t.Fatalf("walden release check gave no judgment: %s", judgment.Summary)
	}
	for _, feature := range judgment.Release.Features {
		for _, entry := range feature.Evidence {
			readings[reading{"release check", feature.Feature, entry.TaskID, ""}] = entry.State
		}
	}
	if !trace {
		return readings
	}
	for _, name := range portfolioNames {
		traced, _ := nativeResult(t, binary, root, "trace", name)
		if traced.Trace == nil {
			t.Fatalf("walden trace %s gave no report: %s", name, traced.Summary)
		}
		for _, leaf := range traced.Trace.Leaves {
			readings[reading{"trace", name, leaf.ID, ""}] = leaf.State
		}
		for _, statement := range traced.Trace.Statements {
			for _, proof := range statement.Proofs {
				readings[reading{"trace", name, proof.TaskID, statement.ID + " by step " + strconv.Itoa(proof.Step)}] = proof.State
			}
		}
	}
	return readings
}

// ledgerReaders are the commands whose text is compared between two
// repositories: the judgment and, for a binary that has it, the trace of
// each feature.
func ledgerReaders(trace bool) [][]string {
	readers := [][]string{{"release", "check"}}
	if trace {
		for _, name := range portfolioNames {
			readers = append(readers, []string{"trace", name})
		}
	}
	return readers
}

// printedBy is everything a command printed, with its exit status.
func printedBy(t *testing.T, binary, root string, args ...string) string {
	t.Helper()
	stdout, stderr, code := diagnosticsNativeRun(t, binary, root, args...)
	return "exit " + strconv.Itoa(code) + "\n" + stdout + stderr
}

func TestPortfolioReusesAcrossFeatures(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	out := t.TempDir()
	shared := lineStep(out, "shared")
	root := stalePortfolio(t, binary, out, sharedLeaves(out))
	// The copy that named runs prove: the same tree and the same records.
	named := copyRepo(t, root)

	result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

	// One execution for the six tasks, and the result names it.
	if got := logLines(t, out); !reflect.DeepEqual(got, []string{"shared"}) {
		t.Errorf("the command ran as %v, want once", got)
	}
	requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "zzz=proven")
	if got := result.Verification.ReusedSteps; got != 5 {
		t.Errorf("reused_steps = %d, want 5", got)
	}
	for _, name := range portfolioNames {
		entries := portfolioFeature(t, result, name).Evidence
		if len(entries) != 2 {
			t.Fatalf("%s: %d task entries, want 2", name, len(entries))
		}
		for _, entry := range entries {
			want := []output.ReusedStep{{Step: 1, From: firstShared}}
			if name == firstShared.Feature && entry.TaskID == firstShared.Task {
				want = nil
			}
			if !reflect.DeepEqual(entry.Reused, want) || entry.State != evidence.StateVerified {
				t.Errorf("%s task %s: %s, reused = %v, want verified and %v", name, entry.TaskID, entry.State, entry.Reused, want)
			}
		}
	}

	// The ledgers: each record holds its own step, and the schema is the
	// one that named runs write.
	requireReusedRecords(t, root, shared)
	for _, name := range portfolioNames {
		if version := ledgerFile(t, root, name)["schema_version"]; version != "v1alpha2" {
			t.Errorf("the ledger of %s reads schema %v, want v1alpha2", name, version)
		}
	}

	// The copy: named runs execute every step and write no name.
	forgetLines(t, out)
	for _, name := range portfolioNames {
		diagnosticsNativeJSON(t, binary, named, 0, "verify", name)
	}
	if got := logLines(t, out); len(got) != 6 {
		t.Fatalf("the named runs executed the command %d times, want 6", len(got))
	}
	for _, name := range portfolioNames {
		if data, err := os.ReadFile(evidence.DocumentPath(named, name)); err != nil || strings.Contains(string(data), "reused_from") {
			t.Fatalf("the ledger of %s that a named run wrote names an execution (%v)", name, err)
		}
	}

	// Every command that reads a ledger reads the records of the run as it
	// reads those of the named runs: the same commands, on the same tree,
	// with the same derivation.
	sameReadings := func(when, state string) {
		t.Helper()
		for _, dir := range []string{root, named} {
			readings := ledgerReadings(t, binary, dir, true)
			for read, got := range readings {
				if got != state {
					t.Errorf("%s: %+v reads %s, want %s", when, read, got, state)
				}
			}
			// Six tasks for evidence status and six for the judgment, six
			// leaves and six covering steps in the traces.
			if len(readings) != 24 {
				t.Errorf("%s: %d states read, want 24: %v", when, len(readings), readings)
			}
		}
		for _, args := range ledgerReaders(true) {
			if got, want := printedBy(t, binary, root, args...), printedBy(t, binary, named, args...); got != want {
				t.Errorf("%s: walden %s differs from the copy proven by named runs:\n%s\nwant:\n%s", when, strings.Join(args, " "), got, want)
			}
		}
	}
	sameReadings("after the run", evidence.StateVerified)

	// A record that holds a reused step goes stale as the others do: when
	// the tree it was written for changes.
	for _, dir := range []string{root, named} {
		gitIn(t, dir, "add", "src.txt")
		gitIn(t, dir, "commit", "-qm", "the proven source")
	}
	sameReadings("with the proven tree committed", evidence.StateVerified)
	for _, dir := range []string{root, named} {
		writeFile(t, dir, "src.txt", changedSource+"and another\n")
		gitIn(t, dir, "add", "src.txt")
		gitIn(t, dir, "commit", "-qm", "a change")
	}
	sameReadings("after a committed change", evidence.StateStaleCode)

	// In text mode, on the new tree: a line for each reuse, between the two
	// that frame the proof of its task, and the count in the summary.
	forgetLines(t, out)
	stdout, stderr, code := diagnosticsNativeRun(t, binary, root, "verify")
	if code != 0 || stderr != "" {
		t.Fatalf("walden verify exited %d:\n%s%s", code, stdout, stderr)
	}
	if got := logLines(t, out); !reflect.DeepEqual(got, []string{"shared"}) {
		t.Errorf("in text mode the command ran as %v, want once", got)
	}
	lines := strings.Split(stdout, "\n")
	reuses := 0
	for i, name := range portfolioNames {
		for j, task := range []string{"1.1", "1.2"} {
			if name == firstShared.Feature && task == firstShared.Task {
				continue
			}
			at := "verifying " + name + " (" + strconv.Itoa(i+1) + "/3) task " + task + " (" + strconv.Itoa(j+1) + "/2): "
			line := at + "step 1 reused the execution of aaa task 1.1 step 1"
			found := false
			for k := 1; k+1 < len(lines); k++ {
				if lines[k] == line {
					found = lines[k-1] == at+"starting proof" && strings.HasPrefix(lines[k+1], "  "+name+" task "+task+": execution accepted")
				}
			}
			if !found {
				t.Errorf("standard output lacks %q between the lines that frame its proof", line)
			}
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "reused the execution of") {
			reuses++
		}
	}
	const summary = "verification passed for the portfolio of 3 feature(s): 3 proven, 0 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: 6 re-proven, 0 failed, 0 skipped as verified; steps: 5 reused"
	if reuses != 5 || !strings.Contains(stdout, summary+"\n") {
		t.Errorf("standard output holds %d lines of reuse, want 5 and the summary %q:\n%s", reuses, summary, stdout)
	}
	requireReusedRecords(t, root, shared)

	// A named run afterwards executes its steps and writes no name. The
	// other ledgers keep theirs.
	forgetLines(t, out)
	stdout, stderr, code = diagnosticsNativeRun(t, binary, root, "verify", "zzz", "--all", "--json")
	if code != 0 || stderr != "" || strings.Contains(stdout, "reused") {
		t.Errorf("walden verify zzz --all exited %d and names a reuse:\n%s%s", code, stdout, stderr)
	}
	if got := logLines(t, out); !reflect.DeepEqual(got, []string{"shared", "shared"}) {
		t.Errorf("the named run executed %v, want both steps of its feature", got)
	}
	for _, task := range []string{"1.1", "1.2"} {
		step := ledgerSteps(t, root, "zzz", task)[0]
		if _, timed := step["duration_ms"]; !timed || step["reused_from"] != nil {
			t.Errorf("the named run recorded task %s of zzz as %v, want a duration and no name", task, step)
		}
	}
	for _, name := range []string{"aaa", "ledger-demo"} {
		if step := ledgerSteps(t, root, name, "1.2")[0]; !reflect.DeepEqual(step["reused_from"], wireValue(t, firstShared)) {
			t.Errorf("task 1.2 of %s lost its name: %v", name, step)
		}
	}
}

// waldenStep is a step that leaves the line "nested" and then starts a
// Walden command from where the shell fragment enter leaves it: an empty
// fragment keeps the directory of the step, which is the root of the run.
// The step passes whatever the command answers.
func waldenStep(out, binary, enter string, walden ...string) []string {
	script := `out="$1"; walden="$2"; shift 2; echo nested >> "$out/log"; ` + enter + `"$walden" "$@" >/dev/null 2>&1; true`
	return append([]string{"sh", "-c", script, "sh", out, binary}, walden...)
}

func TestPortfolioReuseAndNestedWalden(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	// The same step in a task of the first feature and in one of the last.
	portfolio := func(t *testing.T, out string, step []string) string {
		t.Helper()
		return portfolioRepo(t, binary, out, map[string][]proofLeaf{
			"aaa": {{done: true, argv: step}, {done: true, argv: lineStep(out, "aaa-2")}},
			"zzz": {{done: true, argv: step}, {done: true, argv: lineStep(out, "zzz-2")}},
		})
	}

	t.Run("walden verify of another feature of the root", func(t *testing.T) {
		out := t.TempDir()
		nest := newNest(t, binary)
		root := portfolio(t, out, nest.command("beta", "verify", "ledger-demo"))

		result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

		// The step runs in both tasks: the second run finds the feature
		// that the first one proved.
		nest.expectRuns(t, "beta 0", "beta 0")
		if got, want := logLines(t, out), []string{"ledger-demo-1", "ledger-demo-2", "aaa-2", "zzz-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the steps ran as %v, want %v", got, want)
		}
		if printed := nest.printed(t, "stdout", "beta", 0); !strings.Contains(printed, "nothing to verify for ledger-demo") {
			t.Errorf("the second nested run printed:\n%s\nwant nothing to verify for ledger-demo", printed)
		}
		requireOutcomes(t, result, "aaa=proven", "ledger-demo=nothing-to-verify", "zzz=proven")
		if got := result.Verification.ReusedSteps; got != 0 {
			t.Errorf("reused_steps = %d, want 0", got)
		}
	})

	t.Run("walden release check on the root", func(t *testing.T) {
		out := t.TempDir()
		root := portfolio(t, out, waldenStep(out, binary, "", "release", "check"))

		result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

		ran := 0
		for _, line := range logLines(t, out) {
			if line == "nested" {
				ran++
			}
		}
		if ran != 2 {
			t.Errorf("the step ran %d times, want 2", ran)
		}
		requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "zzz=proven")
		if got := result.Verification.ReusedSteps; got != 0 {
			t.Errorf("reused_steps = %d, want 0", got)
		}
	})

	t.Run("walden validate in another root", func(t *testing.T) {
		out := t.TempDir()
		// The command runs in a directory that the step makes and removes.
		root := portfolio(t, out, waldenStep(out, binary, `d=$(mktemp -d) && cd "$d" && `, "validate"))

		result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

		// A Walden command elsewhere does not read what the run changes:
		// the execution is lent.
		if got, want := logLines(t, out), []string{"nested", "aaa-2", "ledger-demo-1", "ledger-demo-2", "zzz-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the steps ran as %v, want %v", got, want)
		}
		requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "zzz=proven")
		if got := result.Verification.ReusedSteps; got != 1 {
			t.Errorf("reused_steps = %d, want 1", got)
		}
		for _, entry := range portfolioFeature(t, result, "zzz").Evidence {
			want := []output.ReusedStep(nil)
			if entry.TaskID == "1.1" {
				want = []output.ReusedStep{{Step: 1, From: firstShared}}
			}
			if !reflect.DeepEqual(entry.Reused, want) {
				t.Errorf("zzz task %s: reused = %v, want %v", entry.TaskID, entry.Reused, want)
			}
		}
	})
}

func TestPortfolioContaminationBeforeReuse(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	const contaminated = "; the run is contaminated and started no further proof: a new run is needed"

	// The tree changes before the first task of ledger-demo, the fifth
	// status call of a run that captures the tree before every task. What
	// the run answers does not depend on whether the steps of that task
	// would execute or reuse.
	answers := map[bool][]string{}
	for _, sharing := range []bool{true, false} {
		label := map[bool]string{true: "steps that would reuse", false: "steps of their own"}[sharing]
		t.Run(label, func(t *testing.T) {
			out := t.TempDir()
			first := []proofLeaf{{done: true, argv: lineStep(out, "aaa-1")}, {done: true, argv: lineStep(out, "aaa-2")}}
			steps := map[string][]proofLeaf{"aaa": first}
			if sharing {
				steps["ledger-demo"] = first
			}
			root := stalePortfolio(t, binary, out, steps)
			before := ledgersOf(t, root)
			remove := gitAhead(t, atStatusCall(t, 5, filepath.Join(root, "src.txt")))
			result := diagnosticsNativeJSON(t, binary, root, 1, "verify")
			remove()

			// Only the two steps of the first feature run.
			if got, want := logLines(t, out), []string{"aaa-1", "aaa-2"}; !reflect.DeepEqual(got, want) {
				t.Errorf("the steps ran as %v, want %v", got, want)
			}
			requireOutcomes(t, result, "aaa=proven", "ledger-demo=not-run", "zzz=not-run")
			requireContamination(t, result,
				output.VerificationContamination{Feature: "ledger-demo", Task: "1.1", Cause: "tree-changed-before-proof", Paths: []string{"src.txt"}},
				"the working tree changed before the proof of task 1.1 of ledger-demo: src.txt"+contaminated)
			if demo := portfolioFeature(t, result, "ledger-demo"); len(demo.Evidence) != 0 || !reflect.DeepEqual(demo.NotRun, []string{"1.1", "1.2"}) {
				t.Errorf("ledger-demo: %d task entr(ies) and %v not run, want both tasks not run", len(demo.Evidence), demo.NotRun)
			}
			if got := result.Verification.ReusedSteps; got != 0 {
				t.Errorf("reused_steps = %d, want 0", got)
			}
			// The first feature is saved, and the later ledgers are as they
			// were.
			after := ledgersOf(t, root)
			if after["aaa"] == before["aaa"] {
				t.Errorf("the ledger of the feature proven before the change was not saved")
			}
			for _, name := range []string{"ledger-demo", "zzz"} {
				if after[name] != before[name] {
					t.Errorf("the ledger of %s changed:\n%s\n---\n%s", name, before[name], after[name])
				}
			}
			answer := []string{result.Summary, result.NextAction, strings.Join(result.Warnings, "\n")}
			for _, feature := range result.Verification.Features {
				answer = append(answer, feature.Feature+"="+feature.Outcome+" not run "+strings.Join(feature.NotRun, ","))
			}
			answers[sharing] = answer
		})
	}
	if reused, own := answers[true], answers[false]; len(reused) == 0 || !reflect.DeepEqual(reused, own) {
		t.Errorf("the run answers %q before steps that would reuse and %q before steps of their own", reused, own)
	}
}
