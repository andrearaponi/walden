package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/spec"
)

func gitInApp(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeApprovedPlan(t *testing.T, root, name, reqBody, planBody string) {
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
func setupAppSupersededRepo(t *testing.T, commitSuccessor bool) string {
	t.Helper()
	root := t.TempDir()
	t.Chdir(root)
	gitInApp(t, root, "init", "-b", "main")
	gitInApp(t, root, "config", "user.name", "Test")
	gitInApp(t, root, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeApproved := func(name, req, plan string) { writeApprovedPlan(t, root, name, req, plan) }
	oldReq := "# Requirements Document\n\n## Introduction\n\nOld.\n\n## Requirements\n\n### R1 Old\n\n" +
		"1. `R1.AC1` WHEN called, the system SHALL obey old rule.\n   - Acceptance check: old rule.\n" +
		"2. `R1.AC2` WHEN called, the system SHALL obey active rule.\n   - Acceptance check: active rule.\n" +
		"3. `R1.AC3` IF retired, THEN the system SHALL stop.\n   - Acceptance check: retired.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC2`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	oldPlan := "# Implementation Plan\n\n- [ ] 1. Old work\n" +
		"  - [x] 1.1 Superseded completed task\n    - Requirements: `R1.AC1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"exit 1\"]\n        covers: [\"R1.AC1\"]\n" +
		"  - [x] 1.2 Active task\n    - Requirements: `R1.AC2`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"echo ok\"]\n        expect_output: \"ok\"\n        covers: [\"R1.AC2\", \"NFR1\", \"C1\"]\n" +
		"  - [ ] 1.3 Superseded unchecked task\n    - Requirements: `R1.AC3`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"exit 1\"]\n        covers: [\"R1.AC3\"]\n"
	writeApproved("old-feat", oldReq, oldPlan)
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
	gitInApp(t, root, "add", "-A")
	gitInApp(t, root, "commit", "-m", "commit old-feat")

	succReq := "# Requirements Document\n\n## Introduction\n\nNew.\n\n### Impact On Existing Contracts\n\n" +
		"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
		"| Supersede | `old-feat#R1.AC1` | Replaced. |\n" +
		"| Retire | `old-feat#R1.AC3` | Retired. |\n\n" +
		"## Requirements\n\n### R1 New\n\n1. `R1.AC1` IF triggered, THEN the system SHALL obey new rule.\n   - Acceptance check: new.\n\n" +
		"## Non-Functional Requirements\n\n- `NFR1` Fast (bridged by `R1.AC1`).\n\n## Constraints And Dependencies\n\n- `C1` Stdlib.\n\n## Out Of Scope\n\n- None.\n"
	succPlan := "# Implementation Plan\n\n- [x] 1. New work\n  - [x] 1.1 New task\n    - Requirements: `R1.AC1`, `NFR1`, `C1`\n    - Design: Architecture\n    - Verification:\n      - command: [\"sh\", \"-c\", \"echo new\"]\n        expect_output: \"new\"\n        covers: [\"R1.AC1\", \"NFR1\", \"C1\"]\n"
	writeApproved("new-feat", succReq, succPlan)
	if commitSuccessor {
		gitInApp(t, root, "add", "-A")
		gitInApp(t, root, "commit", "-m", "commit new-feat")
	}
	return root
}

func TestVerifySupersededCLI(t *testing.T) {
	setupAppSupersededRepo(t, true)

	jOut, jErr, jCode := runCommand(t, []string{"verify", "old-feat", "--check", "--json"})
	if jCode != 0 {
		t.Fatalf("verify --check --json exited %d: %s%s", jCode, jOut, jErr)
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(jOut), &env); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, jOut)
	}
	res := env["result"].(map[string]any)
	sup, ok := res["superseded"].([]any)
	if !ok || len(sup) != 2 {
		t.Fatalf("result.superseded = %#v, want 2 entries (1.1 and 1.3)", res["superseded"])
	}

	tOut, tErr, tCode := runCommand(t, []string{"verify", "old-feat", "--check"})
	if tCode != 0 {
		t.Fatalf("verify --check exited %d: %s%s", tCode, tOut, tErr)
	}
	if !strings.Contains(tOut, "2 superseded") || !strings.Contains(tOut, "Superseded:") || !strings.Contains(tOut, "new-feat") {
		t.Fatalf("verify text missing superseded summary/line:\n%s", tOut)
	}

	rOut, rErr, rCode := runCommand(t, []string{"verify", "old-feat", "--task", "1.1"})
	if rCode == 0 || !strings.Contains(rOut+rErr, "superseded") || !strings.Contains(rOut+rErr, "new-feat") {
		t.Fatalf("verify --task 1.1: code=%d stdout=%q stderr=%q", rCode, rOut, rErr)
	}

	pOut, pErr, pCode := runCommand(t, []string{"verify", "--check", "--json"})
	if pCode != 0 {
		t.Fatalf("portfolio verify --check --json exited %d: %s%s", pCode, pOut, pErr)
	}
	var pEnv map[string]any
	if err := json.Unmarshal([]byte(pOut), &pEnv); err != nil {
		t.Fatal(err)
	}
	ver := pEnv["result"].(map[string]any)["verification"].(map[string]any)
	foundOld := false
	for _, item := range ver["features"].([]any) {
		f := item.(map[string]any)
		if f["feature"] == "old-feat" {
			foundOld = true
			if s, ok := f["superseded"].([]any); !ok || len(s) != 2 {
				t.Fatalf("portfolio old-feat.superseded = %#v, want 2", f["superseded"])
			}
		}
	}
	if !foundOld {
		t.Fatalf("old-feat missing from portfolio verification: %+v", ver)
	}
}

func TestReleaseCheckSupersededCLI(t *testing.T) {
	root := setupAppSupersededRepo(t, true)
	// Verify active task 1.2 of old-feat and commit ledger.
	if out, errOut, code := runCommand(t, []string{"verify", "old-feat"}); code != 0 {
		t.Fatalf("verify old-feat failed (%d): %s%s", code, out, errOut)
	}
	gitInApp(t, root, "add", ".walden/evidence/old-feat.json")
	gitInApp(t, root, "commit", "-m", "commit old-feat ledger")

	tOut, tErr, tCode := runCommand(t, []string{"release", "check", "old-feat", "--strict"})
	if tCode != 0 {
		t.Fatalf("release check old-feat --strict exited %d:\nstdout=%s\nstderr=%s", tCode, tOut, tErr)
	}
	if !strings.Contains(tOut, "2 superseded task(s) not proven again") ||
		!strings.Contains(tOut, "1.1: superseded (superseded by new-feat)") ||
		!strings.Contains(tOut, "1.3: superseded (retired by new-feat)") {
		t.Fatalf("release check text output missing superseded details:\n%s", tOut)
	}

	jOut, jErr, jCode := runCommand(t, []string{"release", "check", "old-feat", "--strict", "--json"})
	if jCode != 0 {
		t.Fatalf("release check --strict --json exited %d: %s%s", jCode, jOut, jErr)
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(jOut), &env); err != nil {
		t.Fatal(err)
	}
	res := env["result"].(map[string]any)
	if res["completion"] != "complete" {
		t.Fatalf("completion = %v, want complete", res["completion"])
	}
	rel := res["release"].(map[string]any)
	feat := rel["features"].([]any)[0].(map[string]any)
	evByID := map[string]map[string]any{}
	for _, item := range feat["evidence"].([]any) {
		m := item.(map[string]any)
		evByID[m["task_id"].(string)] = m
	}
	if evByID["1.1"]["state"] != "superseded" || evByID["1.3"]["state"] != "superseded" {
		t.Fatalf("unexpected states in JSON: %+v", evByID)
	}
	if _, hasLinks := evByID["1.1"]["superseded_by"]; !hasLinks {
		t.Fatalf("task 1.1 missing superseded_by in JSON: %+v", evByID["1.1"])
	}
	if _, hasLinks := evByID["1.2"]["superseded_by"]; hasLinks {
		t.Fatalf("active task 1.2 must omit superseded_by: %+v", evByID["1.2"])
	}
}

func TestEvidenceAndTaskStatusSuperseded(t *testing.T) {
	setupAppSupersededRepo(t, true)
	// Verify active task 1.2 so only verified (1.2) and superseded (1.1, 1.3) remain.
	if out, errOut, code := runCommand(t, []string{"verify", "old-feat"}); code != 0 {
		t.Fatalf("verify old-feat failed (%d): %s%s", code, out, errOut)
	}

	// evidence status: counts superseded, lists links, omits staleness explanation, omits verify next action.
	tOut, tErr, tCode := runCommand(t, []string{"evidence", "status", "old-feat"})
	if tCode != 0 {
		t.Fatalf("evidence status exited %d: %s%s", tCode, tOut, tErr)
	}
	if !strings.Contains(tOut, "1 verified, 2 superseded") ||
		!strings.Contains(tOut, "- 1.1: superseded (superseded by new-feat)") ||
		!strings.Contains(tOut, "- 1.3: superseded (retired by new-feat)") {
		t.Fatalf("evidence status text unexpected:\n%s", tOut)
	}
	if strings.Contains(tOut, "Next action:") || strings.Contains(tOut, "since commit") {
		t.Fatalf("evidence status should omit verify next action and staleness explanations:\n%s", tOut)
	}

	jOut, _, jCode := runCommand(t, []string{"evidence", "status", "old-feat", "--json"})
	if jCode != 0 {
		t.Fatalf("evidence status --json exited %d", jCode)
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(jOut), &env); err != nil {
		t.Fatal(err)
	}
	evByID := map[string]map[string]any{}
	for _, item := range env["result"].(map[string]any)["evidence"].([]any) {
		m := item.(map[string]any)
		evByID[m["task_id"].(string)] = m
	}
	if evByID["1.1"]["state"] != "superseded" || evByID["1.3"]["state"] != "superseded" {
		t.Fatalf("evidence status JSON states = %+v", evByID)
	}
	if _, hasLinks := evByID["1.1"]["superseded_by"]; !hasLinks {
		t.Fatalf("evidence status 1.1 missing superseded_by: %+v", evByID["1.1"])
	}
	if _, hasExp := evByID["1.1"]["explanation"]; hasExp {
		t.Fatalf("superseded 1.1 must omit explanation: %+v", evByID["1.1"])
	}

	// task status: no non-verified evidence warning and unchecked superseded 1.3 is NOT selected as next runnable task.
	tsOut, tsErr, tsCode := runCommand(t, []string{"task", "status", "old-feat", "--json"})
	if tsCode != 0 {
		t.Fatalf("task status exited %d: %s%s", tsCode, tsOut, tsErr)
	}
	var tsEnv map[string]any
	if err := json.Unmarshal([]byte(tsOut), &tsEnv); err != nil {
		t.Fatal(err)
	}
	tsRes := tsEnv["result"].(map[string]any)
	if tsRes["task"] != nil {
		t.Fatalf("task status selected superseded unchecked task as next runnable: %+v", tsRes["task"])
	}
	if warns, ok := tsRes["warnings"].([]any); ok && len(warns) > 0 {
		for _, w := range warns {
			if strings.Contains(w.(string), "not verified") {
				t.Fatalf("task status emitted non-verified warning for superseded task: %v", warns)
			}
		}
	}
}

func TestTraceSupersededLeaf(t *testing.T) {
	setupAppSupersededRepo(t, true)
	if out, errOut, code := runCommand(t, []string{"verify", "old-feat"}); code != 0 {
		t.Fatalf("verify old-feat failed (%d): %s%s", code, out, errOut)
	}

	tOut, _, tc := runCommand(t, []string{"trace", "old-feat"})
	mdOut, _, mc := runCommand(t, []string{"trace", "old-feat", "--markdown"})
	jOut, _, jc := runCommand(t, []string{"trace", "old-feat", "--json"})
	if tc != 0 || mc != 0 || jc != 0 {
		t.Fatalf("trace exit codes = %d,%d,%d", tc, mc, jc)
	}
	if !strings.Contains(tOut, "1.1 step 1, superseded:") || !strings.Contains(tOut, "1.3 step 1, superseded:") || !strings.Contains(tOut, "Holes: none") {
		t.Fatalf("trace text unexpected:\n%s", tOut)
	}
	if !strings.Contains(mdOut, "| 1.1 step 1 | superseded |") || !strings.Contains(mdOut, "| 1.3 step 1 | superseded |") || !strings.Contains(mdOut, "Holes: none") {
		t.Fatalf("trace markdown unexpected:\n%s", mdOut)
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(jOut), &env); err != nil {
		t.Fatal(err)
	}
	tr := env["result"].(map[string]any)["trace"].(map[string]any)
	leafStates := map[string]string{}
	for _, l := range tr["leaves"].([]any) {
		m := l.(map[string]any)
		leafStates[m["id"].(string)] = m["state"].(string)
	}
	if leafStates["1.1"] != "superseded" || leafStates["1.2"] != "verified" || leafStates["1.3"] != "superseded" {
		t.Fatalf("trace leaf states = %v, want 1.1=superseded 1.2=verified 1.3=superseded", leafStates)
	}
}

func TestSupersededHelpDocsAndChangelog(t *testing.T) {
	root := authoringSourceRoot(t)
	read := func(relative string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		return string(data)
	}
	require := func(t *testing.T, name, text string, fragments ...string) {
		t.Helper()
		for _, fragment := range fragments {
			if !strings.Contains(text, fragment) {
				t.Errorf("%s does not mention %q", name, fragment)
			}
		}
	}

	t.Run("help", func(t *testing.T) {
		t.Chdir(t.TempDir())
		for _, tc := range []struct {
			args []string
			want []string
		}{
			{[]string{"verify", "--help"}, []string{"superseded", "--all", "--task"}},
			{[]string{"release", "check", "--help"}, []string{"superseded", "--strict"}},
			{[]string{"evidence", "status", "--help"}, []string{"superseded"}},
		} {
			out, _, code := runCommand(t, tc.args)
			if code != 0 {
				t.Fatalf("%v exit %d", tc.args, code)
			}
			require(t, strings.Join(tc.args, " "), out, tc.want...)
		}
	})

	t.Run("docs", func(t *testing.T) {
		require(t, "docs/lifecycle.md", read("docs/lifecycle.md"), "| `superseded` |", "superseded", "retires")
		require(t, "docs/consolidation.md", read("docs/consolidation.md"), "`superseded`", "`walden verify`", "`walden release check`")
		require(t, "docs/reference/cli.md", read("docs/reference/cli.md"), "`superseded`", "--strict")
		require(t, "docs/reference/json.md", read("docs/reference/json.md"), "`superseded_by`", "`superseded`")
	})

	t.Run("changelog", func(t *testing.T) {
		above, _, found := strings.Cut(read("CHANGELOG.md"), "\n## [0.19.0]")
		if !found {
			t.Fatal("CHANGELOG.md has no [0.19.0] heading")
		}
		require(t, "CHANGELOG.md above 0.19.0", above,
			"Breaking (gate criteria contract)", "`superseded`", "`walden verify`", "`walden adopt`", "`walden release check`", "--strict")
	})
}
