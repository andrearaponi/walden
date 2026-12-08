package e2e

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/spec"
)

// nestScript is a step or a probe that makes Walden start Walden:
//
//	sh nest.sh <directory> <walden> <name> [<arguments of the Walden command>]
//
// It leaves in the directory one line for each of its runs, the chain it was
// handed and what the command it started printed. With NEST_OFF set, or
// without a command, it starts nothing and exits 0.
//
// It never recurses without end. It counts its depth in NEST_DEPTH and at
// depth three it exits with status 9 before it starts anything, so a binary
// that does not refuse the nest fails its test after three nested commands.
// The guard is not scaffolding: it is what a later regression of the refusal
// meets, in place of the machine.
const nestScript = `#!/bin/sh
out="$1"
walden="$2"
name="$3"
shift 3
depth="${NEST_DEPTH:-0}"
if [ "$depth" -ge 3 ]; then
    echo "$name $depth" >> "$out/guard"
    exit 9
fi
echo "$name $depth" >> "$out/runs"
printf '%s\n' "${WALDEN_PROOF_CHAIN:-}" > "$out/chain.$name.$depth"
if [ -n "${NEST_OFF:-}" ] || [ "$#" -eq 0 ]; then
    exit 0
fi
NEST_DEPTH=$((depth + 1))
export NEST_DEPTH
"$walden" "$@" > "$out/stdout.$name.$depth" 2> "$out/stderr.$name.$depth"
status=$?
cat "$out/stdout.$name.$depth"
cat "$out/stderr.$name.$depth" >&2
exit "$status"
`

// nest is the script and the directory where it leaves what it saw, both
// outside every repository.
type nest struct{ binary, out, script string }

func newNest(t *testing.T, binary string) nest {
	t.Helper()
	out := t.TempDir()
	writeFile(t, out, "nest.sh", nestScript)
	return nest{binary: binary, out: out, script: filepath.Join(out, "nest.sh")}
}

// command is the argument vector of a step or of a probe: the script under a
// name, then the Walden command it starts. Without one it starts nothing.
func (n nest) command(name string, walden ...string) []string {
	return append([]string{"sh", n.script, n.out, n.binary, name}, walden...)
}

func (n nest) lines(t *testing.T, file string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(n.out, file))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// expectRuns fails unless the script ran exactly these times, in this order,
// each as "<name> <depth>", and never reached the depth at which it gives up.
func (n nest) expectRuns(t *testing.T, want ...string) {
	t.Helper()
	if gaveUp := n.lines(t, "guard"); gaveUp != nil {
		t.Errorf("the nest went on to the depth where the script gives up: %v", gaveUp)
	}
	if got := n.lines(t, "runs"); !reflect.DeepEqual(got, want) {
		t.Errorf("the script ran as %v, want %v", got, want)
	}
}

// chain is the chain a run of the script was handed.
func (n nest) chain(t *testing.T, name string, depth int) proofchain.Chain {
	t.Helper()
	lines := n.lines(t, "chain."+name+"."+strconv.Itoa(depth))
	if len(lines) != 1 {
		t.Errorf("run %s at depth %d left %d chain line(s), want one", name, depth, len(lines))
		return nil
	}
	chain, err := proofchain.Parse(lines[0])
	if err != nil {
		t.Errorf("run %s at depth %d was handed a value that is not a chain: %v", name, depth, err)
	}
	return chain
}

// printed is what the Walden command started by a run of the script printed
// on the named stream, stdout or stderr.
func (n nest) printed(t *testing.T, stream, name string, depth int) string {
	t.Helper()
	return strings.Join(n.lines(t, stream+"."+name+"."+strconv.Itoa(depth)), "\n")
}

// forget removes what the script left, so that the next command is read alone.
func (n nest) forget(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(n.out)
	if err != nil {
		t.Fatalf("read the directory of the nest: %v", err)
	}
	for _, entry := range entries {
		if entry.Name() == "nest.sh" {
			continue
		}
		if err := os.Remove(filepath.Join(n.out, entry.Name())); err != nil {
			t.Fatalf("forget %s: %v", entry.Name(), err)
		}
	}
}

