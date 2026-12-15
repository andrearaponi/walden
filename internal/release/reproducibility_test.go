package release

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/workflow"
)

func TestReleaseCheckProofWithUntrackedInput(t *testing.T) {
	// Both checkouts will have the same committed spec and ledger. Only the
	// first has the extra file that was present when the proofs ran.
	const extra = "rehearsal-note.txt"
	dirty := gateRepo(t)
	write(t, dirty, extra, "outside the proof commands\n")

	verifyAndCommit := func(root string) {
		t.Helper()
		result, err := workflow.Verify(t.Context(), root, "gate-demo", false, false, shell.NewExecRunner())
		if err != nil || len(result.Outcomes) != 2 || len(result.Failed) != 0 {
			t.Fatalf("verify: %+v, %v", result, err)
		}
		gitIn(t, root, "add", "--", ".walden/evidence/gate-demo.json")
		gitIn(t, root, "-c", "user.name=Gate", "-c", "user.email=gate@example.invalid",
			"commit", "-qm", "refresh evidence")
	}
	verifyAndCommit(dirty)
	clean := filepath.Join(t.TempDir(), "checkout")
	gitIn(t, dirty, "clone", "-q", "--no-hardlinks", dirty, clean)

	check := func(root string, strict bool, state string) ReleaseReport {
		t.Helper()
		r, err := ReleaseCheck(t.Context(), root, "gate-demo", Options{Strict: strict})
		if err != nil || len(r.Features) != 1 || len(r.Features[0].Evidence) != 2 {
			t.Fatalf("release check: %+v, %v", r, err)
		}
		if strict && r.CommittedInputBinding != "matched" {
			t.Fatalf("expected committed inputs, got %+v", r)
		}
		for _, task := range r.Features[0].Evidence {
			if task.State != state {
				t.Fatalf("want %s, got %+v", state, task)
			}
		}
		return r
	}
	for _, strict := range []bool{false, true} {
		local := check(dirty, strict, evidence.StateVerified)
		if local.Releasable() || len(local.WorktreeBlockers) != 1 || !strings.Contains(local.WorktreeBlockers[0], extra) {
			t.Fatalf("untracked file must block even with current evidence: %+v", local)
		}

		replay := check(clean, strict, evidence.StateStaleCode)
		if replay.CertifiedCommit == "" || replay.CertifiedCommit != local.CertifiedCommit ||
			replay.Releasable() || len(replay.WorktreeBlockers) != 0 || criterion(t, replay.Features[0], "evidence").Passed {
			t.Fatalf("same commit must block on stale evidence in a clean checkout: %+v", replay)
		}
	}

	verifyAndCommit(clean)
	if fresh := check(clean, true, evidence.StateVerified); !fresh.Releasable() {
		t.Fatalf("proofs refreshed on the clean checkout: %+v", fresh)
	}
}
