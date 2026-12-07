package e2e

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/proofchain"
)

// portfolioNames are the features of portfolioRepo, in name order.
var portfolioNames = []string{"aaa", "ledger-demo", "zzz"}

// portfolioRepo is the repository of fixtureRepo with two more features, aaa
// and zzz, that hold the documents of ledger-demo. Each of the three gets the
// leaves given for it, or else two leaves written as done whose steps leave
// their line. A leaf written as done holds no record of its plan, so a run
// selects it.
func portfolioRepo(t *testing.T, binary, out string, steps map[string][]proofLeaf) string {
	t.Helper()
	root := fixtureRepo(t)
	for _, name := range []string{"aaa", "zzz"} {
		diagnosticsCopyFeature(t, root, name)
	}
	for _, name := range portfolioNames {
		leaves, declared := steps[name]
		if !declared {
			leaves = []proofLeaf{{done: true, argv: lineStep(out, name+"-1")}, {done: true, argv: lineStep(out, name+"-2")}}
		}
		writeProofPlan(t, binary, root, name, leaves...)
	}
	return root
}

// changedSource is src.txt as the run under test finds it in a stale
// portfolio.
const changedSource = "MARKER-A\nMARKER-B\none more line\n"

// stalePortfolio is portfolioRepo with src.txt committed and every record
// stale-code: each task was proven once by a named run, and then the tracked
// file changed.
func stalePortfolio(t *testing.T, binary, out string, steps map[string][]proofLeaf) string {
	t.Helper()
	root := portfolioRepo(t, binary, out, steps)
	gitIn(t, root, "add", "src.txt")
	gitIn(t, root, "commit", "-qm", "the source")
	for _, name := range portfolioNames {
		diagnosticsNativeJSON(t, binary, root, 0, "verify", name)
	}
	writeFile(t, root, "src.txt", changedSource)
	for _, name := range portfolioNames {
		for id, entry := range statesOf(t, binary, root, name) {
			if entry.State != evidence.StateStaleCode {
				t.Fatalf("%s %s is %s before the run, want stale-code", name, id, entry.State)
			}
		}
	}
	forgetLines(t, out)
	return root
}

// lineStep is a step that appends its line to the log, outside the
// repository, and leaves the chain it was handed in a file named after the
// line.
func lineStep(out, line string) []string {
	return []string{"sh", "-c", `echo "$1" >> "$2/log"; printf '%s' "${WALDEN_PROOF_CHAIN:-}" > "$2/chain.$1"`, "sh", line, out}
}

// logLines are the lines the steps left, in the order they ran.
func logLines(t *testing.T, out string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "log"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the log of the steps: %v", err)
	}
	return strings.Fields(string(data))
}

// forgetLines removes the log of the steps, so that the next command is read
// alone.
func forgetLines(t *testing.T, out string) {
	t.Helper()
	if err := os.Remove(filepath.Join(out, "log")); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("forget the log of the steps: %v", err)
	}
}

// statesOf are the entries of walden evidence status for a feature, by task.
func statesOf(t *testing.T, binary, root, feature string) map[string]output.EvidenceStatus {
	t.Helper()
	result, _ := nativeResult(t, binary, root, "evidence", "status", feature)
	entries := map[string]output.EvidenceStatus{}
	for _, entry := range result.Evidence {
		entries[entry.TaskID] = entry
	}
	return entries
}

// requireStates fails the test unless walden evidence status reads the tasks
// of a feature, 1.1 and on, in the states given and reads no other task.
func requireStates(t *testing.T, binary, root, feature string, want ...string) {
	t.Helper()
	entries := statesOf(t, binary, root, feature)
	got := []string{}
	for i := range want {
		got = append(got, entries["1."+strconv.Itoa(i+1)].State)
	}
	if len(entries) != len(want) || !reflect.DeepEqual(got, want) {
		t.Errorf("%s: evidence status reads its %d task(s) as %v, want %v", feature, len(entries), got, want)
	}
}

// portfolioFeature reads a feature of the result of a portfolio run. It
// fails the test when the result holds no such object or not the feature.
func portfolioFeature(t *testing.T, result output.Result, name string) output.VerificationFeature {
	t.Helper()
	if result.Verification == nil {
		t.Fatalf("the result holds no verification: %s", result.Summary)
	}
	for _, feature := range result.Verification.Features {
		if feature.Feature == name {
			return feature
		}
	}
	t.Fatalf("the result holds no feature %s: %+v", name, result.Verification.Features)
	return output.VerificationFeature{}
}

// requireOutcomes fails the test unless the result of a portfolio run lists
// these features, each as name=outcome, in this order.
func requireOutcomes(t *testing.T, result output.Result, want ...string) {
	t.Helper()
	if result.Verification == nil {
		t.Fatalf("the result holds no verification: %s", result.Summary)
	}
	got := []string{}
	for _, feature := range result.Verification.Features {
		got = append(got, feature.Feature+"="+feature.Outcome)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("features = %v, want %v (%s)", got, want, result.Summary)
	}
}