// outsideAChain gives a test what it must not inherit. The suite may itself
// run inside a proof, so every command the test starts begins from no chain
// and from depth zero; and the repositories it makes read no git
// configuration but their own.
func outsideAChain(t *testing.T) {
	t.Helper()
	t.Setenv(proofchain.EnvVar, "")
	t.Setenv("NEST_DEPTH", "")
	t.Setenv("NEST_OFF", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// proofLeaf is one leaf task of a plan a test writes: its box, the one step
// of its proof, the timeout of the step, when it declares one, and whether
// the plan declares the proof as a delivery proof.
type proofLeaf struct {
	done     bool
	argv     []string
	timeout  string
	delivery bool
}

// writeProofPlan replaces the plan of a feature that holds the documents of
// ledger-demo, one step for each leaf, and approves it with the native binary.
func writeProofPlan(t *testing.T, binary, root, name string, leaves ...proofLeaf) {
	t.Helper()
	feature, err := spec.LoadFeature(root, name)
	if err != nil {
		t.Fatal(err)
	}
	parent := "x"
	for _, leaf := range leaves {
		if !leaf.done {
			parent = " "
		}
	}
	var body strings.Builder
	body.WriteString("# Implementation Plan\n\n- [" + parent + "] 1. Markers\n")
	for i, leaf := range leaves {
		box, criterion := " ", "R1.AC1"
		if leaf.done {
			box = "x"
		}
		if i > 0 {
			criterion = "R1.AC2"
		}
		argv, err := json.Marshal(leaf.argv)
		if err != nil {
			t.Fatal(err)
		}
		proof := ""
		if leaf.delivery {
			proof = "    - Proof: delivery\n"
		}
		body.WriteString("  - [" + box + "] 1." + strconv.Itoa(i+1) + " Step\n    - Requirements: `" + criterion + "`\n    - Design: Overview\n" + proof + "    - Verification:\n      - command: " + string(argv) + "\n")
		if leaf.timeout != "" {
			body.WriteString("        timeout: " + leaf.timeout + "\n")
		}
		body.WriteString("        covers: [\"" + criterion + "\"]\n")
	}
	feature.Tasks.Body = body.String()
	if err := spec.SaveDocument(feature.Tasks); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"reconcile", name}, {"review", "open", name, "--phase", "tasks"}, {"review", "approve", name, "--phase", "tasks"},
	} {
		diagnosticsNativeJSON(t, binary, root, 0, args...)
	}
}

// planBox is the box of a task in the plan: "x" or " ".
func planBox(t *testing.T, root, feature, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".walden/specs", feature, "tasks.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		for _, box := range []string{"x", " "} {
			if strings.HasPrefix(line, "- ["+box+"] "+id+" ") {
				return box
			}
		}
	}
	t.Fatalf("the plan of %s holds no task %s", feature, id)
	return ""
}

// outcomeOf is the entry of a task in the result of a verify run.
func outcomeOf(t *testing.T, result output.Result, id string) output.EvidenceStatus {
	t.Helper()
	for _, entry := range result.Evidence {
		if entry.TaskID == id {
			return entry
		}
	}
	t.Fatalf("the result holds no entry for task %s: %+v", id, result.Evidence)
	return output.EvidenceStatus{}
}

// recordOf is the record of a task in the ledger of a feature.
func recordOf(t *testing.T, root, feature, id string) evidence.Record {
	t.Helper()
	ledger, err := evidence.Load(root, feature)
	if err != nil {
		t.Fatal(err)
	}
	record, found := ledger.Tasks[id]
	if !found {
		t.Fatalf("the ledger of %s holds no record of task %s", feature, id)
	}
	return record
}

