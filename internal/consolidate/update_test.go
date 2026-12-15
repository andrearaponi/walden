package consolidate

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
)

func updateDocument(name, body string, approved bool) spec.Document {
	path := name + "/requirements.md"
	status := "draft"
	if approved {
		status = "approved"
	}
	return spec.Document{Path: path, Body: body, Status: status, ApprovedFingerprint: spec.Fingerprint(path, body)}
}

// A fresh construction is an independent lifecycle oracle: incremental updates
// must preserve every resolution, including anchors lost when new candidates
// become effective and support gained/lost several hops away.
func TestLinkIndexUpdates(t *testing.T) {
	rng := rand.New(rand.NewSource(1841))
	for iteration := 0; iteration < 300; iteration++ {
		const n = 7
		docs := make([]spec.Document, n)
		for i := range docs {
			name := fmt.Sprintf("feature-%d", i)
			body := ownerBody
			for j := 0; j < n; j++ {
				if rng.Intn(5) == 0 {
					body += ownerImpact([]string{"Supersede", "Retire", "Qualify"}[rng.Intn(3)], fmt.Sprintf("feature-%d", j))
				}
			}
			docs[i] = updateDocument(name, body, rng.Intn(2) == 0)
		}
		snapshot := func() Snapshot {
			var s Snapshot
			for i, doc := range docs {
				s.Features = append(s.Features, projectDocument(fmt.Sprintf("feature-%d", i), doc))
			}
			return s
		}
		idx := NewLinkIndex(snapshot())
		for step := 0; step < 12; step++ {
			i := rng.Intn(n)
			name := fmt.Sprintf("feature-%d", i)
			body := docs[i].Body
			// Exercise actual body/definition changes too: the sealer safely reloads
			// the saved document rather than assuming it equals acquisition's bytes.
			if step%3 == 0 {
				body = ownerBody + ownerImpact("Replace", fmt.Sprintf("feature-%d", rng.Intn(n)))
			}
			if step%4 == 0 {
				body += "3. `R1.AC3` extra anchor\n"
			}
			if step%5 == 0 {
				// Dropping a claimed criterion must revalidate its dependents.
				body = strings.Replace(body, "2. `R1.AC2` B\n", "", 1)
			}
			docs[i] = updateDocument(name, body, rng.Intn(4) != 0)
			builds, updates := 0, 0
			previous := snapshotWork
			snapshotWork = func(op, _ string) {
				if op == "index-build" {
					builds++
				}
				if op == "index-update" {
					updates++
				}
			}
			idx.UpdateRequirements(name, docs[i])
			snapshotWork = previous
			if builds != 0 || updates != 1 {
				t.Fatalf("delta rebuilt index: builds=%d updates=%d", builds, updates)
			}
			fresh := NewLinkIndex(snapshot())
			for target := 0; target < n; target++ {
				name := fmt.Sprintf("feature-%d", target)
				if got, want := idx.For(name), fresh.For(name); !reflect.DeepEqual(got, want) {
					t.Fatalf("iteration %d step %d target %s\ngot=%+v\nwant=%+v", iteration, step, name, got, want)
				}
			}
		}
	}
}

func TestLinkIndexUpdateTransitiveSupport(t *testing.T) {
	docs := []spec.Document{
		updateDocument("alpha", ownerBody+ownerImpact("Supersede", "beta"), true),
		updateDocument("beta", ownerBody+ownerImpact("Supersede", "alpha")+ownerImpact("Supersede", "tail"), true),
		updateDocument("terminal", ownerBody+ownerImpact("Supersede", "alpha"), false),
		updateDocument("tail", ownerBody, true),
	}
	var snapshot Snapshot
	for i, name := range []string{"alpha", "beta", "terminal", "tail"} {
		snapshot.Features = append(snapshot.Features, projectDocument(name, docs[i]))
	}
	idx := NewLinkIndex(snapshot)
	if len(idx.For("tail").Incoming) != 0 {
		t.Fatal("closed ring must not own the tail")
	}
	docs[2] = updateDocument("terminal", docs[2].Body, true)
	idx.UpdateRequirements("terminal", docs[2])
	if len(idx.For("tail").Incoming) == 0 {
		t.Fatal("successful terminal seal did not restore transitive support")
	}
	docs[2] = updateDocument("terminal", docs[2].Body, false)
	idx.UpdateRequirements("terminal", docs[2])
	if len(idx.For("tail").Incoming) != 0 {
		t.Fatal("stale transitive support survived authority loss")
	}
}
