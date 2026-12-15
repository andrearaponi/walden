package e2e

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/output"
)

func (j journey) complete(name, ids string) {
	for _, id := range strings.Fields(ids) {
		j.json(0, effects{proofs: name + "-" + id, writes: "specs/" + name + "/tasks.md " + ledgerRel(name), probe: true}, "task", "complete", name, "1."+id)
	}
}
func (j journey) records(name string) map[string]any {
	return ledgerFile(j.t, j.root, name)["tasks"].(map[string]any)
}

func (j journey) states(name string, want ...string) {
	j.t.Helper()
	r := j.json(0, effects{probe: true}, "evidence", "status", name)
	plain := j.text(0, effects{probe: true}, "evidence", "status", name)
	if len(r.Evidence) != len(want) {
		j.t.Fatal(r)
	}
	counts := map[string]int{}
	for i, w := range want {
		parts := strings.Fields(w)
		e := r.Evidence[i]
		id := fmt.Sprint("1.", i+1)
		if e.TaskID != id || e.State != parts[0] || !strings.Contains(plain, "- "+id+": "+parts[0]) {
			j.t.Fatalf("%s want %s; got %s", id, w, plain)
		}
		counts[e.State]++
		if len(parts) > 1 {
			if len(e.SupersededBy) != 1 || e.SupersededBy[0].By != parts[1] || e.SupersededBy[0].Kind != "supersedes" || !strings.Contains(plain, "superseded by "+parts[1]) {
				j.t.Fatal(e, plain)
			}
		} else if e.SupersededBy != nil {
			j.t.Fatal(e)
		}
	}
	for state, n := range counts {
		if !strings.Contains(r.Summary, fmt.Sprintf("%d %s", n, state)) || !strings.Contains(plain, r.Summary) {
			j.t.Fatal(counts, plain)
		}
	}
}
func checkAttempt(t *testing.T, ev []output.EvidenceStatus, id, state string) {
	t.Helper()
	if len(ev) != 1 || ev[0].TaskID != id || ev[0].State != state || ev[0].Passed == nil || !*ev[0].Passed {
		t.Fatal(ev)
	}
}
func TestSupersessionIntegritySelection(t *testing.T) {
	binary := ownerCLI(t)
	a, b := transfer("Replace", "beta"), transfer("Replace", "alpha")
	t.Run("regression and delivery", func(t *testing.T) {
		j := ownerFixture(t, binary)
		j.add("alpha", a, ownerLeaf{ids: "1"}, ownerLeaf{ids: "2", delivery: true})
		j.commit()
		j.complete("alpha", "1 2")
		j.add("old", "", ownerLeaf{ids: "1"})
		j.complete("old", "1")
		j.add("beta", b)
		j.add("prefix", "")
		j.add("owner", transfer("Replace", "old", "1")+transfer("Replace", "prefix", "1"))
		j.commit()
		original := j.records("alpha")
		if len(original) != 2 || original["1.1"].(map[string]any)["result"] != "passed" || original["1.2"].(map[string]any)["attestation"] == nil {
			t.Fatal(original)
		}
		j.states("alpha", "verified", "delivered")
		j.states("old", "superseded owner")
		j.states("beta", "pending", "pending")
		for name, want := range map[string]string{"prefix": "1.2", "beta": "1.1", "alpha": "", "old": ""} {
			r := j.json(0, effects{}, "task", "status", name)
			if want != "" && (r.Task == nil || r.Task.ID != want) || strings.Contains(strings.Join(r.Warnings, " "), "not verified") {
				t.Fatal(r)
			}
		}
		for _, tc := range []struct{ name, reason string }{{"old", "superseded by owner"}, {"beta", "not completed"}} {
			r := j.json(1, effects{}, "verify", tc.name, "--task", "1.1")
			if !strings.Contains(r.Summary, tc.reason) {
				t.Fatal(r)
			}
		}
		skipped := j.json(0, effects{probe: true}, "verify", "old", "--all", "--check")
		if len(skipped.Superseded) != 1 || skipped.Superseded[0].TaskID != "1.1" || skipped.Superseded[0].Links[0].By != "owner" || len(skipped.Evidence) != 0 {
			t.Fatal(skipped)
		}
		selected := j.json(0, effects{proofs: "alpha-1", probe: true}, "verify", "alpha", "--task", "1.1", "--check")
		checkAttempt(t, selected.Evidence, "1.1", "verified")
		for _, stale := range []bool{false, true} {
			if stale {
				writeFile(t, j.root, "src.txt", "changed")
				j.commit()
				j.states("alpha", "stale-code", "delivered")
				r := j.json(0, effects{}, "task", "status", "alpha")
				warnings := strings.Join(r.Warnings, " ")
				if !strings.Contains(warnings, "1 completed task(s) not verified") || !strings.Contains(warnings, "1.1 (stale-code)") || strings.Contains(warnings, "1.2 (") {
					t.Fatal(r)
				}
			}
			for _, scope := range []string{"alpha", ""} {
				for _, force := range []bool{false, true} {
					args := append([]string{"verify"}, strings.Fields(scope)...)
					if force {
						args = append(args, "--all")
					}
					want := effects{probe: true}
					if force || stale {
						want.proofs = "alpha-1"
					}
					r := j.json(0, want, append(args, "--check")...)
					ev, kept := r.Evidence, r.Kept
					if scope == "" {
						f := portfolioFeature(t, r, "alpha")
						ev, kept = f.Evidence, f.Kept
						for _, name := range []string{"old", "prefix"} {
							skip := portfolioFeature(t, r, name)
							if len(skip.Evidence) != 0 || len(skip.Superseded) != 1 || skip.Superseded[0].TaskID != "1.1" || len(skip.Superseded[0].Links) != 1 || skip.Superseded[0].Links[0].By != "owner" {
								t.Fatal(skip)
							}
						}
					}
					if len(kept) != 1 || kept[0].TaskID != "1.2" {
						t.Fatal(r)
					}
					if want.proofs != "" {
						checkAttempt(t, ev, "1.1", "verified")
					} else if len(ev) != 0 {
						t.Fatal(ev)
					}
				}
			}
		}
		for _, scope := range []string{"alpha", ""} {
			clone := j
			clone.root = copyRepo(t, j.root)
			r := clone.json(0, effects{proofs: "alpha-1", writes: ledgerRel("alpha"), probe: true}, append([]string{"verify"}, strings.Fields(scope)...)...)
			ev := r.Evidence
			if scope == "" {
				ev = portfolioFeature(t, r, "alpha").Evidence
			}
			checkAttempt(t, ev, "1.1", "verified")
			now := clone.records("alpha")
			if len(now) != 2 || !reflect.DeepEqual(now["1.2"], original["1.2"]) || reflect.DeepEqual(now["1.1"], original["1.1"]) || now["1.1"].(map[string]any)["result"] != "passed" {
				t.Fatal(now)
			}
			clone.states("alpha", "verified", "delivered")
		}
	})
	t.Run("adoption", func(t *testing.T) {
		j := ownerFixture(t, binary)
		j.add("alpha", a, ownerLeaf{ids: "1", done: true}, ownerLeaf{ids: "2"})
		j.add("beta", b)
		j.add("old", "", ownerLeaf{ids: "1", done: true})
		j.add("owner", transfer("Replace", "old", "1"))
		j.commit()
		plan := j.json(0, effects{}, "adopt").Adoption
		f := plan.Features[0]
		if f.Class != "re-prove" || f.ReproveCount != 1 || *f.Workload.Tasks != 1 || *f.Workload.Steps != 1 || plan.Workload.AssessedSteps != 1 || len(f.Evidence) != 2 || f.Evidence[0].State != "unrecorded" || f.Evidence[1].State != "pending" {
			t.Fatal(f)
		}
		only := j.json(0, effects{}, "adopt", "old").Adoption.Features[0]
		if only.Class != "complete" || only.ReproveCount != 0 || only.Evidence[0].State != "superseded" {
			t.Fatal(only)
		}
		run := j.json(0, effects{proofs: "alpha-1", writes: ledgerRel("alpha"), probe: true}, "adopt", "--apply").Adoption.Features[0]
		if !slices.Equal(run.Verified, []string{"1.1"}) || run.EvidencePersisted == nil || !*run.EvidencePersisted {
			t.Fatal(run)
		}
		checkAttempt(t, run.Evidence, "1.1", "verified")
		records := j.records("alpha")
		if len(records) != 1 || records["1.1"].(map[string]any)["result"] != "passed" {
			t.Fatal(records)
		}
		j.states("alpha", "verified", "pending")
		if j.json(0, effects{}, "adopt", "alpha").Adoption.Features[0].Class != "complete" {
			t.Fatal("still selected")
		}
	})
}