// taskRefusal is the whole error of a command refused because a task of the
// chain it started from is the one it would prove again.
func taskRefusal(feature, task string, chain proofchain.Chain) string {
	return "task " + task + " of " + feature + " is running its proof above this command, which would run that proof again: refused, nothing was run. " +
		"Running above this command, outermost first: " + chain.String() +
		". In the plan, remove the step or narrow it to walden verify " + feature + " --task <another task>"
}

var (
	markerA = []string{"sh", "-c", "grep -q MARKER-A src.txt"}
	markerB = []string{"sh", "-c", "grep -q MARKER-B src.txt"}
)

func TestProofInsideItselfIsRefused(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)

	t.Run("a step that verifies its own feature", func(t *testing.T) {
		root := fixtureRepo(t)
		nest := newNest(t, binary)
		// The plan of the report: the last step verifies the feature it is in.
		writeProofPlan(t, binary, root, "ledger-demo",
			proofLeaf{argv: markerA},
			proofLeaf{argv: nest.command("own", "verify", "ledger-demo")})
		diagnosticsNativeJSON(t, binary, root, 0, "task", "complete", "ledger-demo", "1.1")

		own := proofchain.Chain{{Root: proofchain.Root(root), Feature: "ledger-demo", Task: "1.2"}}
		refusal := taskRefusal("ledger-demo", "1.2", own)
		// refused reads one run of the step: it was handed its own proof, the
		// command it started was refused and started no step, and the task
		// fails as on any step that exits with an unexpected code.
		refused := func(state, failure string) {
			t.Helper()
			nest.expectRuns(t, "own 0")
			if got := nest.chain(t, "own", 0); !reflect.DeepEqual(got, own) {
				t.Errorf("%s: the step was handed %v, want %v", state, got, own)
			}
			if got := nest.printed(t, "stderr", "own", 0); got != refusal {
				t.Errorf("%s: the nested command printed on standard error\n  %s\nwant\n  %s", state, got, refusal)
			}
			if got := nest.printed(t, "stdout", "own", 0); got != "" {
				t.Errorf("%s: the refused command printed %q", state, got)
			}
			if !strings.HasPrefix(failure, `verification failed for task "1.2": command `) ||
				!strings.Contains(failure, "exited with code 1 (expected 0)") || !strings.HasSuffix(failure, ": "+refusal) {
				t.Errorf("%s: the failure of the task is\n  %s\nwant an unexpected exit code 1 that ends with\n  %s", state, failure, refusal)
			}
			nest.forget(t)
		}

		// While the task is being completed. A binary without the refusal
		// passes here: the task is not completed yet and the nested run does
		// not select it.
		result := diagnosticsNativeJSON(t, binary, root, 1, "task", "complete", "ledger-demo", "1.2")
		refused("being completed", result.Summary)
		if box := planBox(t, root, "ledger-demo", "1.2"); box != " " {
			t.Errorf("the refused task has the box [%s]", box)
		}

		// The task is completed with the launch switched off by a variable:
		// the step, and so the proof that is recorded, is the same.
		t.Setenv("NEST_OFF", "1")
		diagnosticsNativeJSON(t, binary, root, 0, "task", "complete", "ledger-demo", "1.2")
		t.Setenv("NEST_OFF", "")
		nest.forget(t)
		if box := planBox(t, root, "ledger-demo", "1.2"); box != "x" {
			t.Fatalf("the task was not completed: box [%s]", box)
		}

		// When the task is proven again: one line of code changes, and the
		// first verify selects both tasks. A binary without the refusal
		// recurses here until the script gives up.
		writeFile(t, root, "src.txt", "MARKER-A\nMARKER-B\none more line\n")
		result = diagnosticsNativeJSON(t, binary, root, 1, "verify", "ledger-demo")
		outcome := outcomeOf(t, result, "1.2")
		if outcome.Passed == nil || *outcome.Passed {
			t.Errorf("proven again: task 1.2 did not fail: %+v", outcome)
		}
		refused("proven again", outcome.Failure)
		// The failure of one proof lets the other run, as on any failure.
		if other := outcomeOf(t, result, "1.1"); other.Passed == nil || !*other.Passed {
			t.Errorf("proven again: task 1.1 did not pass: %+v", other)
		}
	})

	t.Run("a cycle through two features", func(t *testing.T) {
		root := fixtureRepo(t)
		diagnosticsCopyFeature(t, root, "second-demo")
		nest := newNest(t, binary)
		// A proof of the first feature verifies the second, and a proof of
		// the second verifies the first.
		writeProofPlan(t, binary, root, "ledger-demo",
			proofLeaf{done: true, argv: nest.command("first", "verify", "second-demo", "--all")},
			proofLeaf{done: true, argv: markerB})
		writeProofPlan(t, binary, root, "second-demo",
			proofLeaf{done: true, argv: nest.command("second", "verify", "ledger-demo", "--all")},
			proofLeaf{done: true, argv: markerB})

		result := diagnosticsNativeJSON(t, binary, root, 1, "verify", "ledger-demo", "--all")

		// The first command runs the step of the first feature, the second
		// the step of the second, and the third command is refused: the step
		// of the first feature does not run a second time.
		nest.expectRuns(t, "first 0", "second 1")
		first := proofchain.Entry{Root: proofchain.Root(root), Feature: "ledger-demo", Task: "1.1"}
		second := proofchain.Entry{Root: proofchain.Root(root), Feature: "second-demo", Task: "1.1"}
		if got, want := nest.chain(t, "first", 0), (proofchain.Chain{first}); !reflect.DeepEqual(got, want) {
			t.Errorf("the step of the first feature was handed %v, want %v", got, want)
		}
		if got, want := nest.chain(t, "second", 1), (proofchain.Chain{first, second}); !reflect.DeepEqual(got, want) {
			t.Errorf("the step of the second feature was handed %v, want %v", got, want)
		}
		refusal := taskRefusal("ledger-demo", "1.1", proofchain.Chain{first, second})
		if got := nest.printed(t, "stderr", "second", 1); got != refusal {
			t.Errorf("the third command printed on standard error\n  %s\nwant\n  %s", got, refusal)
		}
		// Each command above the refusal goes on with its other proof.
		if outcome := outcomeOf(t, result, "1.1"); outcome.Passed == nil || *outcome.Passed || !strings.Contains(outcome.Failure, "exited with code 1 (expected 0)") {
			t.Errorf("task 1.1 of the first feature did not fail on its exit code: %+v", outcome)
		}
		if outcome := outcomeOf(t, result, "1.2"); outcome.Passed == nil || !*outcome.Passed {
			t.Errorf("task 1.2 of the first feature did not pass: %+v", outcome)
		}
		if record := recordOf(t, root, "second-demo", "1.2"); record.Result != evidence.ResultPassed {
			t.Errorf("task 1.2 of the second feature is recorded as %q", record.Result)
		}
	})

	t.Run("a probe that starts evidence status", func(t *testing.T) {
		// The two tasks of ledger-demo are completed before the probe exists.
		root := fixtureRepo(t)
		diagnosticsCopyFeature(t, root, "pending-demo")
		writeProofPlan(t, binary, root, "pending-demo", proofLeaf{argv: markerA}, proofLeaf{argv: markerB})
		nest := newNest(t, binary)
		declared, err := json.Marshal(nest.command("probe", "evidence", "status", "ledger-demo"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, root, ".walden/environment.md", "# Probes\n- nested: "+string(declared)+"\n")

		// The value a probe that exits non-zero has today.
		const value = "probe failed: exit 1"
		own := proofchain.Chain{{Root: proofchain.Root(root), Probe: "nested"}}
		refusal := `environment probe "nested" of this repository started this command, which would run the probe again: refused, nothing was run. ` +
			"Running above this command, outermost first: " + own.String() + ". Remove the Walden command from the probe in .walden/environment.md"
		// ranOnce reads the runs of the probe under one command: one, handed
		// its own entry, and the command it started was refused.
		ranOnce := func(command string) {
			t.Helper()
			nest.expectRuns(t, "probe 0")
			if got := nest.chain(t, "probe", 0); !reflect.DeepEqual(got, own) {
				t.Errorf("%s: the probe was handed %v, want %v", command, got, own)
			}
			if got := nest.printed(t, "stderr", "probe", 0); got != refusal {
				t.Errorf("%s: the nested command printed on standard error\n  %s\nwant\n  %s", command, got, refusal)
			}
			nest.forget(t)
		}

		// evidence status: the value shows as the current one of a drift.
		result := diagnosticsNativeJSON(t, binary, root, 0, "evidence", "status", "ledger-demo")
		ranOnce("evidence status")
		for _, id := range []string{"1.1", "1.2"} {
			want := []output.ProfileDriftEntry{{Key: "nested", Recorded: "", Current: value}}
			if got := outcomeOf(t, result, id).ProfileDrift; !reflect.DeepEqual(got, want) {
				t.Errorf("evidence status: task %s drifts as %+v, want %+v", id, got, want)
			}
		}

		// verify: both proofs pass, and their records hold the value.
		result = diagnosticsNativeJSON(t, binary, root, 0, "verify", "ledger-demo", "--all")
		ranOnce("verify")
		for _, id := range []string{"1.1", "1.2"} {
			if outcome := outcomeOf(t, result, id); outcome.Passed == nil || !*outcome.Passed {
				t.Errorf("verify: task %s did not pass: %+v", id, outcome)
			}
			if record := recordOf(t, root, "ledger-demo", id); record.Result != evidence.ResultPassed || record.Profile["nested"] != value {
				t.Errorf("verify: the record of task %s is %q with the probe as %q", id, record.Result, record.Profile["nested"])
			}
		}

		// task complete: the task is completed, and its record holds the value.
		diagnosticsNativeJSON(t, binary, root, 0, "task", "complete", "pending-demo", "1.1")
		ranOnce("task complete")
		if box := planBox(t, root, "pending-demo", "1.1"); box != "x" {
			t.Errorf("task complete: the box is [%s]", box)
		}
		if record := recordOf(t, root, "pending-demo", "1.1"); record.Result != evidence.ResultPassed || record.Profile["nested"] != value {
			t.Errorf("task complete: the record is %q with the probe as %q", record.Result, record.Profile["nested"])
		}
	})
}