// wireEntries are task entries as the wire holds them, without the duration
// of a current attempt, which only a portfolio run measures.
func wireEntries(t *testing.T, entries []output.EvidenceStatus) []map[string]any {
	t.Helper()
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("encode the task entries: %v", err)
	}
	var wire []map[string]any
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatalf("decode the task entries: %v", err)
	}
	for _, entry := range wire {
		delete(entry, "elapsed_ms")
	}
	return wire
}

// maskedLedger is the ledger of a feature without what two executions of the
// same proofs cannot share: the time of each record and the measured
// durations of its steps. Nothing else is masked. A feature without a ledger
// reads empty.
func maskedLedger(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(evidence.DocumentPath(root, name))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatalf("read the ledger of %s: %v", name, err)
	}
	var ledger map[string]any
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatalf("decode the ledger of %s: %v", name, err)
	}
	var mask func(value any)
	mask = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			for key, inner := range typed {
				if key == "verified_at" || key == "duration_ms" {
					typed[key] = "masked"
					continue
				}
				mask(inner)
			}
		case []any:
			for _, inner := range typed {
				mask(inner)
			}
		}
	}
	mask(ledger)
	masked, err := json.MarshalIndent(ledger, "", " ")
	if err != nil {
		t.Fatalf("encode the ledger of %s: %v", name, err)
	}
	return string(masked)
}

// copyRepo copies a repository, with its database and its .walden, to a new
// directory.
func copyRepo(t *testing.T, root string) string {
	t.Helper()
	copyOf := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(copyOf, os.DirFS(root)); err != nil {
		t.Fatalf("copy the repository: %v", err)
	}
	return copyOf
}

// gitAhead puts a git ahead on PATH for every command the test starts from
// here on. The body is a shell script that runs in place of each git
// process, with the arguments of the call: "$real" is the git it stands for.
// The function it returns takes the wrapper off PATH again.
func gitAhead(t *testing.T, body string) (remove func()) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available")
	}
	wrappers := t.TempDir()
	writeFile(t, wrappers, "git", "#!/bin/sh\nreal=\""+real+"\"\n"+body+"\n")
	if err := os.Chmod(filepath.Join(wrappers, "git"), 0o755); err != nil {
		t.Fatalf("make the git wrapper executable: %v", err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", wrappers+string(os.PathListSeparator)+path)
	return func() { t.Setenv("PATH", path) }
}

// countedGit puts ahead on PATH a git that adds a line with its arguments
// to a file for every call and then runs the real one. It returns the file.
func countedGit(t *testing.T) string {
	t.Helper()
	calls := filepath.Join(t.TempDir(), "git.calls")
	gitAhead(t, `echo "$*" >> "`+calls+`"`+"\n"+`exec "$real" "$@"`)
	return calls
}

// probeDeclaration declares the probe marker: it leaves a line in a file
// outside the repository each time it runs, and its value is the number of
// the lines the file then holds.
func probeDeclaration(t *testing.T, root, runs string) {
	t.Helper()
	probe, err := json.Marshal([]string{"sh", "-c", `echo ran >> "$1"; wc -l < "$1" | tr -d ' '`, "sh", runs})
	if err != nil {
		t.Fatalf("encode the probe: %v", err)
	}
	writeFile(t, root, ".walden/environment.md", "# Probes\n- marker: "+string(probe)+"\n")
}

// forgetRuns removes the file where the probe leaves its lines.
func forgetRuns(t *testing.T, runs string) {
	t.Helper()
	if err := os.Remove(runs); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("forget the runs of the probe: %v", err)
	}
}

// countLines counts the lines of a file. A file that does not exist holds
// none.
func countLines(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.Count(string(data), "\n")
}

