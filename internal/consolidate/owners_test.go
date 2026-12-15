package consolidate

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
)

const ownerBody = "### R1 Heading\n1. `R1.AC1` A\n2. `R1.AC2` B\n- `NFR1` Performance\n- `C1` Constraint\n"

func ownerImpact(op, target string) string {
	return "### Impact On Existing Contracts\n| " + op + " | `" + target + "#R1.AC1`, `" + target + "#R1.AC2` |\n"
}

func TestSupersessionIntegrityOwners(t *testing.T) {
	const ac1, ac2, ac3 = "R1.AC1", "R1.AC2", "R1.AC3"
	// Each row specifies the exact grants, in target order. All other tasks are ordinary.
	both := func(source, target, op string) []StatementLink {
		return ParseStatementLinks(source, ownerImpact(op, target))
	}
	ab, ba := both("alpha", "beta", "Supersede"), both("beta", "alpha", "Supersede")
	gb, da := both("gamma", "beta", "Replace"), both("delta", "alpha", "Supersede")
	az, zo := both("alpha", "zeta", "Replace"), both("zeta", "omega", "Replace")
	rb, ra := both("alpha", "beta", "Retire"), both("beta", "alpha", "Retire")
	join := func(groups ...[]StatementLink) []StatementLink { return slices.Concat(groups...) }
	for _, tc := range []struct {
		name, names, extra string
		mixed              bool
		raw, want          []StatementLink
	}{
		{"independent", "alpha beta", "", false, nil, nil},
		{"ring", "alpha beta", "", false, join(ab, ba), nil},
		{"three", "alpha beta gamma", "", false, join(ba, gb, both("alpha", "gamma", "Replace")), nil},
		{"four", "alpha beta gamma delta", "", false, join(ba, gb, both("delta", "gamma", "Replace"), both("alpha", "delta", "Replace")), nil},
		{"tail", "alpha beta zeta", "", false, join(ab, ba, az), nil},
		{"extended", "alpha beta zeta omega", "", false, join(ab, ba, az, zo), nil},
		{"unrelated", "alpha beta gamma", "", false, join(ab, ba), nil},
		{"chain", "alpha beta gamma", "", false, join(gb, ba), join(ba, gb)},
		{"exit", "alpha beta delta", "", false, join(ab, ba, da, da), join(da, ab)},
		{"one", "alpha beta", "alpha", false, join(ab, ba), ab},
		{"mixed", "alpha beta", "alpha", true, join(ab, ba), ab},
		{"symmetric", "alpha beta", "alpha beta", false, join(ab, ba), join(ba, ab)},
		{"partial", "alpha beta", "", false, join(ab[:1], ba[1:]), join(ba[1:], ab[:1])},
		{"retirement", "alpha beta", "", false, ra, ra},
		{"mutual retirement", "alpha beta", "", false, join(ra, rb), nil},
		{"replacement", "alpha beta", "", false, join(both("alpha", "beta", "Replace"), both("beta", "alpha", "Replace")), nil},
		{"mixed operations", "alpha beta", "", false, join(ab, ra), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var snap Snapshot
			bodies := map[string]string{}
			for _, name := range strings.Fields(tc.names) {
				f := approvedFeature(name, fp(name))
				body := ownerBody
				if strings.Contains(tc.extra, name) {
					body += "3. `R1.AC3` C\n"
				}
				bodies[name] = body
				f.Definitions = DefinedIdentifiers(body)
				for _, l := range tc.raw {
					if l.Source == name {
						f.DeclaredLinks = append(f.DeclaredLinks, l)
					}
				}
				snap.Features = append(snap.Features, f)
			}
			var first []Finding
			for pass := range 2 {
				got, findings := EffectiveStatementLinks(snap)
				if !slices.Equal(got, tc.want) {
					t.Fatalf("effective %v want %v", got, tc.want)
				}
				if pass > 0 && !reflect.DeepEqual(first, findings) {
					t.Fatal("unstable diagnostics")
				}
				first = findings
				for i, f := range snap.Features {
					var tasks []*spec.Task
					var want map[string][]StatementLink
					for _, id := range f.Definitions.Criteria {
						if tc.mixed && id == ac3 {
							continue
						}
						task := &spec.Task{ID: id, Requirements: []string{id}}
						if tc.mixed && id == ac2 && f.Name == "alpha" {
							task.Requirements = append(task.Requirements, ac3)
						}
						tasks = append(tasks, task)
						for _, l := range tc.want {
							if l.TargetFeature == f.Name && l.TargetID == id {
								if want == nil {
									want = map[string][]StatementLink{}
								}
								want[id] = append(want[id], l)
							}
						}
					}
					feature := spec.Feature{Name: f.Name, Requirements: spec.Document{Body: bodies[f.Name]}}
					if credits := SupersededTaskLinks(snap, feature, tasks); !reflect.DeepEqual(credits, want) {
						t.Fatalf("%s credits %v want %v", f.Name, credits, want)
					}
					slices.Reverse(snap.Features[i].DeclaredLinks)
				}
				slices.Reverse(snap.Features)
			}
		})
	}
	t.Run("whole leaf", func(t *testing.T) {
		alpha, beta, delta := approvedFeature("alpha", fp("a")), approvedFeature("beta", fp("b")), approvedFeature("delta", fp("d"))
		alpha.Definitions = DefinedIdentifiers(ownerBody)
		beta.Definitions = alpha.Definitions
		delta.Definitions = alpha.Definitions
		c := StatementLink{LinkRetires, "delta", "alpha", "C1"}
		n := StatementLink{LinkSupersedes, "beta", "alpha", "NFR1"}
		beta.DeclaredLinks = []StatementLink{n, ba[0], ba[0], {LinkSupersedes, "beta", "alpha", "R1"}}
		delta.DeclaredLinks = []StatementLink{c, c}
		leaf := func(id, req, covers string) *spec.Task {
			return &spec.Task{ID: id, Requirements: strings.Fields(req), Proof: spec.VerificationSpec{Steps: []spec.VerificationStep{{}, {Covers: strings.Fields(covers)}}}}
		}
		tasks := []*spec.Task{leaf("empty", "", ""), leaf("heading", "R1", ""), leaf("req", ac1, ""), leaf("covers", "", "C1"), leaf("live", ac1, ac2), leaf("other", ac2, ac1), leaf("union", ac1, "C1 NFR1 C1")}
		want := map[string][]StatementLink{"req": {ba[0]}, "covers": {c}, "union": {n, c}}
		got := SupersededTaskLinks(snapshotOf(alpha, beta, delta), spec.Feature{Name: "alpha", Requirements: spec.Document{Body: ownerBody}}, tasks)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("credits %v want %v", got, want)
		}
	})
	t.Run("authority on disk", func(t *testing.T) {
		root := t.TempDir()
		writeRequirements(t, root, "alpha", "approved", ownerImpact("Supersede", "beta")+ownerBody, true)
		writeRequirements(t, root, "beta", "approved", ownerImpact("Replace", "alpha")+ownerBody, true)
		check := func(want int) {
			t.Helper()
			s, err := LoadSnapshot(root)
			if err != nil {
				t.Fatal(err)
			}
			if got := IncomingStatementLinks(s, "beta"); len(got) != want {
				t.Fatalf("beta %v want %d", got, want)
			}
		}
		body := ownerImpact("Supersede", "alpha") + ownerBody
		for _, status := range []string{"draft", "in-review", "approved"} {
			writeRequirements(t, root, "delta", status, body, status != "approved")
			check(0)
		}
		path := filepath.Join(root, ".walden/specs/delta/requirements.md")
		if err := os.WriteFile(path, []byte("malformed"), 0600); err != nil {
			t.Fatal(err)
		}
		check(0)
		for _, row := range []string{"Qualify | `alpha#R1.AC1`", "Replace | `delta#R1.AC1`, `missing#R1.AC1`, `alpha#R1.AC9`", "Retire | `alpha#C1`, `alpha#NFR1`, `alpha#R1`"} {
			writeRequirements(t, root, "delta", "approved", "### Impact On Existing Contracts\n| "+row+" |\n"+ownerBody, true)
			check(0)
		}
		writeRequirements(t, root, "delta", "approved", body, true)
		check(2)
	})
}
