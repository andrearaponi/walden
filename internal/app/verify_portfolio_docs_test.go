package app

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/output"
)

// wireKeys are the JSON names of the fields of a result type.
func wireKeys(value any) []string {
	var keys []string
	kind := reflect.TypeOf(value)
	for i := 0; i < kind.NumField(); i++ {
		name, _, _ := strings.Cut(kind.Field(i).Tag.Get("json"), ",")
		keys = append(keys, name)
	}
	return keys
}

func TestVerifyPortfolioDocumentation(t *testing.T) {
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

		// The heading takes the name as optional, and no heading keeps it
		// required.
		const heading = "\n### `walden verify [<feature>] [--all] [--check] [--task <id>] [--json]`\n"
		if strings.Count(cli, heading) != 1 || strings.Contains(cli, "\n### `walden verify <feature>") {
			t.Fatalf("the reference does not head the section of verify with the optional feature name, once")
		}
		verify := adoptDocumentSection(t, cli, heading, "\n### ")

		// The order and the single code identity.
		requireTerms(t, "the section of verify", verify,
			"Without a feature name", "every feature under `.walden/specs/`", "in one run", "in name order",
			"`--all` and `--check` then apply to every feature", "`--task` needs a feature name",
			"captured once, before the first proof", "one code identity",
		)
		// What a contaminated run does and leaves.
		requireTerms(t, "the section of verify", verify,
			"A run without a feature name that becomes contaminated starts no further proof",
			"a proof that changed the tree", "a tree found changed before a proof", "a code identity that could not be captured",
			"saves the records of the proofs that ran",
			"leaves their records as they were", "a new run is needed",
		)
		// The five outcomes, with the exit status they give.
		requireTerms(t, "the section of verify", verify,
			"one of five outcomes", "`proven`", "`nothing-to-verify`", "`failed`", "`blocked`", "`not-run`",
			"The exit status is `0` when every feature is `proven` or `nothing-to-verify`",
			"`1` when a feature is `failed`, `blocked` or `not-run`",
		)
		// When the ledgers are saved, and what an interruption keeps.
		requireTerms(t, "the section of verify", verify,
			"The ledger of a feature is saved when its proofs have finished",
			"an interrupted run keeps the features it finished",
		)
		// The sentence on selection speaks of a run with a feature name.
		selection := ""
		for _, sentence := range regexp.MustCompile(`[.;] `).Split(verify, -1) {
			if strings.Contains(sentence, "never expand to other features") {
				selection = sentence
			}
		}
		if !strings.Contains(selection, "with a feature name") {
			t.Errorf("the sentence on a selection that never expands to other features does not say it of a run with a feature name: %q", selection)
		}

		// The first case of the refusal names the run without a feature
		// name among the commands that address every feature of the root.
		running := adoptDocumentSection(t, cli, "\n### A proof that would run inside itself is refused\n", "\n### ")
		first := ""
		for _, line := range strings.Split(running, "\n") {
			if strings.HasPrefix(line, "- It would run the proof of a task that is in the chain") {
				first = line
			}
		}
		requireTerms(t, "the first case of the refusal", first,
			"`walden verify` and `walden adopt --apply` without a feature name", "every feature of the root",
		)
		// An interruption, where the reference says how a step is stopped.
		stop := adoptDocumentSection(t, cli, "\n### How a step is stopped\n", "\n## ")
		requireTerms(t, "the part on the stop", stop,
			"without a feature name", "the features it had finished are saved",
		)
	})

	t.Run("the JSON reference", func(t *testing.T) {
		reference := read("docs/reference/json.md")
		const heading = "\n## Portfolio verification (`verify --json`)\n"
		if strings.Count(reference, heading) != 1 {
			t.Fatalf("the reference has no section on the result of the run without a feature name")
		}
		section := adoptDocumentSection(t, reference, heading, "\n## ")

		// Every field the run adds, by the name the wire gives it.
		named := func(key string) bool {
			return regexp.MustCompile("`[^`\n]*\\b" + regexp.QuoteMeta(key) + "(\\[\\])?`").MatchString(section)
		}
		for _, key := range append(append(wireKeys(output.VerificationStatus{}), wireKeys(output.VerificationFeature{})...), wireKeys(output.VerificationContamination{})...) {
			if !named(key) {
				t.Errorf("the section does not name the field %q", key)
			}
		}
		// Each with its type and its meaning.
		requireTerms(t, "the section", section,
			"`result.verification`",
			"| `verification.elapsed_ms` | integer | Measured duration of the run. |",
			"| `verification.features[]` | list | Every feature of the portfolio, in name order. |",
			"| `…features[].feature` | string | Its name. |",
			"| `…features[].outcome` | string | `proven`, `failed`, `nothing-to-verify`, `blocked` or `not-run`. |",
			"| `…features[].reason` | string | What blocks a blocked feature. Absent otherwise. |",
			"| `…features[].evidence[]` | list | Each task proven again: the entry a named run gives, with `elapsed_ms`.",
			"| `…features[].skipped` | integer | Tasks skipped as verified.",
			"| `…features[].not_run[]` | list of strings | Selected tasks whose proof was not started. A proof whose steps reused executions counts as started.",
			"| `…features[].kept[]`, `…features[].left_for_adoption[]` | lists | As `result.kept` and `result.left_for_adoption` of a named run. |",
			"| `…features[].evidence_persisted` | boolean | `true` when the ledger was saved, `false` when it could not be.",
			"| `…features[].elapsed_ms` | integer | Measured duration of the feature.",
			"| `verification.contamination` | object | `feature`, `task`, `cause` and `paths` of the first contamination.",
		)
		// The values of the outcome and of the cause, and what a named run
		// gains.
		requireTerms(t, "the section", section,
			"the first of `blocked`, `failed` and `not-run` holds",
			"`proof-changed-tree`", "`tree-changed-before-proof`", "`identity-unavailable`",
			"A run with a feature name gains none of these fields",
		)

		scope := adoptDocumentSection(t, reference, "\n## Scope\n", "\n## ")
		requireTerms(t, "the scope section", scope, "`verify` reports `portfolio` for a run without a feature name")
	})

	t.Run("the pages", func(t *testing.T) {
		// After a merge: the run without a name, then the judgment. The
		// loop of named runs is gone.
		branches := read("docs/branches.md")
		recipe := adoptDocumentSection(t, branches, "\n## Prove again after the merge\n", "\n## ")
		requireTerms(t, "the recipe after a merge", recipe, "```bash\nwalden verify\nwalden release check\n```")
		for _, gone := range []string{"takes one feature per run", "for dir in .walden/specs"} {
			if strings.Contains(branches, gone) {
				t.Errorf("docs/branches.md still holds %q", gone)
			}
		}

		// The two producing jobs, and the release job with its named form.
		ci := read("docs/ci.md")
		produce := adoptDocumentSection(t, ci, "\n## Evidence in pipelines: produce and judge\n", "\n## ")
		for label, line := range map[string]string{
			"the report-only job": `(?m)^walden verify --check +# report-only: `,
			"the persisting job":  `(?m)^walden verify +# persisting: `,
		} {
			if !regexp.MustCompile(line).MatchString(produce) {
				t.Errorf("docs/ci.md does not show %s as the run without a feature name", label)
			}
		}
		if strings.Contains(produce, "walden verify <feature>") {
			t.Error("docs/ci.md still shows a producing job with a feature name")
		}
		release := adoptDocumentSection(t, ci, "\n## The release job\n", "\n## ")
		requireTerms(t, "the release job", release, "walden verify <feature> ")

		// The fifth form beside the four of today.
		workflow := read("docs/workflow.md")
		verify := adoptDocumentSection(t, workflow, "\n## 7. Verify\n", "\n## ")
		requireTerms(t, "the forms of verify", verify,
			"walden verify user-auth            # needed completed proofs in this feature only\n",
			"walden verify user-auth --all      # explicitly force every completed proof in this feature\n",
			"walden verify user-auth --check    # execute selected proofs without persisting evidence\n",
			"walden verify user-auth --task 2.3 # re-prove one completed task, for a repair\n",
			"walden verify                      # every feature in one run, on one code identity\n",
		)
	})

	t.Run("the changelog", func(t *testing.T) {
		// The section of the release that ships the run, or the unreleased
		// one until then: what stands above the heading of v0.16.3.
		above, _, found := strings.Cut(read("CHANGELOG.md"), "\n## [0.16.3]")
		if !found {
			t.Fatal("the changelog has no heading for v0.16.3")
		}
		var entries []string
		for _, line := range strings.Split(above, "\n") {
			if strings.HasPrefix(line, "- **") && strings.Contains(line, "`walden verify` without a feature name") {
				entries = append(entries, line)
			}
		}
		if len(entries) != 1 {
			t.Fatalf("the changelog holds %d entr(ies) on walden verify without a feature name above v0.16.3, want one", len(entries))
		}
		requireTerms(t, "the entry", entries[0],
			"one code identity", "captured before the first proof",
			"A run that becomes contaminated", "starts no further proof",
			"the proofs take the time they took before",
		)
	})
}
