package adopt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

func TestAdoptRequirementsSaveAuthority(t *testing.T) {
	for _, failure := range []string{"requirements.md", "design.md", "none", "changed-body"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			gitIn(t, root, "init", "-q")
			for key, value := range map[string]string{"user.name": "Test", "user.email": "test@example.invalid", "core.fsmonitor": "false", "core.untrackedCache": "false", "gc.auto": "0", "maintenance.auto": "false"} {
				gitIn(t, root, "config", key, value)
			}
			preFingerprintDocs(t, root, "aaa-owner")
			owner, err := spec.LoadFeature(root, "aaa-owner")
			if err != nil {
				t.Fatal(err)
			}
			owner.Requirements.Body += "\n### R1 Owner\n1. `R1.AC1` The system SHALL retain an obligation.\n\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Retire | `zzz-old#R1.AC1` | Independent retirement. |\n"
			if err := spec.SaveDocument(owner.Requirements); err != nil {
				t.Fatal(err)
			}
			sealedDocs(t, root, "zzz-old", true)
			target, err := spec.LoadFeature(root, "zzz-old")
			if err != nil {
				t.Fatal(err)
			}
			target.Requirements.Body += "\n### R1 Old\n1. `R1.AC1` The system SHALL do old work.\n"
			target.Tasks.Body = strings.ReplaceAll(target.Tasks.Body, "`R1`", "`R1.AC1`")
			target.Requirements.Fields["approved_fingerprint"] = spec.Fingerprint(target.Requirements.Path, target.Requirements.Body)
			target.Design.Fields["source_requirements_fingerprint"] = target.Requirements.Fields["approved_fingerprint"]
			target.Tasks.Fields["approved_fingerprint"] = spec.Fingerprint(target.Tasks.Path, target.Tasks.Body)
			for _, doc := range []spec.Document{target.Requirements, target.Design, target.Tasks} {
				if err := spec.SaveDocument(doc); err != nil {
					t.Fatal(err)
				}
			}
			gitIn(t, root, "add", ".")
			gitIn(t, root, "commit", "-qm", "Synthetic save transition")
			original := saveSealedDocument
			defer func() { saveSealedDocument = original }()
			savedRequirements := 0
			saveSealedDocument = func(document spec.Document) error {
				if strings.Contains(document.Path, "aaa-owner") && filepath.Base(document.Path) == failure {
					// Force a real atomic-rename failure after the sealer's safety reload,
					// independent of euid/capabilities and filesystem permission behavior.
					if err := os.Remove(document.Path); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(document.Path, 0755); err != nil {
						t.Fatal(err)
					}
				}
				err := original(document)
				if err == nil && strings.Contains(document.Path, "aaa-owner") && filepath.Base(document.Path) == "requirements.md" {
					savedRequirements++
				}
				return err
			}
			runner := shell.NewExecRunner()
			options := ApplyOptions{}
			if failure == "changed-body" {
				options.FeatureStarted = func(name string, _, _ int) {
					if name != "aaa-owner" {
						return
					}
					// Simulate different bytes at the sealer's required safety
					// reload. A cached acquisition body would grant a wrong skip.
					current, err := spec.LoadFeature(root, name)
					if err != nil {
						t.Fatal(err)
					}
					current.Requirements.Body = strings.ReplaceAll(current.Requirements.Body, "| Retire |", "| Qualify |")
					if err := spec.SaveDocument(current.Requirements); err != nil {
						t.Fatal(err)
					}
				}
			}
			report, err := ApplyWithOptions(context.Background(), root, "", runner, options)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Features) != 2 {
				t.Fatalf("features=%+v", report.Features)
			}
			ownerResult, oldResult := report.Features[0], report.Features[1]
			if ownerResult.Name != "aaa-owner" || oldResult.Name != "zzz-old" {
				t.Fatalf("order=%+v", report.Features)
			}
			switch failure {
			case "requirements.md":
				if savedRequirements != 0 || report.Totals.Errors != 1 || len(ownerResult.SealedDocs) != 0 || len(oldResult.Verified) != 1 {
					t.Fatalf("failed requirements granted authority: %+v", report)
				}
			case "design.md":
				if savedRequirements != 1 || report.Totals.Errors != 1 || !reflect.DeepEqual(ownerResult.SealedDocs, []string{"requirements.md"}) || len(oldResult.Verified) != 0 {
					t.Fatalf("successful requirements lost after later failure: %+v", report)
				}
			case "changed-body":
				if savedRequirements != 1 || report.Totals.Errors != 0 || len(oldResult.Verified) != 1 {
					t.Fatalf("cached acquisition body used instead of saved requirements: %+v", report)
				}
			case "none":
				if savedRequirements != 1 || report.Totals.Errors != 0 || len(oldResult.Verified) != 0 {
					t.Fatalf("successful seal not visible: %+v", report)
				}
			}
			t.Logf("failure=%s requirements saved=%d old verified=%v owner error=%s", failure, savedRequirements, oldResult.Verified, ownerResult.Error)
			if ownerResult.Workload.Available && oldResult.Workload.Tasks != 1 {
				t.Fatal(fmt.Sprintf("initial workload changed: %+v", report))
			}
		})
	}
}
