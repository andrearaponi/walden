package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConsolidationDocs pins the reference and explanatory documentation of
// the consolidation cycle to the command registry and the JSON fields.
func TestConsolidationDocs(t *testing.T) {
	root := authoringSourceRoot(t)
	read := func(relative string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		return string(data)
	}
	require := func(name, text string, fragments ...string) {
		t.Helper()
		for _, fragment := range fragments {
			if !strings.Contains(text, fragment) {
				t.Errorf("%s does not mention %q", name, fragment)
			}
		}
	}

	cli := read("docs/reference/cli.md")
	for _, command := range commandRegistry {
		if command.Path != "consolidate" {
			continue
		}
		for _, sub := range command.Subcommands {
			require("docs/reference/cli.md", cli, "### `walden "+sub.Syntax+"`")
		}
	}
	require("docs/reference/cli.md", cli, "read-only", "never blocks", "repository_warnings", "coherence review")

	require("docs/reference/json.md", read("docs/reference/json.md"),
		"## Consolidation (`consolidate --json`)", "`result.consolidation`", "`tracking`", "`pending`", "`backlog`", "`unconsolidated`",
		"`threshold`", "`view`", "`problem`", "`remedy`", "`scope`", "`hubs`", "`findings`", "`identifiers`",
		"`missing-file`", "`dangling-reference`", "`reserved-reuse`", "`view-mismatch`", "`release.repository_warnings`",
		"`comparisons`", "`linked_statements`", "`added`", "`changed`", "`unchanged`", "`unverified`", "`removed`", "`previous`", "`coherence-review`")

	require("docs/consolidation.md", read("docs/consolidation.md"),
		"two", "three", "warning", "`.walden/contracts.md`", "`.walden/consolidation.json`", "backlog", "`Reserved:`",
		"`walden consolidate start`", "`walden consolidate open`", "`walden consolidate approve`", "widely cited",
		"acceptance-check lines", "never blocks", "fingerprint", "## Comparisons", "statement texts", "linked statements",
		"previous text", "compare each pending change with the statements linked to it",
		"## Coherence review", "`## Coherence Review`", "never its correctness")

	require("docs/README.md", read("docs/README.md"), "(consolidation.md)")
}

// TestConsolidateDedupHelpAndDocs pins help text, documentation, and the
// changelog entry for deduplicated linked statements in consolidation reports.
func TestConsolidateDedupHelpAndDocs(t *testing.T) {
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
		group, _, code := runCommand(t, []string{"consolidate", "--help"})
		if code != 0 {
			t.Fatalf("consolidate --help exit %d", code)
		}
		require(t, "consolidate --help", group, "comparisons", "Linked statements", "once")

		report, _, code := runCommand(t, []string{"consolidate", "report", "--help"})
		if code != 0 {
			t.Fatalf("consolidate report --help exit %d", code)
		}
		require(t, "consolidate report --help", report, "comparisons", "linked statements", "once")
	})

	t.Run("docs", func(t *testing.T) {
		require(t, "docs/consolidation.md", read("docs/consolidation.md"),
			"`Linked statements:`", "once", "pending")
		require(t, "docs/reference/cli.md", read("docs/reference/cli.md"),
			"comparisons", "linked statements", "once")
		jsonDoc := read("docs/reference/json.md")
		require(t, "docs/reference/json.md", jsonDoc,
			"`linked_statements`", "once", "without `statements`")
	})

	t.Run("changelog", func(t *testing.T) {
		changelog := read("CHANGELOG.md")
		above, _, found := strings.Cut(changelog, "\n## [0.18.0]")
		if !found {
			t.Fatal("CHANGELOG.md has no [0.18.0] heading")
		}
		require(t, "CHANGELOG.md above 0.18.0", above,
			"Breaking", "`linked_statements`", "`comparisons[].linked[].statements`")
	})
}
