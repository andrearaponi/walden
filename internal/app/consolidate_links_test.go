package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestConsolidateStatementLinks checks declared statement links in walden consolidate:
// additive JSON statement_links (omitted when empty), text Statement links: section,
// inline tags in Linked statements:, advisory findings with exit 0, determinism, and
// read-only tree preservation.
func TestConsolidateStatementLinks(t *testing.T) {
	t.Run("scoped statement_links, inline tags, determinism and read-only", func(t *testing.T) {
		root := t.TempDir()
		t.Chdir(root)

		oldBody := "# Requirements Document\n\n## Introduction\n\nOld feature.\n\n## Requirements\n\n### R1 Rules\n\n" +
			"1. `R1.AC1` The system SHALL run every step sequentially.\n   - Acceptance check: sequential.\n" +
			"2. `R1.AC2` The system SHALL log every step.\n   - Acceptance check: logged.\n\n" +
			"## Constraints And Dependencies\n\n- `C1` No caching.\n"
		unrelatedOld := "# Requirements Document\n\n## Introduction\n\nUnrelated old.\n\n## Requirements\n\n### R1 Core\n\n" +
			"1. `R1.AC1` The system SHALL keep unrelated.\n   - Acceptance check: kept.\n"
		unrelatedNew := "# Requirements Document\n\n## Introduction\n\nUnrelated new.\n\n### Impact On Existing Contracts\n\n" +
			"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
			"| Supersede | `unrelated-old#R1.AC1` | Outside review scope. |\n\n" +
			"## Requirements\n\n### R1 Core\n\n1. `R1.AC1` The system SHALL replace unrelated.\n   - Acceptance check: replaced.\n"
		writeRequirementsDocument(t, root, "old-feat", "approved", oldBody)
		writeRequirementsDocument(t, root, "unrelated-old", "approved", unrelatedOld)
		writeRequirementsDocument(t, root, "unrelated-new", "approved", unrelatedNew)
		if _, code := consolidationJSON(t, "consolidate", "start"); code != 0 {
			t.Fatal("start failed")
		}

		// Add an approved pending feature declaring Qualify, Replace (normalized to supersedes), Retire,
		// plus a self-link and a dangling link.
		newBody := "# Requirements Document\n\n## Introduction\n\nNew feature.\n\n### Impact On Existing Contracts\n\n" +
			"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
			"| Qualify | `old-feat#R1.AC2` | Adds tag. |\n" +
			"| Replace | `old-feat#C1` | Reuses steps. |\n" +
			"| Retire | `old-feat#R1.AC1` | No longer sequential only. |\n" +
			"| Supersede | `new-feat#R1.AC1` | Invalid self-link. |\n" +
			"| Retire | `old-feat#R9.AC9` | Missing target ID. |\n\n" +
			"## Requirements\n\n### R1 Core\n\n1. `R1.AC1` The system SHALL cache steps.\n   - Acceptance check: cached.\n"
		writeRequirementsDocument(t, root, "new-feat", "approved", newBody)

		// Draft feature declaring Supersede must be ignored.
		draftBody := "# Requirements Document\n\n## Introduction\n\nDraft.\n\n### Impact On Existing Contracts\n\n" +
			"| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n" +
			"| Supersede | `old-feat#R1.AC2` | Draft only. |\n\n" +
			"## Requirements\n\n### R1 Core\n\n1. `R1.AC1` The system SHALL draft.\n   - Acceptance check: draft.\n"
		writeRequirementsDocument(t, root, "draft-feat", "draft", draftBody)

		before := snapshotTreeBytes(t, root)
		json1, stderr1, code1 := runCommand(t, []string{"consolidate", "--json"})
		json2, _, code2 := runCommand(t, []string{"consolidate", "--json"})
		text1, _, code3 := runCommand(t, []string{"consolidate"})
		text2, _, code4 := runCommand(t, []string{"consolidate"})
		after := snapshotTreeBytes(t, root)

		if code1 != 0 || code2 != 0 || code3 != 0 || code4 != 0 {
			t.Fatalf("consolidate exit codes = %d,%d,%d,%d (stderr=%s)", code1, code2, code3, code4, stderr1)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatal("consolidate modified repository files")
		}
		if json1 != json2 || text1 != text2 {
			t.Fatal("consolidate output is not byte-identical across repeated runs")
		}

		// Generic JSON oracle.
		var raw map[string]any
		if err := json.Unmarshal([]byte(json1), &raw); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, json1)
		}
		if raw["schema_version"] != "v0beta1" {
			t.Fatalf("schema_version = %v, want v0beta1", raw["schema_version"])
		}
		cons := raw["result"].(map[string]any)["consolidation"].(map[string]any)
		slRaw, ok := cons["statement_links"].([]any)
		if !ok {
			t.Fatalf("statement_links missing from JSON:\n%s", json1)
		}
		wantLinks := []map[string]any{
			{"kind": "supersedes", "source": "new-feat", "target_feature": "old-feat", "target_id": "C1"},
			{"kind": "retires", "source": "new-feat", "target_feature": "old-feat", "target_id": "R1.AC1"},
			{"kind": "qualifies", "source": "new-feat", "target_feature": "old-feat", "target_id": "R1.AC2"},
		}
		if len(slRaw) != len(wantLinks) {
			t.Fatalf("statement_links = %+v, want %+v", slRaw, wantLinks)
		}
		for i, want := range wantLinks {
			if !reflect.DeepEqual(slRaw[i], want) {
				t.Errorf("statement_links[%d] = %#v, want %#v", i, slRaw[i], want)
			}
		}

		// Advisory findings include self-link (statement-link) and dangling-reference, while exit stays 0.
		findings := cons["findings"].([]any)
		var sawSelf, sawDangling bool
		for _, item := range findings {
			f := item.(map[string]any)
			if f["kind"] == "statement-link" && f["subject"] == "new-feat#R1.AC1" {
				sawSelf = true
			}
			if f["kind"] == "dangling-reference" && f["subject"] == "old-feat#R9.AC9" {
				sawDangling = true
			}
		}
		if !sawSelf || !sawDangling {
			t.Fatalf("expected self-link and dangling-reference findings, got %+v", findings)
		}

		// Text report: Statement links: section + inline tags in Linked statements:.
		for _, wantLine := range []string{
			"Statement links:",
			"- old-feat#C1 superseded by new-feat",
			"- old-feat#R1.AC1 retired by new-feat",
			"- old-feat#R1.AC2 qualified by new-feat",
			"R1.AC1 The system SHALL run every step sequentially. [retired by new-feat]",
			"R1.AC2 The system SHALL log every step. [qualified by new-feat]",
			"C1 No caching. [superseded by new-feat]",
		} {
			if !strings.Contains(text1, wantLine) {
				t.Errorf("text report missing %q:\n%s", wantLine, text1)
			}
		}
		if strings.Contains(text1, "unrelated-old#R1.AC1") {
			t.Errorf("out-of-scope link leaked into report:\n%s", text1)
		}
	})

	t.Run("omitted when no declared links touch scope", func(t *testing.T) {
		root := startedConsolidationRepo(t)
		revised := strings.Replace(consolidationBooking, "WHEN a member books a free desk", "WHEN a member books a desk", 1)
		writeRequirementsDocument(t, root, "desk-booking", "approved", revised)

		jOut, _, jCode := runCommand(t, []string{"consolidate", "--json"})
		tOut, _, tCode := runCommand(t, []string{"consolidate"})
		if jCode != 0 || tCode != 0 {
			t.Fatalf("exit codes = %d, %d", jCode, tCode)
		}
		var env map[string]any
		if err := json.Unmarshal([]byte(jOut), &env); err != nil {
			t.Fatal(err)
		}
		cons := env["result"].(map[string]any)["consolidation"].(map[string]any)
		if _, present := cons["statement_links"]; present {
			t.Fatalf("statement_links must be omitted when empty:\n%s", jOut)
		}
		if strings.Contains(tOut, "Statement links:") {
			t.Fatalf("Statement links: must be omitted when empty:\n%s", tOut)
		}
	})
}