func TestPortfolioRunFromOutside(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	out := t.TempDir()
	// Every record is stale-code, and the root declares a probe.
	root := stalePortfolio(t, binary, out, nil)
	probeRuns := filepath.Join(out, "probe")
	probeDeclaration(t, root, probeRuns)
	copyOf := copyRepo(t, root)

	result := diagnosticsNativeJSON(t, binary, root, 0, "verify")

	// The features in name order, and the tasks of each in plan order.
	want := []string{"aaa-1", "aaa-2", "ledger-demo-1", "ledger-demo-2", "zzz-1", "zzz-2"}
	if got := logLines(t, out); !reflect.DeepEqual(got, want) {
		t.Fatalf("the proofs ran as %v, want %v", got, want)
	}
	requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "zzz=proven")
	if result.Scope == nil || result.Scope.Kind != "portfolio" || !reflect.DeepEqual(result.Scope.Features, portfolioNames) {
		t.Errorf("scope = %+v, want the portfolio of %v", result.Scope, portfolioNames)
	}
	// One execution of the probe for the three features.
	if runs := countLines(t, probeRuns); runs != 1 {
		t.Errorf("the probe ran %d time(s) in the run, want once", runs)
	}

	identities := map[string]bool{}
	for _, name := range portfolioNames {
		for _, task := range []string{"1", "2"} {
			// Each step was handed the chain with the proof of its own task
			// last: the run started from no chain, so it is the only entry.
			data, err := os.ReadFile(filepath.Join(out, "chain."+name+"-"+task))
			if err != nil {
				t.Fatalf("read the chain of %s-%s: %v", name, task, err)
			}
			own := proofchain.Chain{{Root: proofchain.Root(root), Feature: name, Task: "1." + task}}
			if chain, err := proofchain.Parse(string(data)); err != nil || !reflect.DeepEqual(chain, own) {
				t.Errorf("the step %s-%s was handed %q (%v), want %v", name, task, data, err, own)
			}
			// Every record holds the value of that one execution of the
			// probe.
			record := recordOf(t, root, name, "1."+task)
			identities[record.CodeIdentity] = true
			if record.Profile["marker"] != "1" || record.Result != evidence.ResultPassed {
				t.Errorf("%s 1.%s: result %s with the probe value %q, want a pass with the value of the first execution", name, task, record.Result, record.Profile["marker"])
			}
		}
	}
	// One code identity in the six records: the current one of walden
	// evidence status, which is the identity of the whole tree.
	if len(identities) != 1 {
		t.Errorf("the records hold %d code identities, want one: %v", len(identities), identities)
	}
	for _, name := range portfolioNames {
		for id, entry := range statesOf(t, binary, root, name) {
			if entry.State != evidence.StateVerified || !identities[entry.CurrentIdentity] || entry.RecordedIdentity != entry.CurrentIdentity {
				t.Errorf("%s %s: evidence status reads %s, recorded %s, current %s", name, id, entry.State, entry.RecordedIdentity, entry.CurrentIdentity)
			}
		}
	}
	// walden release check judges the evidence the run left: no task is
	// stale-code.
	release, _ := nativeResult(t, binary, root, "release", "check")
	if release.Release == nil || len(release.Release.Features) != len(portfolioNames) {
		t.Fatalf("release check reports %+v", release.Release)
	}
	judged := 0
	for _, feature := range release.Release.Features {
		for _, entry := range feature.Evidence {
			judged++
			if entry.State == evidence.StateStaleCode {
				t.Errorf("release check reads task %s of %s as stale-code", entry.TaskID, feature.Feature)
			}
		}
	}
	if judged != 2*len(portfolioNames) {
		t.Errorf("release check judged %d task(s), want the two of each feature", judged)
	}

	// A second run finds every task verified. It starts no proof, runs the
	// probe at most once and asks git for the tree once, not once per
	// feature.
	forgetRuns(t, probeRuns)
	gitCalls := countedGit(t)
	idle := diagnosticsNativeJSON(t, binary, root, 0, "verify")
	requireOutcomes(t, idle, "aaa=nothing-to-verify", "ledger-demo=nothing-to-verify", "zzz=nothing-to-verify")
	for _, name := range portfolioNames {
		if feature := portfolioFeature(t, idle, name); feature.Skipped != 2 || len(feature.Evidence) != 0 {
			t.Errorf("%s: %d task(s) skipped and %d proven again, want two skipped", name, feature.Skipped, len(feature.Evidence))
		}
	}
	if got := logLines(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("the run with every task verified started a proof: %v", got)
	}
	if runs := countLines(t, probeRuns); runs > 1 {
		t.Errorf("the probe ran %d time(s) in a run that proved nothing, want at most once", runs)
	}
	calls, err := os.ReadFile(gitCalls)
	if err != nil {
		t.Fatalf("read the git calls: %v", err)
	}
	if trees := strings.Count(string(calls), " ls-tree -r "); trees != 1 {
		t.Errorf("the run asked git for the tree %d time(s), want once:\n%s", trees, calls)
	}

	// The loop of named runs, on the copy made before the run, runs the
	// probe once per feature.
	forgetRuns(t, probeRuns)
	for _, name := range portfolioNames {
		diagnosticsNativeJSON(t, binary, copyOf, 0, "verify", name)
	}
	if runs := countLines(t, probeRuns); runs != len(portfolioNames) {
		t.Errorf("the probe ran %d time(s) in the loop of named runs, want once per feature", runs)
	}
}

