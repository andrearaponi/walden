package app

import (
	"path/filepath"
	"strings"
	"testing"
)

// Apply the current delta to historical help expectations, not their baselines.
func ownershipHelpDelta(help string) string {
	return strings.NewReplacer("A superseded task (whose referenced defined statements are all superseded or retired by newer approved, fresh specifications) is skipped with or without --all, and --task refuses it.",
		"A superseded task is skipped with or without --all, and --task refuses it. Every referenced statement must transfer to an independent owner: an approved, fresh declarer that can reach a live criterion without returning to the target feature. Otherwise ordinary proof selection applies.",
		"Re-prove every completed task, not just stale ones, except delivered tasks and passes that await adoption",
		"Re-prove every completed task except delivered or superseded tasks and passes that await adoption",
		"Re-prove one completed task, whatever its state, unless it is delivered",
		"Re-prove one completed task unless delivered or superseded").Replace(help)
}

func TestSupersessionIntegrityDocumentation(t *testing.T) {
	root := authoringSourceRoot(t)
	t.Chdir(t.TempDir())
	require := func(where, s string, words ...string) {
		t.Helper()
		for _, word := range words {
			if !strings.Contains(s, word) {
				t.Errorf("%s missing %q", where, word)
			}
		}
	}
	for _, cmd := range []string{"verify", "release check", "trace", "consolidate report"} {
		out, err, code := runCommand(t, strings.Fields(cmd+" --help"))
		if code != 0 || err != "" {
			t.Fatal(cmd, out, err)
		}
		details, _, _ := strings.Cut(out, "Flags:")
		require(cmd, details, "independent owner", "without returning to the target")
		switch cmd {
		case "verify":
			require(cmd, details, "ordinary proof selection")
			require(cmd, out, "--all              Re-prove every completed task except delivered or superseded tasks and passes that await adoption", "--task <id>        Re-prove one completed task unless delivered or superseded")
		case "trace":
			require(cmd, details, "Only effective", "holes")
		case "consolidate report":
			require(cmd, details, "advisory", "effective links")
		case "release check":
			require(cmd, details, "--strict binds", "indirect and rejected", "ordinary evidence")
		}
	}
	section := func(file, start string, words ...string) {
		t.Helper()
		_, body, ok := strings.Cut(string(mustRead(t, filepath.Join(root, "docs", file+".md"))), "\n"+start)
		if !ok {
			t.Fatal(file, start)
		}
		body, _, _ = strings.Cut(body, "\n##")
		require(file+" "+start, body, words...)
	}
	section("consolidation", "## Declared statement links", "independent owner", "without returning to the target", "original candidates", "ordinary proofs and holes", "4 pending", "only alpha keeps AC3", "both keep AC3", "2 pending, 4 exempt", "2 verified, 4 exempt", "semantic equivalence", "mutual retirement", "heading stays a consolidation annotation only", "indirect and rejected")
	section("lifecycle", "| `superseded` |", "independent owner", "without returning to the target", "ordinary evidence")
	section("reference/spec-format", "### Impact On Existing Contracts", "independent owner", "without returning to the target", "including `Retire`")
	for cmd, phrase := range map[string]string{
		"verify": "independent owner", "trace": "Only effective", "task status": "ordinary unchecked", "evidence status": "refused transfer", "release check": "indirect and rejected", "adopt": "ordinary re-proving", "consolidate report": "no independent owner",
	} {
		section("reference/cli", "### `walden "+cmd+" ", phrase)
	}
	section("reference/cli", "### `walden verify ", "unless it is delivered or superseded", "without returning to the target", "delivery and superseded proofs aside")
	section("reference/json", "| `superseded_by` |", "supported direct")
	section("reference/json", "### Explanations", "excluding delivered and superseded tasks and passes awaiting adoption")
	section("reference/json", "## Certification", "result.warnings", "indirect and rejected", "hidden committed")
	section("reference/json", "| `statement_links` |", "refused transfers")
	section("reference/json", "| `links` |", "ordinary holes")
	note, _, found := strings.Cut(string(mustRead(t, filepath.Join(root, "CHANGELOG.md"))), "\n## [0.20.0]")
	if !found {
		t.Fatal("missing previous release")
	}
	require("new entry", note, "Breaking (gate criteria contract)", "`walden release check`", "ordinary proofs can become due again", "named `--strict`", "unchanged selected files", "indirect and rejected", "hidden committed declarations", "Review")
}
