package release

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/spec"
	"github.com/andrearaponi/walden/internal/workflow"
)

func TestReleaseCheckSuperseded(t *testing.T) {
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
		desBody := "# Feature Design\n\n## Architecture\nSimple.\n\n## Options Considered\nOne.\n\n## Simplicity And Elegance Review\nSimple.\n\n## Failure Modes And Tradeoffs\nNone.\n\n## Verification Plan\nTests.\n\n## Requirement Coverage\n\n| Requirement | Covered By |\n| --- | --- |\n| `R1` | Tests |\n| `NFR1` | Tests |\n| `C1` | Tests |\n"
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

	oldReq := "# Requirements Document\n\n## Introduction\n\nOld.\n\n## Requirements\n\n### R1 Old\n\n" +
		"1. `R1.AC1` WHEN called, the system SHALL obey old rule.\n   - Acceptance check: old.\n" +
		"2. `R1.AC2` WHEN called, the system SHALL obey active rule.\n   - Acceptance check: active.\n" +
		"3. `R1.AC3` IF retired, THEN the system SHALL stop.\n   - Acceptance check: retired.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC2`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	oldPlan := "# Implementation Plan\n\n- [ ] 1. Old work\n" +
		"  - [x] 1.1 Superseded completed\n    - Requirements: `R1.AC1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"exit 1\"]\n        covers: [\"R1.AC1\"]\n" +
		"  - [x] 1.2 Active task\n    - Requirements: `R1.AC2`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"echo ok\"]\n        expect_output: \"ok\"\n        covers: [\"R1.AC2\", \"NFR1\", \"C1\"]\n" +
		"  - [ ] 1.3 Superseded pending\n    - Requirements: `R1.AC3`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"exit 1\"]\n        covers: [\"R1.AC3\"]\n"
	writeApproved("old-feat", oldReq, oldPlan)

	succReq := "# Requirements Document\n\n## Introduction\n\nNew.\n\n### Impact On Existing Contracts\n\n" +
		"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
		"| Supersede | `old-feat#R1.AC1` | Replaced. |\n" +
		"| Retire | `old-feat#R1.AC3` | Retired. |\n\n" +
		"## Requirements\n\n### R1 New\n\n1. `R1.AC1` IF triggered, THEN the system SHALL obey new rule.\n   - Acceptance check: new.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC1`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	succPlan := "# Implementation Plan\n\n- [x] 1. New work\n  - [x] 1.1 New task\n    - Requirements: `R1.AC1`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"echo new\"]\n        expect_output: \"new\"\n        covers: [\"R1.AC1\", \"NFR1\", \"C1\"]\n"
	writeApproved("new-feat", succReq, succPlan)

	// Commit old-feat + app.txt, leaving new-feat uncommitted (and ignored-like under .walden) first.
	gitIn(t, root, "add", "app.txt", ".walden/specs/old-feat")
	gitIn(t, root, "commit", "-m", "commit old-feat only")

	// Verify old-feat active task 1.2 (1.1 and 1.3 are skipped as superseded) and commit its ledger.
	if _, err := workflow.Verify(context.Background(), root, "old-feat", false, false, gitRunner); err != nil {
		t.Fatalf("verify old-feat: %v", err)
	}
	gitIn(t, root, "add", ".walden/evidence/old-feat.json")
	gitIn(t, root, "commit", "-m", "commit old-feat ledger")

	// Non-strict release check on old-feat passes (1.1 and 1.3 superseded, 1.2 verified, completion=complete).
	nonStrict, err := ReleaseCheck(context.Background(), root, "old-feat", Options{})
	if err != nil {
		t.Fatalf("non-strict ReleaseCheck: %v", err)
	}
	if !nonStrict.Releasable() || nonStrict.Completion() != CompletionComplete {
		t.Fatalf("non-strict releasable=%t completion=%s blockers=%d features=%+v",
			nonStrict.Releasable(), nonStrict.Completion(), nonStrict.BlockerCount(), nonStrict.Features)
	}
	states := map[string]string{}
	for _, ev := range nonStrict.Features[0].Evidence {
		states[ev.TaskID] = ev.State
	}
	if states["1.1"] != evidence.StateSuperseded || states["1.2"] != evidence.StateVerified || states["1.3"] != evidence.StateSuperseded {
		t.Fatalf("states = %v, want 1.1=superseded 1.2=verified 1.3=superseded", states)
	}

	// Strict release check MUST block because declaring .walden/specs/new-feat/requirements.md is not committed!
	strictBlocked, err := ReleaseCheck(context.Background(), root, "old-feat", Options{Strict: true})
	if err != nil {
		t.Fatalf("strict ReleaseCheck (uncommitted declarer): %v", err)
	}
	if strictBlocked.Releasable() {
		t.Fatal("strict release check passed while declaring new-feat/requirements.md was uncommitted")
	}
	joined := strings.Join(strictBlocked.WorktreeBlockers, "\n")
	if !strings.Contains(joined, ".walden/specs/new-feat/requirements.md") {
		t.Fatalf("strict blockers do not name uncommitted declaring requirements.md:\n%s", joined)
	}

	// Once new-feat is committed at HEAD, strict release check on old-feat passes!
	gitIn(t, root, "add", ".walden/specs/new-feat")
	gitIn(t, root, "commit", "-m", "commit new-feat")
	strictOK, err := ReleaseCheck(context.Background(), root, "old-feat", Options{Strict: true})
	if err != nil {
		t.Fatalf("strict ReleaseCheck (committed declarer): %v", err)
	}
	if !strictOK.Releasable() || strictOK.CommittedInputBinding != "matched" {
		t.Fatalf("strict release check failed after committing declarer: blockers=%v features=%+v", strictOK.WorktreeBlockers, strictOK.Features)
	}
}
