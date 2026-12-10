package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestTraceStatementLinks verifies incoming statement links in walden trace
// across text, 5-column --markdown, and additive --json, including hole
// exclusion for supersedes/retires, hole preservation for qualifies, authority
// filtering (draft/stale ignored), determinism, and read-only tree preservation.
func TestTraceStatementLinks(t *testing.T) {
	root := traceStatesRepo(t)

	// Capture baseline output with no incoming links (R3.AC5).
	baseText, _, c1 := runTraceCLI(t, verifyTaskFeature)
	baseMD, _, c2 := runTraceCLI(t, verifyTaskFeature, "--markdown")
	baseJSON, _, c3 := runTraceCLI(t, verifyTaskFeature, "--json")
	if c1 != 0 || c2 != 0 || c3 != 0 {
		t.Fatalf("baseline trace exit codes = %d,%d,%d", c1, c2, c3)
	}

	// Add a draft spec declaring Supersede on R2.AC1 and R3.AC1: must have NO effect (R1.AC2, R3.AC5).
	draftDecl := "# Requirements Document\n\n## Introduction\n\nDraft.\n\n### Impact On Existing Contracts\n\n" +
		"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
		"| Supersede | `" + verifyTaskFeature + "#R2.AC1`, `" + verifyTaskFeature + "#R3.AC1` | Not approved yet. |\n\n" +
		"## Requirements\n\n### R1 Core\n\n1. `R1.AC1` The system SHALL draft.\n   - Acceptance check: draft.\n"
	writeRequirementsDocument(t, root, "draft-successor", "draft", draftDecl)

	afterDraftText, _, _ := runTraceCLI(t, verifyTaskFeature)
	afterDraftMD, _, _ := runTraceCLI(t, verifyTaskFeature, "--markdown")
	afterDraftJSON, _, _ := runTraceCLI(t, verifyTaskFeature, "--json")
	if afterDraftText != baseText || afterDraftMD != baseMD || afterDraftJSON != baseJSON {
		t.Fatal("draft declaring spec changed trace output")
	}

	// Add an approved, fresh spec superseding R2.AC1 (stale-code) and C1 (stale-code),
	// retiring R3.AC1 (unnamed), and qualifying R1.AC2 (stale-code + pending).
	approvedDecl := "# Requirements Document\n\n## Introduction\n\nApproved successor.\n\n### Impact On Existing Contracts\n\n" +
		"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
		"| Replace | `" + verifyTaskFeature + "#R2.AC1`, `" + verifyTaskFeature + "#C1` | Replaced. |\n" +
		"| Retire | `" + verifyTaskFeature + "#R3.AC1` | Retired. |\n" +
		"| Qualify | `" + verifyTaskFeature + "#R1.AC2` | Qualified only. |\n\n" +
		"## Requirements\n\n### R1 Core\n\n1. `R1.AC1` The system SHALL supersede.\n   - Acceptance check: superseded.\n"
	writeRequirementsDocument(t, root, "successor", "approved", approvedDecl)

	before := snapshotTreeBytes(t, root)
	text1, stderr1, tc1 := runTraceCLI(t, verifyTaskFeature)
	text2, _, tc2 := runTraceCLI(t, verifyTaskFeature)
	md1, _, mc1 := runTraceCLI(t, verifyTaskFeature, "--markdown")
	md2, _, mc2 := runTraceCLI(t, verifyTaskFeature, "--markdown")
	json1, _, jc1 := runTraceCLI(t, verifyTaskFeature, "--json")
	json2, _, jc2 := runTraceCLI(t, verifyTaskFeature, "--json")
	after := snapshotTreeBytes(t, root)

	if tc1 != 0 || tc2 != 0 || mc1 != 0 || mc2 != 0 || jc1 != 0 || jc2 != 0 {
		t.Fatalf("trace exit codes = %d,%d,%d,%d,%d,%d (stderr=%s)", tc1, tc2, mc1, mc2, jc1, jc2, stderr1)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("trace modified repository files")
	}
	if text1 != text2 || md1 != md2 || json1 != json2 {
		t.Fatal("trace output is not byte-identical across repeated runs")
	}

	// Baseline had 8 holes (1 unnamed: R3.AC1; 7 not-standing: R2.AC1, R1.AC2 x2, R1.AC3, R3.AC2, NFR1, C1).
	// Removing R3.AC1 (retired), R2.AC1 (superseded), and C1 (superseded) leaves 5 holes:
	// 0 unnamed, 0 uncovered, 5 not-standing (R1.AC2 x2, R1.AC3, R3.AC2, NFR1).
	if !strings.Contains(text1, "9 statement(s), 5 hole(s): 0 unnamed, 0 uncovered, 5 not-standing") {
		t.Fatalf("unexpected text summary:\n%s", text1)
	}
	for _, wantText := range []string{
		"- R2.AC1 [superseded by successor]: named by 1.2",
		"- R3.AC1 [retired by successor]: named by no leaf",
		"- R1.AC2 [qualified by successor]: named by 1.2, 1.4",
		"- C1 [superseded by successor]: named by no leaf",
	} {
		if !strings.Contains(text1, wantText) {
			t.Errorf("text trace missing %q:\n%s", wantText, text1)
		}
	}

	// Markdown: strictly 5 columns on every table row, links inside first cell, 5 holes.
	for _, line := range strings.Split(md1, "\n") {
		if strings.HasPrefix(line, "|") {
			// Count unescaped pipes: 5 columns = 6 pipes.
			unescaped := strings.ReplaceAll(line, `\|`, "")
			if strings.Count(unescaped, "|") != 6 {
				t.Errorf("markdown row does not have 5 columns: %q", line)
			}
		}
	}
	for _, wantMD := range []string{
		"| `R2.AC1` (superseded by `successor`) | 1.2 |",
		"| `R3.AC1` (retired by `successor`) | no leaf | | | |",
		"| `R1.AC2` (qualified by `successor`) | 1.2, 1.4 |",
		"| `C1` (superseded by `successor`) | no leaf |",
		"Holes: 5 (0 unnamed, 0 uncovered, 5 not-standing)",
	} {
		if !strings.Contains(md1, wantMD) {
			t.Errorf("markdown trace missing %q:\n%s", wantMD, md1)
		}
	}

	// Generic JSON oracle.
	var env map[string]any
	if err := json.Unmarshal([]byte(json1), &env); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, json1)
	}
	if env["schema_version"] != "v0beta1" {
		t.Fatalf("schema_version = %v, want v0beta1", env["schema_version"])
	}
	tr := env["result"].(map[string]any)["trace"].(map[string]any)
	stmts := tr["statements"].([]any)
	stmtByID := map[string]map[string]any{}
	for _, s := range stmts {
		m := s.(map[string]any)
		stmtByID[m["id"].(string)] = m
	}
	if !reflect.DeepEqual(stmtByID["R2.AC1"]["links"], []any{map[string]any{"kind": "supersedes", "by": "successor"}}) {
		t.Fatalf("R2.AC1 links = %#v", stmtByID["R2.AC1"]["links"])
	}
	if !reflect.DeepEqual(stmtByID["R3.AC1"]["links"], []any{map[string]any{"kind": "retires", "by": "successor"}}) {
		t.Fatalf("R3.AC1 links = %#v", stmtByID["R3.AC1"]["links"])
	}
	if !reflect.DeepEqual(stmtByID["R1.AC2"]["links"], []any{map[string]any{"kind": "qualifies", "by": "successor"}}) {
		t.Fatalf("R1.AC2 links = %#v", stmtByID["R1.AC2"]["links"])
	}
	if _, hasLinks := stmtByID["R1.AC3"]["links"]; hasLinks {
		t.Fatalf("unlinked R1.AC3 must omit links key: %#v", stmtByID["R1.AC3"])
	}
	holes := tr["holes"].([]any)
	if len(holes) != 5 {
		t.Fatalf("holes count = %d (%+v), want 5", len(holes), holes)
	}
	for _, h := range holes {
		id := h.(map[string]any)["statement"].(string)
		if id == "R2.AC1" || id == "R3.AC1" || id == "C1" {
			t.Errorf("superseded/retired statement %s appeared in holes: %+v", id, h)
		}
	}
}
