package e2e

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/output"
)

func TestSupersessionIntegrityInspection(t *testing.T) {
	j := ownerFixture(t, ownerCLI(t))
	j.add("alpha", transfer("Replace", "beta"))
	j.add("beta", transfer("Replace", "alpha"))
	j.add("control", "")
	diagnosticsNativeJSON(t, j.binary, j.root, 0, "consolidate", "start")
	j.commit()
	inspect := func() {
		for _, args := range [][]string{{"release", "check", "--strict"}, {"trace", "alpha"}, {"consolidate"}} {
			exit := 0
			if args[0] == "release" {
				exit = 1
			}
			j.json(exit, effects{}, args...)
			j.text(exit, effects{}, args...)
		}
	}
	inspect()
	j.json(0, effects{probe: true}, "evidence", "status", "alpha")
	j.complete("control", "1")
	j.commit()
	if j.records("control")["1.1"].(map[string]any)["result"] != "passed" {
		t.Fatal("control did not earn a pass")
	}
	inspect()
}

func (j journey) repeat(args ...string) output.Result {
	j.t.Helper()
	var result output.Result
	for _, flag := range []string{"", "--json", "--markdown"} {
		if flag == "--markdown" && args[0] != "trace" {
			continue
		}
		argv := append(slices.Clone(args), strings.Fields(flag)...)
		raw := j.text(0, effects{}, argv...)
		if j.text(0, effects{}, argv...) != raw {
			j.t.Fatalf("unstable output %v", argv)
		}
		if flag == "--json" {
			var env output.Envelope
			if err := json.Unmarshal([]byte(raw), &env); err != nil || !env.OK || env.SchemaVersion != "v0beta1" || env.Result.ExitCode != 0 {
				j.t.Fatal(raw)
			}
			result = env.Result
		} else if args[0] == "trace" {
			for _, s := range []string{"R1.AC1", "R1.AC2", "2 not-standing", "pending"} {
				if !strings.Contains(raw, s) {
					j.t.Fatalf("missing %s in %s", s, raw)
				}
			}
		} else if !strings.Contains(raw, "no independent owner") {
			j.t.Fatal(raw)
		}
	}
	return result
}

func (j journey) strict(exit int, scope string) output.Result {
	args := append([]string{"release", "check", "--strict"}, strings.Fields(scope)...)
	r := j.json(exit, effects{}, args...)
	head, err := exec.Command("git", "-C", j.root, "rev-parse", "HEAD").Output()
	if err != nil || r.CertifiedCommit != strings.TrimSpace(string(head)) || r.Release.Worktree.InputBinding != "matched" || len(r.Release.Worktree.Blockers) != 0 || r.Release.Releasable != (exit == 0) {
		j.t.Fatal(r, err)
	}
	return r
}
func checkStates(t *testing.T, r output.Result, want string) {
	t.Helper()
	var got []string
	for _, f := range r.Release.Features {
		for _, e := range f.Evidence {
			state := e.State
			if len(e.SupersededBy) != 0 {
				if len(e.SupersededBy) != 1 || e.SupersededBy[0].Kind != "supersedes" {
					t.Fatal(e)
				}
				state += ":" + e.SupersededBy[0].By
			}
			got = append(got, state)
		}
	}
	if strings.Join(got, " ") != want {
		t.Fatalf("states %v want %s", got, want)
	}
}

func (j journey) pending(scope string, names []string, source map[string]string) {
	t := j.t
	t.Helper()
	for _, strict := range []bool{false, true} {
		args := append([]string{"release", "check"}, strings.Fields(scope)...)
		binding := "not-requested"
		if strict {
			args = append(args, "--strict")
			binding = "matched"
		}
		plain := j.text(1, effects{}, args...)
		r := j.json(1, effects{}, args...)
		if !strings.Contains(plain, "NOT RELEASABLE") || r.Release.Releasable || r.Completion != "with-pending" || len(r.Blockers) != 2*len(names) || r.Release.Worktree.InputBinding != binding || len(r.Release.Features) != len(names) || !slices.Equal(r.Release.Scope.Features, names) {
			t.Fatal(plain, r)
		}
		var warnings []string
		for i, f := range r.Release.Features {
			if f.Feature != names[i] || !slices.Equal(f.Pending, []string{"1.1", "1.2"}) || len(f.Criteria) != 4 || len(f.Evidence) != 2 {
				t.Fatal(f)
			}
			for _, c := range f.Criteria {
				if c.Passed == (c.Name == "evidence") {
					t.Fatal(c)
				}
			}
			for k, e := range f.Evidence {
				if e.State != "pending" || e.TaskID != f.Pending[k] || e.SupersededBy != nil {
					t.Fatal(e)
				}
				msg := fmt.Sprintf("%s#R1.AC%d: no independent owner (%s); review declarations or satisfy ordinary proofs", f.Feature, k+1, source[f.Feature])
				if !strings.Contains(plain, msg) {
					t.Fatal(plain, msg)
				}
				warnings = append(warnings, msg)
			}
		}
		if !slices.Equal(warnings, r.Warnings) {
			t.Fatal(r.Warnings, warnings)
		}
	}
}