func TestPortfolioWritesWhatNamedRunsWrite(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	out := t.TempDir()
	// ledger-demo holds two tasks verified on the first tree.
	root := fixtureRepo(t)
	for _, name := range []string{"aaa", "mmm", "sss", "zzz"} {
		diagnosticsCopyFeature(t, root, name)
	}
	for _, name := range []string{"aaa", "mmm", "sss"} {
		writeProofPlan(t, binary, root, name,
			proofLeaf{done: true, argv: lineStep(out, name+"-1")}, proofLeaf{done: true, argv: lineStep(out, name+"-2")})
	}
	writeProofPlan(t, binary, root, "zzz", proofLeaf{done: true, argv: lineStep(out, "zzz-1")}, proofLeaf{argv: lineStep(out, "zzz-2")})
	// sss is verified on the first tree, the tree changes, and mmm is
	// verified on the second. So ledger-demo and sss hold stale tasks, mmm
	// verified ones, aaa and zzz tasks without a record, and zzz a pending
	// one.
	diagnosticsNativeJSON(t, binary, root, 0, "verify", "sss")
	writeFile(t, root, "src.txt", "MARKER-A\nMARKER-B\nchanged\n")
	diagnosticsNativeJSON(t, binary, root, 0, "verify", "mmm")
	requireStates(t, binary, root, "ledger-demo", evidence.StateStaleCode, evidence.StateStaleCode)
	requireStates(t, binary, root, "sss", evidence.StateStaleCode, evidence.StateStaleCode)
	requireStates(t, binary, root, "mmm", evidence.StateVerified, evidence.StateVerified)
	requireStates(t, binary, root, "aaa", evidence.StateUnrecorded, evidence.StateUnrecorded)
	requireStates(t, binary, root, "zzz", evidence.StateUnrecorded, evidence.StatePending)
	forgetLines(t, out)
	copyOf := copyRepo(t, root)

	// The run proves one copy, the loop of named runs the other.
	names := []string{"aaa", "ledger-demo", "mmm", "sss", "zzz"}
	result := diagnosticsNativeJSON(t, binary, root, 0, "verify")
	proven := []string{"aaa-1", "aaa-2", "sss-1", "sss-2", "zzz-1"} // the steps of ledger-demo leave no line
	if got := logLines(t, out); !reflect.DeepEqual(got, proven) {
		t.Fatalf("the run proved %v, want %v", got, proven)
	}
	requireOutcomes(t, result, "aaa=proven", "ledger-demo=proven", "mmm=nothing-to-verify", "sss=proven", "zzz=proven")
	forgetLines(t, out)

	for _, name := range names {
		named := diagnosticsNativeJSON(t, binary, copyOf, 0, "verify", name)
		// The records: equal apart from the time of each and the measured
		// durations of its steps. No duration of the run reaches a ledger.
		if got, want := maskedLedger(t, root, name), maskedLedger(t, copyOf, name); got != want || got == "" {
			t.Errorf("%s: the ledger of the run differs from the one of the named run:\n%s\n---\n%s", name, got, want)
		}
		// The task entries: those of the named run, each with the duration
		// of its proof besides.
		feature := portfolioFeature(t, result, name)
		if got, want := wireEntries(t, feature.Evidence), wireEntries(t, named.Evidence); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the task entries of the run differ from those of the named run:\n%v\n---\n%v", name, got, want)
		}
		for _, entry := range feature.Evidence {
			if entry.ElapsedMS == nil || *entry.ElapsedMS < 0 {
				t.Errorf("%s %s: the entry of the run holds no duration", name, entry.TaskID)
			}
		}
		for _, entry := range named.Evidence {
			if entry.ElapsedMS != nil {
				t.Errorf("%s %s: the entry of the named run holds a duration", name, entry.TaskID)
			}
		}
		if (feature.ElapsedMS != nil) != (len(feature.Evidence) > 0) {
			t.Errorf("%s: %d proofs ran and its duration is %v", name, len(feature.Evidence), feature.ElapsedMS)
		}
		// What the named run skips, the run skips.
		skipped := 0
		if len(named.Evidence) == 0 {
			skipped = 2 // mmm: nothing to verify, both tasks verified
		}
		if feature.Skipped != skipped {
			t.Errorf("%s: %d task(s) skipped as verified, want %d (%s)", name, feature.Skipped, skipped, named.Summary)
		}
	}
	if got := logLines(t, out); !reflect.DeepEqual(got, proven) {
		t.Errorf("the loop of named runs proved %v, want %v", got, proven)
	}
	// The pending task is not touched, in either copy.
	for _, at := range []string{root, copyOf} {
		if box := planBox(t, at, "zzz", "1.2"); box != " " {
			t.Errorf("the pending task of zzz has the box [%s] in %s", box, at)
		}
		if ledger, err := evidence.Load(at, "zzz"); err != nil || len(ledger.Tasks) != 1 {
			t.Errorf("the ledger of zzz holds %d record(s) in %s (%v), want the one of its completed task", len(ledger.Tasks), at, err)
		}
	}
}

