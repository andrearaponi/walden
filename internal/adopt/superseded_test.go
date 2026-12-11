package adopt

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
	"github.com/andrearaponi/walden/internal/testutil"
)

func TestAdoptSkipsSuperseded(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-b", "main")
	gitIn(t, root, "config", "user.name", "Test")
	gitIn(t, root, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeApproved := func(name, reqBody, planBody string) {
		dir := filepath.Join(root, ".walden", "specs", name)
		reqPath := filepath.Join(dir, "requirements.md")
		desPath := filepath.Join(dir, "design.md")
		tskPath := filepath.Join(dir, "tasks.md")
		reqFP := spec.Fingerprint(reqPath, reqBody)
		desBody := "# Feature Design\n\n## Architecture\nSimple.\n\n## Options Considered\nOne.\n\n## Simplicity And Elegance Review\nSimple.\n\n## Failure Modes And Tradeoffs\nNone.\n\n## Verification Plan\nTests.\n\n## Requirement Coverage\n\n| Requirement | Covered By |\n| --- | --- |\n| `R1` | Tests |\n"
		desFP := spec.Fingerprint(desPath, desBody)
		tskFP := spec.Fingerprint(tskPath, planBody)
		now := "2026-12-01T00:00:00Z"
		for _, doc := range []spec.Document{
			{Path: reqPath, Fields: map[string]string{"status": "approved", "approved_at": now, "last_modified": now, "approved_fingerprint": reqFP}, Body: reqBody},
			{Path: desPath, Fields: map[string]string{"status": "approved", "approved_at": now, "last_modified": now, "approved_fingerprint": desFP, "source_requirements_approved_at": now, "source_requirements_fingerprint": reqFP}, Body: desBody},
			{Path: tskPath, Fields: map[string]string{"status": "approved", "approved_at": now, "last_modified": now, "approved_fingerprint": tskFP, "source_design_approved_at": now, "source_design_fingerprint": desFP}, Body: planBody},
		} {
			if err := spec.SaveDocument(doc); err != nil {
				t.Fatal(err)
			}
		}
	}

	oldReq := "# Requirements Document\n\n## Introduction\n\nOld.\n\n## Requirements\n\n### R1 Old\n\n1. `R1.AC1` The system SHALL do old.\n   - Acceptance check: old.\n"
	oldPlan := "# Implementation Plan\n\n- [x] 1. Old work\n  - [x] 1.1 Old task\n    - Requirements: `R1.AC1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"obsolete-cmd\"]\n        covers: [\"R1.AC1\"]\n"
	writeApproved("old-feat", oldReq, oldPlan)

	newReq := "# Requirements Document\n\n## Introduction\n\nNew.\n\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Retire | `old-feat#R1.AC1` | Retired. |\n\n## Requirements\n\n### R1 New\n\n1. `R1.AC1` The system SHALL do new.\n   - Acceptance check: new.\n"
	newPlan := "# Implementation Plan\n\n- [ ] 1. New work\n  - [ ] 1.1 New task\n    - Requirements: `R1.AC1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"new-cmd\"]\n        covers: [\"R1.AC1\"]\n"
	writeApproved("new-feat", newReq, newPlan)
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-m", "init")

	report, err := Plan(context.Background(), root, "old-feat")
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if len(report.Features) != 1 || report.Features[0].Class != ClassComplete || report.Features[0].ReproveCount != 0 {
		t.Fatalf("plan for fully superseded feature = %+v, want complete with 0 reprove", report.Features)
	}

	runner := testutil.NewFakeRunner(testutil.Response{ExitCode: 1, Stderr: "boom"})
	_, feature := applyTo(t, root, "old-feat", runner)
	if feature.Class != ClassComplete || len(runner.Calls()) != 0 {
		t.Fatalf("apply ran proofs on superseded feature: class=%s calls=%+v", feature.Class, runner.Calls())
	}
}
