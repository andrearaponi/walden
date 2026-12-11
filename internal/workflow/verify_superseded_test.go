package workflow

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

type cmdMapRunner struct {
	responses map[string]shell.Response
	calls     []string
}

func (r *cmdMapRunner) Run(_ context.Context, name string, _ ...string) (shell.Response, error) {
	r.calls = append(r.calls, name)
	if resp, ok := r.responses[name]; ok {
		return resp, nil
	}
	return shell.Response{ExitCode: 0}, nil
}

func gitRunIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestSelectProofsSuperseded(t *testing.T) {
	entries := []evidence.TaskEvidence{
		{TaskID: "1", State: evidence.StateSuperseded, SupersededBy: []evidence.ContractLink{{Kind: "supersedes", By: "succ"}}},
		{TaskID: "2", State: evidence.StateVerified},
		{TaskID: "3", State: evidence.StateStaleCode},
	}
	for _, all := range []bool{false, true} {
		got := SelectProofs(entries, all, "", false)
		if !reflect.DeepEqual(got.Superseded, []string{"1"}) {
			t.Errorf("all=%t: Superseded = %v, want [1]", all, got.Superseded)
		}
		for _, id := range got.Run {
			if id == "1" {
				t.Errorf("all=%t: superseded task 1 was selected to run: %+v", all, got)
			}
		}
	}
}