func TestPortfolioNestedCommands(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	out := t.TempDir()
	nest := newNest(t, binary)
	// Another root, whose two tasks are stale-code.
	other := fixtureRepo(t)
	writeFile(t, other, "src.txt", "MARKER-A\nMARKER-B\none more line\n")
	root := fixtureRepo(t)
	for _, name := range []string{"aaa", "mmm", "zzz"} {
		diagnosticsCopyFeature(t, root, name)
	}
	// aaa verifies a later feature. ledger-demo verifies the feature of its
	// own task, and then starts the run without a name in its root. mmm
	// starts the run without a name in another root.
	writeProofPlan(t, binary, root, "aaa",
		proofLeaf{done: true, argv: nest.command("later", "verify", "zzz")}, proofLeaf{done: true, argv: lineStep(out, "aaa-2")})
	writeProofPlan(t, binary, root, "ledger-demo",
		proofLeaf{done: true, argv: nest.command("own", "verify", "ledger-demo")}, proofLeaf{done: true, argv: nest.command("whole", "verify")})
	writeProofPlan(t, binary, root, "mmm",
		proofLeaf{done: true, argv: []string{"sh", "-c", `cd "$1" && exec "$2" verify`, "sh", other, binary}}, proofLeaf{done: true, argv: lineStep(out, "mmm-2")})
	writeProofPlan(t, binary, root, "zzz",
		proofLeaf{done: true, argv: lineStep(out, "zzz-1")}, proofLeaf{done: true, argv: lineStep(out, "zzz-2")})

	result := diagnosticsNativeJSON(t, binary, root, 1, "verify")

	// Each nested command ran once and started no further one.
	nest.expectRuns(t, "later 0", "own 0", "whole 0")
	requireOutcomes(t, result, "aaa=proven", "ledger-demo=failed", "mmm=proven", "zzz=nothing-to-verify")
	// The proofs of zzz ran inside the step of aaa, and not a second time at
	// the turn of zzz.
	if got, want := logLines(t, out), []string{"zzz-1", "zzz-2", "aaa-2", "mmm-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the proofs ran as %v, want %v", got, want)
	}
	if zzz := portfolioFeature(t, result, "zzz"); zzz.Skipped != 2 || len(zzz.Evidence) != 0 {
		t.Errorf("zzz: %d task(s) skipped and %d proven again at its turn, want two skipped", zzz.Skipped, len(zzz.Evidence))
	}
	// The ledger of zzz was saved during the run, by a command that a step
	// started: it contaminates nothing.
	if result.Verification.Contamination != nil {
		t.Errorf("the run is contaminated: %+v", result.Verification.Contamination)
	}

	// A step is handed the chain with the proof of its own task last.
	task := func(feature, id string) proofchain.Chain {
		return proofchain.Chain{{Root: proofchain.Root(root), Feature: feature, Task: id}}
	}
	for _, step := range []struct {
		name  string
		chain proofchain.Chain
	}{
		{"later", task("aaa", "1.1")}, {"own", task("ledger-demo", "1.1")}, {"whole", task("ledger-demo", "1.2")},
	} {
		if got := nest.chain(t, step.name, 0); !reflect.DeepEqual(got, step.chain) {
			t.Errorf("the step %s was handed %v, want %v", step.name, got, step.chain)
		}
	}

	// The named run on a later feature passes, as inside a named run.
	if printed := nest.printed(t, "stdout", "later", 0); !strings.Contains(printed, "verification passed for zzz: 2 task(s) re-proven") {
		t.Errorf("the named run on zzz printed:\n%s", printed)
	}
	aaa := portfolioFeature(t, result, "aaa")
	if len(aaa.Evidence) != 2 || aaa.Evidence[0].Passed == nil || !*aaa.Evidence[0].Passed || aaa.Evidence[0].State != evidence.StateVerified {
		t.Errorf("the task whose step verified zzz reads %+v", aaa.Evidence)
	}

	// The named run on the feature of its own task, and the run without a
	// name in its own root, are refused: each names the task that is running
	// and the chain, and its task fails on the exit status of its step.
	demo := portfolioFeature(t, result, "ledger-demo")
	if len(demo.Evidence) != 2 {
		t.Fatalf("ledger-demo holds %d task entr(ies), want two", len(demo.Evidence))
	}
	for i, step := range []struct{ name, id string }{{"own", "1.1"}, {"whole", "1.2"}} {
		refusal := taskRefusal("ledger-demo", step.id, task("ledger-demo", step.id))
		if got := nest.printed(t, "stderr", step.name, 0); got != refusal {
			t.Errorf("the command of the step %s printed on standard error\n  %s\nwant\n  %s", step.name, got, refusal)
		}
		if got := nest.printed(t, "stdout", step.name, 0); got != "" {
			t.Errorf("the refused command of the step %s printed %q", step.name, got)
		}
		entry := demo.Evidence[i]
		if entry.TaskID != step.id || entry.Passed == nil || *entry.Passed ||
			!strings.Contains(entry.Failure, "exited with code 1 (expected 0)") || !strings.HasSuffix(entry.Failure, ": "+refusal) {
			t.Errorf("task %s of ledger-demo reads %+v, want a failure that ends with the refusal", step.id, entry)
		}
	}

	// The run without a name in another root is not refused: it proved the
	// two stale tasks of that root, and its step passed.
	mmm := portfolioFeature(t, result, "mmm")
	if len(mmm.Evidence) != 2 || mmm.Evidence[0].Passed == nil || !*mmm.Evidence[0].Passed {
		t.Errorf("the task whose step ran the portfolio of another root reads %+v", mmm.Evidence)
	}
	requireStates(t, binary, other, "ledger-demo", evidence.StateVerified, evidence.StateVerified)
}

// atStatusCall is the body of a git that appends a line to a file before its
// status call of a given number, counted from the first call it sees, and
// then runs the real git.
func atStatusCall(t *testing.T, call int, file string) string {
	t.Helper()
	count := filepath.Join(t.TempDir(), "status.count")
	return `for arg in "$@"; do
  if [ "$arg" = status ]; then
    n=$(($(cat "` + count + `" 2>/dev/null || echo 0) + 1))
    echo "$n" > "` + count + `"
    if [ "$n" = "` + strconv.Itoa(call) + `" ]; then echo changed >> "` + file + `"; fi
  fi
done
exec "$real" "$@"`
}

// mutateSwitch is the variable that switches on the side effect of
// mutatingStep. Without it the step is pure, so that its task can be proven
// once before the run under test: the step, and so the proof, is the same.
const mutateSwitch = "PORTFOLIO_MUTATE"

