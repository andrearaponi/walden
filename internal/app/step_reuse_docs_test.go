package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStepReuseDocumentation(t *testing.T) {
	root := authoringSourceRoot(t)
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	t.Run("the CLI reference", func(t *testing.T) {
		cli := read("docs/reference/cli.md")
		const heading = "\n### `walden verify [<feature>] [--all] [--check] [--task <id>] [--json]`\n"
		verify := adoptDocumentSection(t, cli, heading, "\n### ")

		// The rule: one execution, and the steps that take its result.
		requireTerms(t, "the section of verify", verify,
			"A run without a feature name executes a command once.",
			"A later step of another task with the same argv takes the result of that execution",
			"when the execution ended within the step's own timeout",
			"judged by its own expected exit code and its own `expect_output`",
		)
		// The four kinds of step that execute anyway.
		requireTerms(t, "the section of verify", verify,
			"Four kinds of step execute anyway",
			"a step that repeats a step of its own task",
			"a step of a delivery proof",
			"a step whose timeout the execution did not end within",
			"a step identical to one whose execution started a Walden command on the root of the run",
		)
		// The name in the record, and the line and the count in text mode.
		requireTerms(t, "the section of verify", verify,
			"in `reused_from`, the feature, the task and the step that executed",
			"it holds no duration",
			"`verifying ledger-demo (2/3) task 1.1 (1/2): step 1 reused the execution of aaa task 1.1 step 1`",
			"`; steps: 5 reused`",
		)
		// A named run executes every step.
		requireTerms(t, "the section of verify", verify,
			"A run with a feature name executes every step",
			"so do `walden task complete` and `walden adopt --apply`",
		)
		// How a Walden command on the root is recognized, and what is not.
		requireTerms(t, "the section of verify", verify,
			"`WALDEN_PROOF_ROOTS`",
			"every Walden command of this release or a later one notes the directory it runs in",
			"A command of an earlier release is not recognized",
			"one started from a cleared environment",
			"a script that reads a ledger",
		)
		// What the run and a command do when the files cannot be used.
		requireTerms(t, "the section of verify", verify,
			"A run that cannot create these files, in the system temporary directory, executes every step and warns `no step reused an execution`, with the cause.",
			"A Walden command that cannot note its directory says so on standard error and goes on.",
		)
		// Nothing a step reads outside the tree is compared.
		requireTerms(t, "the section of verify", verify,
			"What a step reads outside the tree and outside `.walden/` is not compared",
			"ignored files such as build outputs, temporary files, services and the clock",
			"proves its features with runs that name them",
			"No result passes from one run to another",
		)
		// The sentence that the reuse makes false is gone.
		for _, gone := range []string{"The run executes every proof it selects", "repeat runs each time"} {
			if strings.Contains(cli, gone) {
				t.Errorf("docs/reference/cli.md still says %q", gone)
			}
		}

		// The opening of the section and the definition of proven say what a
		// step that reused an execution contributes.
		opening, _, _ := strings.Cut(strings.TrimLeft(verify, "\n"), "\n\n")
		requireTerms(t, "the opening of the section of verify", opening,
			"Re-executes the proofs of completed tasks against the current tree",
			"In a run without a feature name, a step whose command the run already executed for an earlier task takes the result of that execution instead of executing again",
			"its task is proven again by that result",
		)
		requireTerms(t, "the definition of proven", verify,
			"`proven`: every proof the run selected in it ran and was accepted; a proof whose steps reused executions counts as a proof that ran.",
		)
	})

	t.Run("the JSON reference", func(t *testing.T) {
		reference := read("docs/reference/json.md")

		// The record of a step: the field, its content, and what an earlier
		// CLI does with it.
		ledger := adoptDocumentSection(t, reference, "\n### Ledger format and compatibility\n", "\n## ")
		requireTerms(t, "the ledger section", ledger,
			"- `reused_from` on a step: an object with the `feature`, the `task` and the `step`, its position from 1, of the step whose execution the step reused in a run without a feature name.",
			"the exit code and the output digest of that execution",
			"no `duration_ms`",
			"state derivation never reads them",
			"An earlier CLI that rewrites a ledger drops them",
			"The name of an execution is not recorded again: the record stays a pass on the same tree, and the schema version stays",
		)

		// The result of a portfolio run: each field with its type and its
		// meaning, and a proof whose steps reused executions counted as run.
		section := adoptDocumentSection(t, reference, "\n## Portfolio verification (`verify --json`)\n", "\n## ")
		requireTerms(t, "the section on the portfolio result", section,
			"| `verification.reused_steps` | integer | Steps that took the result of an execution made for an earlier task of the run. `0` when every step executed. |",
			"| `…features[].evidence[].reused[]` | list | The steps of the task that took the result of an earlier execution instead of starting their command: `step`, the position of the step in the proof of its task, and `from`, the `feature`, `task` and `step` that executed. Absent when every step of the task executed. |",
			"| `…features[].not_run[]` | list of strings | Selected tasks whose proof was not started. A proof whose steps reused executions counts as started.",
			"`proven`: every proof the run selected in the feature ran and was accepted, and there was at least one. A proof whose steps reused executions counts as a proof that ran.",
			"A run with a feature name reports no `reused`",
			`"reused_steps": 0`,
		)
	})

	t.Run("the pages", func(t *testing.T) {
		// Each of the two sentences that a run without a feature name makes
		// false holds its condition, and says what that run does instead.
		lifecycle := read("docs/lifecycle.md")
		_, reverification, found := strings.Cut(lifecycle, "\n**Re-verification** (`walden verify`)")
		if !found {
			t.Fatal("docs/lifecycle.md has no paragraph on re-verification")
		}
		reverification, _, _ = strings.Cut(reverification, "\n\n")
		requireTerms(t, "the paragraph on re-verification", reverification,
			"A run that names its feature re-executes the proofs of completed tasks against the current tree.",
			"A run without a feature name executes a command once and lends its result",
			"a later step of another task with the same command takes it, judged by its own expectations, and its record names the step that executed",
		)
		if strings.Contains(lifecycle, "It re-executes the proofs of completed tasks") {
			t.Error("docs/lifecycle.md still says without a condition that walden verify re-executes the proofs of completed tasks")
		}

		branches := read("docs/branches.md")
		_, advice, found := strings.Cut(branches, "\n- **Keep a broad proof in one place.**")
		if !found {
			t.Fatal("docs/branches.md has no advice on a broad proof")
		}
		advice, _, _ = strings.Cut(advice, "\n")
		requireTerms(t, "the advice on a broad proof", advice,
			"runs once per task whenever a run that names the feature proves it again, and again for every feature that names it",
			"`walden task complete` and `walden adopt --apply` repeat it the same way",
			"A run without a feature name does not: it executes a repeated command once and lends its result to the later steps.",
			"Give each task the narrow proof of its criteria",
		)
		if strings.Contains(branches, "whenever the feature is proven again") {
			t.Error("docs/branches.md still says without a condition that a suite named in every task runs again")
		}
	})

	t.Run("the changelog", func(t *testing.T) {
		// The section of the release that ships the reuse, or the unreleased
		// one until then: what stands above the heading of v0.17.0.
		above, _, found := strings.Cut(read("CHANGELOG.md"), "\n## [0.17.0]")
		if !found {
			t.Fatal("the changelog has no heading for v0.17.0")
		}
		var entries, sections []string
		section := ""
		for _, line := range strings.Split(above, "\n") {
			if strings.HasPrefix(line, "### ") {
				section = line
			}
			if strings.HasPrefix(line, "- **") && strings.Contains(line, "executes a repeated command once") {
				entries = append(entries, line)
				sections = append(sections, section)
			}
		}
		if len(entries) != 1 {
			t.Fatalf("the changelog holds %d entr(ies) on the command executed once above v0.17.0, want one", len(entries))
		}
		if sections[0] != "### Added" {
			t.Errorf("the entry stands under %q, want ### Added", sections[0])
		}
		requireTerms(t, "the entry", entries[0],
			// The rule.
			"a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout",
			"judged by its own expected exit code and output",
			// The four kinds of step that execute anyway.
			"a step that repeats one of its own task",
			"a step of a delivery proof",
			"a step whose timeout the execution did not end within",
			"a step identical to one whose execution started a Walden command on the root of the run",
			// The name in the record, and the named run.
			"names the step that executed in `reused_from`",
			"A run with a feature name executes every step",
		)
	})
}