// TestStatementLinksDocs pins help text, reference documentation, and the
// changelog entry for declared statement links (T3a).
func TestStatementLinksDocs(t *testing.T) {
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
		traceHelpOut, _, code := runCommand(t, []string{"trace", "--help"})
		if code != 0 {
			t.Fatalf("trace --help exit %d", code)
		}
		require(t, "trace --help", traceHelpOut, "supersedes", "retires", "qualifies", "holes")

		repHelpOut, _, code := runCommand(t, []string{"consolidate", "report", "--help"})
		if code != 0 {
			t.Fatalf("consolidate report --help exit %d", code)
		}
		require(t, "consolidate report --help", repHelpOut, "Statement links", "Qualify", "Supersede", "Retire")
	})

	t.Run("docs", func(t *testing.T) {
		require(t, "docs/consolidation.md", read("docs/consolidation.md"),
			"### Impact On Existing Contracts", "Qualify", "Supersede", "Replace", "Retire", "Statement links:", "approved and fresh")
		require(t, "docs/reference/cli.md", read("docs/reference/cli.md"),
			"supersedes", "retires", "qualifies", "statement links")
		require(t, "docs/reference/json.md", read("docs/reference/json.md"),
			"`statement_links`", "`links`", "`qualifies`", "`supersedes`", "`retires`")
		require(t, "docs/reference/spec-format.md", read("docs/reference/spec-format.md"),
			"### Impact On Existing Contracts", "Qualify", "Supersede", "Replace", "Retire", "approved and fresh")
	})

	t.Run("changelog", func(t *testing.T) {
		changelog := read("CHANGELOG.md")
		above, _, found := strings.Cut(changelog, "\n## [0.19.0]")
		if !found {
			t.Fatal("CHANGELOG.md has no [0.19.0] heading")
		}
		require(t, "CHANGELOG.md above 0.19.0", above,
			"`result.consolidation.statement_links`", "`walden trace`", "Qualify", "Supersede", "Retire", "verify", "release check")
	})
}