func TestProofOfAnotherFeatureRuns(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)

	for _, tc := range []struct {
		name    string
		nested  []string
		printed string
		records int
	}{
		{"verify", []string{"verify", "inner-demo", "--all"}, "verification passed for inner-demo: 2 task(s) re-proven", 2},
		{"verify --check", []string{"verify", "inner-demo", "--all", "--check"}, "(check mode: nothing persisted)", 0},
	} {
		t.Run("a proof that runs "+tc.name+" on another feature", func(t *testing.T) {
			root := fixtureRepo(t)
			diagnosticsCopyFeature(t, root, "inner-demo")
			nest := newNest(t, binary)
			writeProofPlan(t, binary, root, "inner-demo", proofLeaf{done: true, argv: markerA}, proofLeaf{done: true, argv: markerB})
			writeProofPlan(t, binary, root, "ledger-demo",
				proofLeaf{done: true, argv: nest.command("outer", tc.nested...)},
				proofLeaf{done: true, argv: markerB})

			result := diagnosticsNativeJSON(t, binary, root, 0, "verify", "ledger-demo", "--all")

			for _, id := range []string{"1.1", "1.2"} {
				if outcome := outcomeOf(t, result, id); outcome.Passed == nil || !*outcome.Passed {
					t.Errorf("task %s did not pass: %+v", id, outcome)
				}
			}
			nest.expectRuns(t, "outer 0")
			want := proofchain.Chain{{Root: proofchain.Root(root), Feature: "ledger-demo", Task: "1.1"}}
			if got := nest.chain(t, "outer", 0); !reflect.DeepEqual(got, want) {
				t.Errorf("the step was handed %v, want %v", got, want)
			}
			// The nested command went on to its own result, and kept or
			// did not keep its records as the same command does directly.
			if got := nest.printed(t, "stdout", "outer", 0); !strings.Contains(got, "verification passed for inner-demo") || !strings.Contains(got, tc.printed) {
				t.Errorf("the nested command printed\n  %s\nwant a verification passed for inner-demo with %q", got, tc.printed)
			}
			ledger, err := evidence.Load(root, "inner-demo")
			if err != nil {
				t.Fatal(err)
			}
			if len(ledger.Tasks) != tc.records {
				t.Errorf("the nested command left %d record(s), want %d", len(ledger.Tasks), tc.records)
			}
		})
	}

	t.Run("a step narrowed to another task of its own feature", func(t *testing.T) {
		root := fixtureRepo(t)
		nest := newNest(t, binary)
		// The plan the refusal asks for: the step names another task.
		writeProofPlan(t, binary, root, "ledger-demo",
			proofLeaf{done: true, argv: markerA},
			proofLeaf{argv: nest.command("narrowed", "verify", "ledger-demo", "--task", "1.1")})
		want := proofchain.Chain{{Root: proofchain.Root(root), Feature: "ledger-demo", Task: "1.2"}}
		ran := func(state string) {
			t.Helper()
			nest.expectRuns(t, "narrowed 0")
			if got := nest.chain(t, "narrowed", 0); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: the step was handed %v, want %v", state, got, want)
			}
			if got := nest.printed(t, "stdout", "narrowed", 0); !strings.Contains(got, "verification passed for task 1.1 of ledger-demo") {
				t.Errorf("%s: the nested command printed\n  %s\nwant a verification passed for task 1.1", state, got)
			}
			nest.forget(t)
		}

		diagnosticsNativeJSON(t, binary, root, 0, "task", "complete", "ledger-demo", "1.2")
		ran("being completed")
		if box := planBox(t, root, "ledger-demo", "1.2"); box != "x" {
			t.Errorf("the task was not completed: box [%s]", box)
		}

		result := diagnosticsNativeJSON(t, binary, root, 0, "verify", "ledger-demo", "--all")
		ran("proven again")
		if outcome := outcomeOf(t, result, "1.2"); outcome.Passed == nil || !*outcome.Passed {
			t.Errorf("proven again: task 1.2 did not pass: %+v", outcome)
		}
	})

	t.Run("three commands deep", func(t *testing.T) {
		root := fixtureRepo(t)
		diagnosticsCopyFeature(t, root, "middle-demo")
		diagnosticsCopyFeature(t, root, "inner-demo")
		nest := newNest(t, binary)
		writeProofPlan(t, binary, root, "inner-demo",
			proofLeaf{done: true, argv: nest.command("inner")},
			proofLeaf{done: true, argv: markerB})
		writeProofPlan(t, binary, root, "middle-demo",
			proofLeaf{done: true, argv: nest.command("middle", "verify", "inner-demo", "--all")},
			proofLeaf{done: true, argv: markerB})
		writeProofPlan(t, binary, root, "ledger-demo",
			proofLeaf{done: true, argv: nest.command("outer", "verify", "middle-demo", "--all")},
			proofLeaf{done: true, argv: markerB})

		diagnosticsNativeJSON(t, binary, root, 0, "verify", "ledger-demo", "--all")

		nest.expectRuns(t, "outer 0", "middle 1", "inner 2")
		// Each step is handed the proofs running above it, outermost first,
		// and its own last.
		var want proofchain.Chain
		for depth, name := range []string{"outer", "middle", "inner"} {
			feature := map[string]string{"outer": "ledger-demo", "middle": "middle-demo", "inner": "inner-demo"}[name]
			want = append(want, proofchain.Entry{Root: proofchain.Root(root), Feature: feature, Task: "1.1"})
			if got := nest.chain(t, name, depth); !reflect.DeepEqual(got, want) {
				t.Errorf("the step %d command(s) deep was handed\n  %v\nwant\n  %v", depth+1, got, want)
			}
		}
	})
}