func TestSupersessionIntegrityCLI(t *testing.T) {
	binary := ownerCLI(t)
	a, b := transfer("Supersede", "beta"), transfer("Replace", "alpha")
	for _, size := range []int{2, 3} {
		t.Run(fmt.Sprint("ring", size), func(t *testing.T) {
			j := ownerFixture(t, binary)
			names := []string{"alpha", "beta", "gamma"}[:size]
			source := map[string]string{"alpha": "beta", "beta": "alpha"}
			if size == 3 {
				source["alpha"] = "gamma"
				source["gamma"] = "beta"
			}
			for _, name := range names {
				target := ""
				for to, from := range source {
					if from == name {
						target = to
					}
				}
				j.add(name, transfer("Supersede", target), ownerLeaf{ids: "1", source: name == "alpha"}, ownerLeaf{ids: "2"})
			}
			j.commit()
			if len(logLines(t, j.out)) != 0 {
				t.Fatal("proof during setup")
			}
			for _, name := range names {
				status := j.json(0, effects{}, "status", name)
				if len(status.Documents) != 3 || status.CurrentPhase != "tasks" || !strings.Contains(status.NextAction, "Start execution") {
					t.Fatal(status)
				}
				for _, d := range status.Documents {
					if d.Status != "approved" || !d.Fresh {
						t.Fatal(d)
					}
				}
				files := j.files()
				if _, ok := files[filepath.Join(j.root, ".walden", ledgerRel(name))]; ok || strings.Count(files[filepath.Join(j.root, ".walden/specs", name, "tasks.md")], "  - [ ] 1.") != 2 {
					t.Fatal("expected unchecked ledger-free plan")
				}
			}
			j.pending("", names, source)
			for _, name := range names {
				j.pending(name, []string{name}, source)
				j.states(name, "pending", "pending")
				next := j.json(0, effects{}, "task", "status", name)
				if next.Task == nil || next.Task.ID != "1.1" {
					t.Fatal(next)
				}
				tr := j.repeat("trace", name).Trace
				if len(tr.Holes) != 2 {
					t.Fatal(tr)
				}
				for i, h := range tr.Holes {
					if h.Kind != "not-standing" || h.Statement != fmt.Sprint("R1.AC", i+1) || h.State != "pending" || len(tr.Statements[i].Links) != 0 {
						t.Fatal(tr)
					}
				}
			}
			report := j.repeat("consolidate").Consolidation
			if len(report.StatementLinks) != 0 {
				t.Fatal(report)
			}
			for name, from := range source {
				for _, ac := range []string{"R1.AC1", "R1.AC2"} {
					found := 0
					for _, f := range report.Findings {
						if f.Kind == "statement-link" && f.Feature == from && f.Subject == name+"#"+ac && strings.Contains(f.Message, "no independent owner") {
							found++
						}
					}
					if found != 1 {
						t.Fatal(report)
					}
				}
			}
			if size == 3 {
				return
			}
			for _, name := range names {
				j.complete(name, "1 2")
			}
			j.commit()
			pass := j.strict(0, "")
			checkStates(t, pass, "verified verified verified verified")
			plain := j.text(0, effects{}, "release", "check", "--strict")
			if pass.Completion != "complete" || len(pass.Warnings) != 4 || strings.Count(plain, "no independent owner") != 4 {
				t.Fatal(pass, plain)
			}
			writeFile(t, j.root, "src.txt", "changed\n")
			j.commit()
			stale := j.strict(1, "")
			checkStates(t, stale, "stale-code stale-code stale-code stale-code")
			if len(stale.Blockers) != 4 {
				t.Fatal(stale)
			}
			run := j.json(1, effects{proofs: "alpha-1 alpha-2 beta-1 beta-2", writes: ledgerRel("alpha") + " " + ledgerRel("beta"), probe: true}, "verify")
			requireOutcomes(t, run, "alpha=failed", "beta=proven")
			for _, f := range run.Verification.Features {
				if len(f.Evidence) != 2 || f.EvidencePersisted == nil || !*f.EvidencePersisted {
					t.Fatal(f)
				}
				for i, e := range f.Evidence {
					ok := i != 0 || f.Feature != "alpha"
					if e.TaskID != fmt.Sprint("1.", i+1) || e.Passed == nil || *e.Passed != ok || j.records(f.Feature)[e.TaskID].(map[string]any)["result"] != map[bool]string{true: "passed", false: "failed"}[ok] {
						t.Fatal(e)
					}
				}
			}
			j.commit()
			failed := j.strict(1, "")
			checkStates(t, failed, "failed verified verified verified")
			if len(failed.Blockers) != 1 || !strings.Contains(failed.Blockers[0], "alpha: task 1.1 is failed") {
				t.Fatal(failed)
			}
			j.add("outside", "")
			j.commit()
			if len(j.strict(1, "outside").Warnings) != 0 {
				t.Fatal("conflict leaked into unrelated scope")
			}
		})
	}
	for _, mode := range []string{"tail", "mutual retirement", "mixed operations", "external", "extra", "mixed leaf", "symmetric"} {
		t.Run(mode, func(t *testing.T) {
			j := ownerFixture(t, binary)
			switch mode {
			case "tail":
				j.add("alpha", a+transfer("Replace", "zeta"))
				j.add("beta", b)
				j.add("zeta", "")
				j.commit()
				sources := map[string]string{"alpha": "beta", "beta": "alpha", "zeta": "alpha"}
				j.pending("", []string{"alpha", "beta", "zeta"}, sources)
				j.pending("zeta", []string{"zeta"}, sources)
			case "mutual retirement", "mixed operations":
				op := "Retire"
				if mode == "mixed operations" {
					op = "Supersede"
				}
				j.add("alpha", transfer(op, "beta"))
				j.add("beta", transfer("Retire", "alpha"))
				j.commit()
				j.pending("", []string{"alpha", "beta"}, map[string]string{"alpha": "beta", "beta": "alpha"})
			case "external":
				j.add("alpha", a)
				j.add("beta", b)
				j.commit()
				writeFile(t, j.root, ".git/info/exclude", "/.walden/specs/delta/\n")
				j.add("delta", b)
				checkStates(t, j.json(0, effects{}, "release", "check", "beta"), "superseded:alpha superseded:alpha")
				blocked := j.json(1, effects{}, "release", "check", "beta", "--strict")
				if blocked.Release.Worktree.InputBinding != "blocked" || len(blocked.Blockers) != 1 || !strings.Contains(blocked.Blockers[0], "delta/requirements.md: missing") {
					t.Fatal(blocked)
				}
				writeFile(t, j.root, ".git/info/exclude", "")
				j.commit()
				checkStates(t, j.strict(0, "beta"), "superseded:alpha superseded:alpha")
				checkStates(t, j.strict(1, ""), "superseded:delta superseded:delta superseded:alpha superseded:alpha pending pending")
			case "extra", "mixed leaf":
				leaves := []ownerLeaf{{ids: "1"}, {ids: "2"}, {ids: "3"}}
				want := "pending pending pending superseded:alpha superseded:alpha"
				if mode == "mixed leaf" {
					leaves = []ownerLeaf{{ids: "1"}, {ids: "2 3"}}
					want = "pending pending superseded:alpha superseded:alpha"
				}
				j.add("alpha", a, leaves...)
				j.add("beta", b)
				j.commit()
				checkStates(t, j.strict(1, ""), want)
			case "symmetric":
				leaves := []ownerLeaf{{ids: "3"}, {ids: "1"}, {ids: "2"}}
				j.add("alpha", a, leaves...)
				j.add("beta", b, leaves...)
				j.commit()
				checkStates(t, j.strict(1, ""), "pending superseded:beta superseded:beta pending superseded:alpha superseded:alpha")
				j.complete("alpha", "1")
				j.complete("beta", "1")
				j.commit()
				r := j.strict(0, "")
				if r.Completion != "complete" || len(r.Warnings) != 0 {
					t.Fatal(r)
				}
				checkStates(t, r, "verified superseded:beta superseded:beta verified superseded:alpha superseded:alpha")
				for _, name := range []string{"alpha", "beta"} {
					if len(j.json(0, effects{}, "trace", name).Trace.Holes) != 0 {
						t.Fatal(name)
					}
				}
				findings := j.json(0, effects{}, "consolidate").Consolidation.Findings
				if len(findings) != 1 || !strings.Contains(findings[0].Message, "reciprocal supersedes") {
					t.Fatal(findings)
				}
			}
		})
	}
}