// mutatingStep is a step that leaves its line and, with the switch on,
// appends a line to src.txt.
func mutatingStep(out, line string) []string {
	return []string{"sh", "-c", `echo "$1" >> "$2/log"; if [ -n "${` + mutateSwitch + `:-}" ]; then echo changed >> src.txt; fi`, "sh", line, out}
}

// ledgersOf are the bytes of the ledger of each feature of portfolioRepo.
func ledgersOf(t *testing.T, root string) map[string]string {
	t.Helper()
	ledgers := map[string]string{}
	for _, name := range portfolioNames {
		data, err := os.ReadFile(evidence.DocumentPath(root, name))
		if err != nil {
			t.Fatalf("read the ledger of %s: %v", name, err)
		}
		ledgers[name] = string(data)
	}
	return ledgers
}

// waldenBytes are the bytes of every file under .walden.
func waldenBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, ".walden"), func(path string, entry os.DirEntry, err error) error {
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

// requireContamination fails the test unless the result of a portfolio run
// names where the run became contaminated, warns of it in these words and
// asks for a new run.
func requireContamination(t *testing.T, result output.Result, want output.VerificationContamination, warning string) {
	t.Helper()
	if result.Verification == nil || result.Verification.Contamination == nil {
		t.Fatalf("the result names no contamination: %s", result.Summary)
	}
	if got := *result.Verification.Contamination; !reflect.DeepEqual(got, want) {
		t.Errorf("contamination = %+v, want %+v", got, want)
	}
	found := false
	for _, line := range result.Warnings {
		found = found || line == warning
	}
	if !found {
		t.Errorf("warnings = %q, want among them\n  %s", result.Warnings, warning)
	}
	if want := "Remove the cause of the contamination and rerun walden verify"; result.NextAction != want {
		t.Errorf("next action = %q, want %q", result.NextAction, want)
	}
}

func TestPortfolioStartsNoProofOnceContaminated(t *testing.T) {
	outsideAChain(t)
	t.Setenv(mutateSwitch, "")
	binary := diagnosticsNativeCLI(t)
	stale := evidence.StateStaleCode
	const contaminated = "; the run is contaminated and started no further proof: a new run is needed"

	t.Run("a proof appends to a tracked file", func(t *testing.T) {
		out := t.TempDir()
		// The second of the three tasks of the first feature is the proof
		// that changes the tree.
		root := stalePortfolio(t, binary, out, map[string][]proofLeaf{
			"aaa": {{done: true, argv: lineStep(out, "aaa-1")}, {done: true, argv: mutatingStep(out, "aaa-2")}, {done: true, argv: lineStep(out, "aaa-3")}},
		})
		copyOf := copyRepo(t, root)
		before := ledgersOf(t, root)
		third := recordOf(t, root, "aaa", "1.3")
		t.Setenv(mutateSwitch, "1")

		result := diagnosticsNativeJSON(t, binary, root, 1, "verify")

		// The proof that changed the tree is the last the run started.
		if got, want := logLines(t, out), []string{"aaa-1", "aaa-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the proofs ran as %v, want %v", got, want)
		}
		requireOutcomes(t, result, "aaa=failed", "ledger-demo=not-run", "zzz=not-run")
		requireContamination(t, result,
			output.VerificationContamination{Feature: "aaa", Task: "1.2", Cause: "proof-changed-tree", Paths: []string{"src.txt"}},
			"proof side effects of task 1.2 of aaa modified the repository: src.txt"+contaminated)
		aaa := portfolioFeature(t, result, "aaa")
		if len(aaa.Evidence) != 2 || !reflect.DeepEqual(aaa.NotRun, []string{"1.3"}) {
			t.Fatalf("aaa: %d task entr(ies) and %v not run, want two entries and task 1.3 not run", len(aaa.Evidence), aaa.NotRun)
		}
		if accepted := aaa.Evidence[0]; accepted.TaskID != "1.1" || accepted.Passed == nil || !*accepted.Passed {
			t.Errorf("the task proven before the contamination reads %+v", accepted)
		}
		// The task fails although its step exited 0: the failure names the
		// path.
		if rejected := aaa.Evidence[1]; rejected.TaskID != "1.2" || rejected.Passed == nil || *rejected.Passed || rejected.State != evidence.StateFailed ||
			!strings.Contains(rejected.Failure, "working tree changed while task 1.2 proof ran: modified paths: src.txt") {
			t.Errorf("the task whose proof changed the tree reads %+v", rejected)
		}
		for _, name := range []string{"ledger-demo", "zzz"} {
			if feature := portfolioFeature(t, result, name); len(feature.Evidence) != 0 {
				t.Errorf("%s holds %d task entr(ies), want none", name, len(feature.Evidence))
			}
		}

		// The records of the proofs that ran are saved, the accepted one and
		// the failed one. Every other record is as it was.
		after := ledgersOf(t, root)
		for _, name := range []string{"ledger-demo", "zzz"} {
			if after[name] != before[name] {
				t.Errorf("the ledger of %s changed:\n%s\n---\n%s", name, before[name], after[name])
			}
		}
		first, second := recordOf(t, root, "aaa", "1.1"), recordOf(t, root, "aaa", "1.2")
		if first.Result != evidence.ResultPassed || first.Execution == nil || first.Execution.Integrity != "pure" {
			t.Errorf("the record of the accepted task reads %s, %+v", first.Result, first.Execution)
		}
		if second.Result != evidence.ResultFailed || second.Execution == nil || !reflect.DeepEqual(second.Execution.ChangedPaths, []string{"src.txt"}) {
			t.Errorf("the record of the task whose proof changed the tree reads %s, %+v", second.Result, second.Execution)
		}
		if first.CodeIdentity == "" || first.CodeIdentity != second.CodeIdentity || first.CodeIdentity == third.CodeIdentity {
			t.Errorf("the saved records hold the identities %q and %q, want the one of the tree the run started from", first.CodeIdentity, second.CodeIdentity)
		}
		if got := recordOf(t, root, "aaa", "1.3"); !reflect.DeepEqual(got, third) {
			t.Errorf("the record of the task that was not run changed:\n%+v\n---\n%+v", third, got)
		}
		// A task that was not run is in the state it had, not failed. The
		// accepted record holds for the tree the run started from, which the
		// proof has changed.
		requireStates(t, binary, root, "aaa", stale, evidence.StateFailed, stale)
		requireStates(t, binary, root, "ledger-demo", stale, stale)
		requireStates(t, binary, root, "zzz", stale, stale)

		// Once the file is restored and the proof is pure, the next run skips
		// the accepted task and proves the rest.
		writeFile(t, root, "src.txt", changedSource)
		t.Setenv(mutateSwitch, "")
		forgetLines(t, out)
		next := diagnosticsNativeJSON(t, binary, root, 0, "verify")
		requireOutcomes(t, next, "aaa=proven", "ledger-demo=proven", "zzz=proven")
		if got, want := logLines(t, out), []string{"aaa-2", "aaa-3", "ledger-demo-1", "ledger-demo-2", "zzz-1", "zzz-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the next run proved %v, want %v", got, want)
		}
		if again := portfolioFeature(t, next, "aaa"); again.Skipped != 1 || len(again.Evidence) != 2 {
			t.Errorf("the next run skipped %d task(s) of aaa and proved %d, want one and two", again.Skipped, len(again.Evidence))
		}

		// walden adopt --apply, on the copy made before the run, goes on
		// after the same proof: it leaves the line of every proof.
		forgetLines(t, out)
		t.Setenv(mutateSwitch, "1")
		diagnosticsNativeRun(t, binary, copyOf, "adopt", "--apply")
		if got, want := logLines(t, out), []string{"aaa-1", "aaa-2", "aaa-3", "ledger-demo-1", "ledger-demo-2", "zzz-1", "zzz-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("walden adopt --apply ran %v, want the proof of every task: %v", got, want)
		}
	})

	t.Run("a tracked file changes between two features", func(t *testing.T) {
		out := t.TempDir()
		root := stalePortfolio(t, binary, out, nil)
		before := ledgersOf(t, root)
		// The run captures the tree before its first proof, and then after
		// and before each later one: its fifth status call is the capture
		// before the first proof of ledger-demo.
		remove := gitAhead(t, atStatusCall(t, 5, filepath.Join(root, "src.txt")))
		result := diagnosticsNativeJSON(t, binary, root, 1, "verify")
		remove()

		if got, want := logLines(t, out), []string{"aaa-1", "aaa-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the proofs ran as %v, want %v", got, want)
		}
		requireOutcomes(t, result, "aaa=proven", "ledger-demo=not-run", "zzz=not-run")
		requireContamination(t, result,
			output.VerificationContamination{Feature: "ledger-demo", Task: "1.1", Cause: "tree-changed-before-proof", Paths: []string{"src.txt"}},
			"the working tree changed before the proof of task 1.1 of ledger-demo: src.txt"+contaminated)
		if demo := portfolioFeature(t, result, "ledger-demo"); len(demo.Evidence) != 0 || !reflect.DeepEqual(demo.NotRun, []string{"1.1", "1.2"}) {
			t.Errorf("ledger-demo: %d task entr(ies) and %v not run, want both tasks not run", len(demo.Evidence), demo.NotRun)
		}

		// The first feature is proven and saved; the later ones are as they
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
		for _, id := range []string{"1.1", "1.2"} {
			if record := recordOf(t, root, "aaa", id); record.Result != evidence.ResultPassed {
				t.Errorf("the record of task %s of aaa reads %s", id, record.Result)
			}
		}
		// While the change stays, the records of the first feature are
		// stale-code too: a record holds for the tree the run started from.
		for _, name := range portfolioNames {
			requireStates(t, binary, root, name, stale, stale)
		}
		// Without the change they hold, and the tasks that were not run are
		// in the state they had.
		writeFile(t, root, "src.txt", changedSource)
		requireStates(t, binary, root, "aaa", evidence.StateVerified, evidence.StateVerified)
		requireStates(t, binary, root, "ledger-demo", stale, stale)
		requireStates(t, binary, root, "zzz", stale, stale)
	})

	t.Run("git cannot be used", func(t *testing.T) {
		out := t.TempDir()
		root := stalePortfolio(t, binary, out, nil)
		before := waldenBytes(t, root)
		remove := gitAhead(t, "exit 1")
		result := diagnosticsNativeJSON(t, binary, root, 1, "verify")
		remove()

		// No identity before the first proof: no proof runs at all.
		if got := logLines(t, out); len(got) != 0 {
			t.Errorf("the proofs ran as %v, want none", got)
		}
		requireOutcomes(t, result, "aaa=not-run", "ledger-demo=not-run", "zzz=not-run")
		requireContamination(t, result,
			output.VerificationContamination{Feature: "aaa", Task: "1.1", Cause: "identity-unavailable"},
			"no code identity could be captured for the proof of task 1.1 of aaa: restore usable Git"+contaminated)
		if aaa := portfolioFeature(t, result, "aaa"); len(aaa.Evidence) != 0 || !reflect.DeepEqual(aaa.NotRun, []string{"1.1", "1.2"}) {
			t.Errorf("aaa: %d task entr(ies) and %v not run, want both tasks not run", len(aaa.Evidence), aaa.NotRun)
		}
		// Nothing is written.
		if after := waldenBytes(t, root); !reflect.DeepEqual(after, before) {
			t.Errorf("the files under .walden changed")
		}
		for _, name := range portfolioNames {
			requireStates(t, binary, root, name, stale, stale)
		}
	})
}

