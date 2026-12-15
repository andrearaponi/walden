package release

import (
	"github.com/andrearaponi/walden/internal/workflow"
	"os/exec"
	"strings"
	"testing"
)

func ownershipRepo(t *testing.T) string {
	for _, name := range []string{"git", "sh"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "config", "user.name", "Test")
	gitIn(t, root, "config", "user.email", "test@example.com")
	write(t, root, "source", "example")
	return root
}
func commitOwnership(t *testing.T, root string) {
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-qm", "fixture")
}
func ownerRequirements(op string, targets ...string) string {
	rows := ""
	for _, target := range targets {
		rows += "| " + op + " | `" + target + "#R1.AC1`, `" + target + "#R1.AC2` | Transfer. |\n"
	}
	return strings.Replace(certifiableRequirements(), "## Requirements", "### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n"+rows+"\n## Requirements", 1)
}
func addOwner(t *testing.T, root, name string, targets ...string) {
	addFeature(t, root, name, ownerRequirements("Replace", targets...), certifiableDesign(""), certifiableTasks())
}
func ownershipGate(t *testing.T, root, name string, strict bool) ReleaseReport {
	t.Helper()
	r, err := ReleaseCheck(t.Context(), root, name, Options{Strict: strict})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestSupersessionIntegrityScope(t *testing.T) {
	for _, mode := range []string{"chain", "requirements", "retirement"} {
		t.Run(mode, func(t *testing.T) {
			root := ownershipRepo(t)
			addOwner(t, root, "alpha")
			op, kind := "Replace", "supersedes"
			if mode == "retirement" {
				op, kind = "Retire", "retires"
			}
			req := ownerRequirements(op, "alpha")
			if mode == "requirements" {
				write(t, root, ".walden/specs/beta/requirements.md", req)
				if _, err := workflow.OpenReview(root, "beta", workflow.PhaseRequirements); err != nil {
					t.Fatal(err)
				}
				if _, err := workflow.ApproveReview(root, "beta", workflow.PhaseRequirements); err != nil {
					t.Fatal(err)
				}
			} else {
				addFeature(t, root, "beta", req, certifiableDesign(""), certifiableTasks())
			}
			if mode == "chain" {
				addOwner(t, root, "gamma", "beta")
			}
			commitOwnership(t, root)
			for _, strict := range []bool{false, true} {
				named := ownershipGate(t, root, "alpha", strict)
				if !named.Releasable() || named.Completion() != "complete" || len(named.Features) != 1 || named.Features[0].Feature != "alpha" || len(named.Features[0].Evidence) != 2 {
					t.Fatalf("named %v", named)
				}
				for _, e := range named.Features[0].Evidence {
					if e.State != "superseded" || len(e.SupersededBy) != 1 || e.SupersededBy[0].By != "beta" || e.SupersededBy[0].Kind != kind {
						t.Fatal(e)
					}
				}
				all := ownershipGate(t, root, "", strict)
				owner := all.Features[len(all.Features)-1]
				if all.Releasable() || len(all.WorktreeBlockers) != 0 && !(strict && mode == "requirements") || mode == "requirements" && criterion(t, owner, "chain").Passed || mode != "requirements" && len(owner.Pending) != 2 {
					t.Fatal(all)
				}
			}
		})
	}
}