func setupSupersededRepo(t *testing.T, approveSuccessor bool) string {
	t.Helper()
	root := t.TempDir()
	gitRunIn(t, root, "init", "-b", "main")
	gitRunIn(t, root, "config", "user.name", "Test")
	gitRunIn(t, root, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeApprovedFeature := func(name, reqBody, planBody string) {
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

	oldReq := "# Requirements Document\n\n## Introduction\n\nOld.\n\n## Requirements\n\n### R1 Old\n\n" +
		"1. `R1.AC1` The system SHALL obey old rule.\n   - Acceptance check: old rule.\n" +
		"2. `R1.AC2` The system SHALL keep active rule.\n   - Acceptance check: active rule.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC2`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	oldPlan := "# Implementation Plan\n\n- [x] 1. Old work\n" +
		"  - [x] 1.1 Obsolete task\n    - Requirements: `R1.AC1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"obsolete-cmd\"]\n        covers: [\"R1.AC1\"]\n" +
		"  - [x] 1.2 Active task\n    - Requirements: `R1.AC2`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"active-cmd\"]\n        covers: [\"R1.AC2\", \"NFR1\", \"C1\"]\n"
	writeApprovedFeature("old-feat", oldReq, oldPlan)

	ledger := evidence.Document{
		SchemaVersion: evidence.SchemaVersion,
		Feature:       "old-feat",
		Tasks: map[string]evidence.Record{
			"1.1": {CodeIdentity: "sha256:stale", Result: evidence.ResultPassed, Execution: &evidence.ExecutionFacts{Origin: "verify", Policy: evidence.VerifyPolicy, AssertionResult: "passed", Integrity: "pure"}},
			"1.2": {CodeIdentity: "sha256:stale", Result: evidence.ResultPassed, Execution: &evidence.ExecutionFacts{Origin: "verify", Policy: evidence.VerifyPolicy, AssertionResult: "passed", Integrity: "pure"}},
		},
	}
	if err := evidence.Save(root, ledger); err != nil {
		t.Fatal(err)
	}

	succReq := "# Requirements Document\n\n## Introduction\n\nNew.\n\n### Impact On Existing Contracts\n\n" +
		"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
		"| Supersede | `old-feat#R1.AC1` | Replaced by new rule. |\n\n" +
		"## Requirements\n\n### R1 New\n\n1. `R1.AC1` The system SHALL obey new rule.\n   - Acceptance check: new rule.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC1`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	succPlan := "# Implementation Plan\n\n- [ ] 1. New work\n  - [ ] 1.1 New task\n    - Requirements: `R1.AC1`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"new-cmd\"]\n        covers: [\"R1.AC1\", \"NFR1\", \"C1\"]\n"
	if approveSuccessor {
		writeApprovedFeature("new-feat", succReq, succPlan)
	} else {
		reqPath := filepath.Join(root, ".walden", "specs", "new-feat", "requirements.md")
		if err := spec.SaveDocument(spec.Document{Path: reqPath, Fields: map[string]string{"status": "draft", "last_modified": "2026-12-01T00:00:00Z"}, Body: succReq}); err != nil {
			t.Fatal(err)
		}
	}

	gitRunIn(t, root, "add", "-A")
	gitRunIn(t, root, "commit", "-m", "initial")
	return root
}

func TestVerifySkipsSuperseded(t *testing.T) {
	root := setupSupersededRepo(t, true)
	beforeLedger, err := os.ReadFile(evidence.DocumentPath(root, "old-feat"))
	if err != nil {
		t.Fatal(err)
	}
	for _, all := range []bool{false, true} {
		runner := &cmdMapRunner{responses: map[string]shell.Response{
			"active-cmd":   {ExitCode: 0, Stdout: "ok"},
			"obsolete-cmd": {ExitCode: 1, Stderr: "boom"},
		}}
		res, err := Verify(context.Background(), root, "old-feat", all, true, runner)
		if err != nil {
			t.Fatalf("all=%t verify error: %v", all, err)
		}
		if len(res.Failed) != 0 {
			t.Fatalf("all=%t failed = %v, want none", all, res.Failed)
		}
		for _, call := range runner.calls {
			if call == "obsolete-cmd" {
				t.Fatalf("all=%t: obsolete-cmd was executed for superseded task 1.1", all)
			}
		}
		if len(res.Superseded) != 1 || res.Superseded[0].TaskID != "1.1" {
			t.Fatalf("all=%t Superseded = %+v, want [1.1]", all, res.Superseded)
		}
	}
	afterLedger, _ := os.ReadFile(evidence.DocumentPath(root, "old-feat"))
	if string(beforeLedger) != string(afterLedger) {
		t.Fatal("verify --check modified the ledger")
	}
}

func TestVerifyRefusesSupersededTask(t *testing.T) {
	root := setupSupersededRepo(t, true)
	runner := &cmdMapRunner{}
	_, err := VerifyTask(context.Background(), root, "old-feat", "1.1", false, runner)
	if err == nil {
		t.Fatal("VerifyTask accepted a superseded task, want refusal")
	}
	if !strings.Contains(err.Error(), `task "1.1" is superseded`) || !strings.Contains(err.Error(), "new-feat") {
		t.Fatalf("unexpected refusal message: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("runner was called on refused superseded task: %+v", runner.calls)
	}
}

func TestVerifyPortfolioSuperseded(t *testing.T) {
	root := setupSupersededRepo(t, true)
	runner := &cmdMapRunner{responses: map[string]shell.Response{"active-cmd": {ExitCode: 0, Stdout: "ok"}}}
	if _, err := Verify(context.Background(), root, "old-feat", false, false, runner); err != nil {
		t.Fatal(err)
	}

	portfolioRunner := &cmdMapRunner{responses: map[string]shell.Response{"obsolete-cmd": {ExitCode: 1, Stderr: "boom"}}}
	res, err := VerifyPortfolio(context.Background(), root, false, false, portfolioRunner, PortfolioOptions{})
	if err != nil {
		t.Fatalf("VerifyPortfolio: %v", err)
	}
	if len(portfolioRunner.calls) != 0 {
		t.Fatalf("portfolio ran commands when only superseded/verified tasks remained: %+v", portfolioRunner.calls)
	}
	for _, f := range res.Features {
		if f.Name == "old-feat" {
			if f.Outcome != OutcomeNothingToVerify {
				t.Fatalf("old-feat outcome = %q, want %q", f.Outcome, OutcomeNothingToVerify)
			}
			if len(f.Result.Superseded) != 1 || f.Result.Superseded[0].TaskID != "1.1" {
				t.Fatalf("old-feat superseded = %+v, want [1.1]", f.Result.Superseded)
			}
		}
	}
}