// appendTo appends text to a file of a repository.
func appendTo(t *testing.T, root, name, text string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	writeFile(t, root, name, string(data)+text)
}

func TestPortfolioExitStatus(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	out := t.TempDir()

	cases := []struct {
		name  string
		build func(t *testing.T) string
		// ahead is the body of a git ahead on PATH during the run, for the
		// case that needs one.
		ahead    func(t *testing.T, root string) string
		code     int
		outcomes []string
	}{
		{
			name: "a failed feature",
			build: func(t *testing.T) string {
				return portfolioRepo(t, binary, out, map[string][]proofLeaf{
					"ledger-demo": {{done: true, argv: lineStep(out, "ledger-demo-1")}, {done: true, argv: []string{"sh", "-c", "exit 3"}}},
				})
			},
			code:     1,
			outcomes: []string{"aaa=proven", "ledger-demo=failed", "zzz=proven"},
		},
		{
			name: "a blocked feature",
			build: func(t *testing.T) string {
				root := portfolioRepo(t, binary, out, nil)
				// Requirements that changed after their approval do not allow
				// execution, and the plan holds completed tasks.
				appendTo(t, root, ".walden/specs/ledger-demo/requirements.md", "\nA later note.\n")
				return root
			},
			code:     1,
			outcomes: []string{"aaa=proven", "ledger-demo=blocked", "zzz=proven"},
		},
		{
			name:  "a feature that is not run",
			build: func(t *testing.T) string { return portfolioRepo(t, binary, out, nil) },
			// The tree changes between two features: the ninth status call
			// of the run is the capture before the first proof of zzz.
			ahead:    func(t *testing.T, root string) string { return atStatusCall(t, 9, filepath.Join(root, "src.txt")) },
			code:     1,
			outcomes: []string{"aaa=proven", "ledger-demo=proven", "zzz=not-run"},
		},
		{
			name: "a feature that is still a draft",
			build: func(t *testing.T) string {
				root := portfolioRepo(t, binary, out, nil)
				diagnosticsNativeJSON(t, binary, root, 0, "feature", "init", "draft-demo")
				return root
			},
			code:     0,
			outcomes: []string{"aaa=proven", "draft-demo=nothing-to-verify", "ledger-demo=proven", "zzz=proven"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := c.build(t)
			for _, args := range [][]string{{"verify"}, {"verify", "--check"}} {
				for _, json := range []bool{false, true} {
					// Each invocation proves a copy of its own, so that the
					// other features are proven in each.
					copyOf := copyRepo(t, root)
					remove := func() {}
					if c.ahead != nil {
						remove = gitAhead(t, c.ahead(t, copyOf))
					}
					if json {
						result := diagnosticsNativeJSON(t, binary, copyOf, c.code, args...)
						remove()
						requireOutcomes(t, result, c.outcomes...)
						continue
					}
					stdout, stderr, code := diagnosticsNativeRun(t, binary, copyOf, args...)
					remove()
					if code != c.code {
						t.Errorf("%v exited %d, want %d\nstdout=%s\nstderr=%s", args, code, c.code, stdout, stderr)
					}
					// The result of a run that fails is on standard error.
					printed := stdout
					if c.code != 0 {
						printed = stderr
					}
					for _, outcome := range c.outcomes {
						name, value, _ := strings.Cut(outcome, "=")
						line := regexp.MustCompile(`(?m)^- ` + regexp.QuoteMeta(name) + `: ` + regexp.QuoteMeta(value) + `( |$)`)
						if !line.MatchString(printed) {
							t.Errorf("%v does not print %s as %s:\n%s", args, name, value, printed)
						}
					}
				}
			}
		})
	}
}
