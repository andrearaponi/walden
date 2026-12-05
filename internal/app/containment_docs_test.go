package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// requireTerms fails for every term the text does not hold.
func requireTerms(t *testing.T, label, text string, terms ...string) {
	t.Helper()
	for _, term := range terms {
		if !strings.Contains(text, term) {
			t.Errorf("%s does not say %q", label, term)
		}
	}
}

func TestContainmentDocumentation(t *testing.T) {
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

		// One section, between Evidence and Certification.
		evidence := strings.Index(cli, "\n## Evidence\n")
		running := strings.Index(cli, "\n## Running proofs\n")
		certification := strings.Index(cli, "\n## Certification\n")
		if evidence < 0 || running < evidence || certification < running {
			t.Fatalf("the section Running proofs is not between Evidence and Certification: the three headings are at %d, %d and %d", evidence, running, certification)
		}
		if count := strings.Count(cli, "\n## Running proofs\n"); count != 1 {
			t.Fatalf("the reference has %d sections named Running proofs", count)
		}
		section := cli[running:certification]

		// Two parts: the refusal, then the stop.
		refusal, stop, found := strings.Cut(section, "\n### How a step is stopped\n")
		if !found || !strings.Contains(refusal, "\n### A proof that would run inside itself is refused\n") {
			t.Fatalf("the section does not have its two parts:\n%s", section)
		}

		requireTerms(t, "the section, before its parts", refusal,
			"`walden task complete`, `walden task complete-all`, `walden verify` and `walden adopt --apply` run proof steps",
			"`walden evidence status` run the environment probes",
		)
		// The variable and the shape of its value.
		requireTerms(t, "the part on the refusal", refusal,
			"`WALDEN_PROOF_CHAIN`", "a JSON list", "outermost first", "its own last",
			"`root`, `feature` and `task` for a proof", "`root` and `probe` for a probe",
			"do not set it by hand",
		)
		// The four refusals.
		requireTerms(t, "the part on the refusal", refusal,
			"before it runs anything", "it is refused in four cases",
			"It would run the proof of a task that is in the chain",
			"`walden task complete` and `walden verify --task` on that task",
			"`walden verify` without `--task`, `walden task complete-all` and `walden adopt --apply` on the feature of that task",
			"A step that verifies the feature of its own task is such a command",
			"the third command of a cycle through two features",
			"The answer is the same whatever tasks are completed or verified",
			"It runs environment probes, and a probe of the same repository is in the chain",
			"The chain holds eight entries",
			"The variable holds a text that is not a chain",
		)
		// What a refused command does and prints, and the remedy.
		requireTerms(t, "the part on the refusal", refusal,
			"A refused command starts no process and writes no file",
			"names the task or the probe that is running, or the limit, and then the chain",
			"when the variable holds no chain, the error names the variable and quotes its value",
			"printed on standard error", "`ok: false`", "the exit status is `1`",
			"The step that launched the command fails as on any unexpected exit code",
			"a revision of the plan", "remove the step", "`walden verify <feature> --task <another task>`",
			"remove the Walden command from the probe in `.walden/environment.md`",
		)
		// What is not refused.
		requireTerms(t, "the part on the refusal", refusal,
			"Nothing else is refused",
			"another feature", "another task of its own feature with `--task`", "a repository in another directory",
			"`walden evidence status` runs no proof: under a proof it answers as outside",
			"`walden adopt` without `--apply`, never read the chain",
		)
		// The limit of a cleared environment.
		requireTerms(t, "the part on the refusal", refusal,
			"The chain travels in the environment",
			"clears its environment", "`env -i`, `sudo` or a container",
			"a recursion through such a step is not seen",
			"only a limit on the processes of the container or of the host bounds it",
		)

		// The two stages and their times.
		requireTerms(t, "the part on the stop", stop,
			"at its timeout", "`SIGINT`, `SIGTERM` or `SIGHUP` reaches Walden",
			"A stop has two stages", "`SIGTERM` to the process group of the step", "then `SIGKILL` to that group",
			"a grace period of four seconds",
			"A Walden command that the step started receives the `SIGTERM`, stops its own step in the same way and then ends",
			"half a second shorter for each command above it",
			"A stop holds its command for at most ten seconds",
		)
		// What a stop signal does to the running proof, to the ledger and
		// to the exit status.
		requireTerms(t, "the part on the stop", stop,
			"At a timeout the step fails, naming the timeout",
			"`walden verify` goes on to its next proof", "`walden task complete-all` ends at the task that failed",
			"A stop signal is not a failure",
			"no further step or probe starts",
			"recorded neither as passed nor as failed",
			"prints no result and ends by the signal", "`130`, `143` or `129`",
			"An interrupted `walden verify` leaves the ledger as it was before the run",
			"An interrupted `walden task complete-all` keeps the tasks it had completed",
			"an interrupted `walden adopt --apply` the features it had saved",
		)
		// The signals that stay ignored.
		requireTerms(t, "the part on the stop", stop,
			"A Walden started with `SIGHUP` or `SIGINT` ignored", "`nohup`", "keeps ignoring that signal",
			"`SIGTERM` ends Walden even when it was started with it ignored",
		)
		// What stays outside a stop.
		requireTerms(t, "the part on the stop", stop,
			"Some things stay outside a stop",
			"A process that left the process group of its step", "a daemon with a session of its own", "a container", "a shell job under `set -m`",
			"a Walden that is killed outright", "by `SIGKILL` or by the memory killer of the kernel",
			"a nested Walden of v0.16.1 or earlier", "it keeps running",
			"behind a step that cleared its environment", "takes the grace period of an outermost command",
			"before it has killed a process that ignores `SIGTERM`",
			"`SIGQUIT`: it ends Walden at once and leaves the proof running",
			"Windows, where Walden controls no process",
		)
		// What a stop leaves where nothing collects orphans: said after the
		// list, because a zombie is not outside a stop.
		_, afterList, listed := strings.Cut(stop, "Windows, where Walden controls no process.\n")
		if !listed {
			t.Fatalf("the list of what stays outside a stop does not end with Windows:\n%s", stop)
		}
		requireTerms(t, "the part on the stop, after its list", afterList,
			"In a container whose process 1 collects no orphans, a stop can leave zombies",
			"a process of the step that outlived its parent runs nothing more",
			"keeps its entry in the process table", "counts against a limit on processes", "until the container ends",
			"an init as process 1",
		)

		// The entry of task complete no longer says only that expiry kills
		// the group of the step, and leads to the section.
		entry := adoptDocumentSection(t, cli, "\n### `walden task complete <feature> <task-id> [--json]`\n", "\n### ")
		requireTerms(t, "the entry of task complete", entry,
			"expiry stops the step and fails the proof",
			"[Running proofs](#running-proofs) says how a step is stopped and when a step that launches Walden is refused",
		)
		if strings.Contains(cli, "expiry kills the step's process group") {
			t.Error("the reference still says that expiry kills the process group of the step")
		}
	})

	t.Run("the spec format reference", func(t *testing.T) {
		format := read("docs/reference/spec-format.md")
		var beside string
		for _, line := range strings.Split(format, "\n") {
			if strings.HasPrefix(line, "  - `timeout:`") {
				if beside != "" {
					t.Fatal("the reference describes timeout: twice")
				}
				beside = line
			}
		}
		if beside == "" {
			t.Fatal("the reference has no entry for timeout:")
		}
		requireTerms(t, "the text beside timeout:", beside,
			"At expiry Walden stops the step and fails the proof naming the budget",
			"A stop has two stages", "`SIGTERM` to the process group of the step", "then `SIGKILL` for what is still running after a grace period",
			"holds the command for at most ten seconds",
			"A Walden command that the step started stops its own proof before it ends",
			"stay outside a stop",
			"a process that left the process group of its step", "a Walden that is killed outright", "Windows, where Walden controls no process",
			"[Running proofs](cli.md#running-proofs)", "when a step that launches Walden is refused",
		)
		// What the entry said before, and still says.
		requireTerms(t, "the text beside timeout:", beside,
			"positive Go duration (`90s`, `30m`) bounding the step; default 10 minutes.",
			"A *declared* timeout participates in the task-definition fingerprint; the default does not.",
		)
		if strings.Contains(format, "Expiry kills the step's process group") {
			t.Error("the reference still says only that expiry kills the process group of the step")
		}
	})

	// The page on the lifecycle described the timeout in the words the two
	// references no longer use: no page keeps them.
	t.Run("no page says that expiry only kills", func(t *testing.T) {
		pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		reference, err := filepath.Glob(filepath.Join(root, "docs", "reference", "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		pages = append(append(pages, reference...), filepath.Join(root, "README.md"), filepath.Join(root, "skill", "walden", "SKILL.md"))
		if len(pages) < 10 {
			t.Fatalf("only %d pages were found", len(pages))
		}
		for _, page := range pages {
			data, err := os.ReadFile(page)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(string(data)), "expiry kills") {
				t.Errorf("%s still says that expiry kills the process group of the step", page)
			}
		}
		lifecycle := read("docs/lifecycle.md")
		requireTerms(t, "the page on the lifecycle", lifecycle,
			"expiry stops the step's whole process group, with `SIGTERM` and then `SIGKILL`, and fails the proof naming the exceeded budget",
			"[Running proofs](reference/cli.md#running-proofs)",
		)
	})

	t.Run("the changelog", func(t *testing.T) {
		// The section of the release that ships the change, or the
		// unreleased one until then: what stands above the heading of
		// v0.16.1.
		changelog := read("CHANGELOG.md")
		above, _, found := strings.Cut(changelog, "\n## [0.16.1]")
		if !found {
			t.Fatal("the changelog has no heading for v0.16.1")
		}
		entries := map[string]string{}
		var order []string
		group := ""
		for _, line := range strings.Split(above, "\n") {
			switch {
			case strings.HasPrefix(line, "## "), strings.HasPrefix(line, "### "):
				group = line
			case strings.HasPrefix(line, "- **"):
				for label, opening := range map[string]string{
					"refusal": "- **Breaking (proof execution contract): a command that would run a proof already running above it is refused.**",
					"stop":    "- **A timeout and a stop signal stop nested proofs.**",
				} {
					if strings.HasPrefix(line, opening) {
						if _, twice := entries[label]; twice {
							t.Errorf("the entry of the %s is there twice", label)
						}
						entries[label] = line
						order = append(order, label)
						if group != "### Fixed" {
							t.Errorf("the entry of the %s is under %q, want a group of fixes", label, group)
						}
					}
				}
			}
		}
		if strings.Join(order, ", ") != "refusal, stop" {
			t.Fatalf("above the heading of v0.16.1 the changelog holds the entries [%s], want the refusal and then the stop", strings.Join(order, ", "))
		}
		if count := strings.Count(above, "Breaking (proof execution contract)"); count != 1 {
			t.Errorf("the label of the breaking change is there %d times", count)
		}

		requireTerms(t, "the entry of the refusal", entries["refusal"],
			"A proof step can launch Walden",
			"A plan whose step verifies the feature of its own task passed while that task was being completed",
			"the recursion ended when the host ran out of processes",
			"Such a plan could not be proven again once its code changed",
			"`WALDEN_PROOF_CHAIN`", "refuses, before it runs anything, a command that would run a proof of that chain",
			"a probe of the same repository", "a chain of eight entries", "cannot read the chain",
			"A plan whose step verifies its own feature therefore no longer completes",
			"remove the step, or narrow it with `--task` to another task, through a revision of the plan",
			"A step that clears its environment, as `env -i`, `sudo` or a container do, hides the chain",
		)
		requireTerms(t, "the entry of the stop", entries["stop"],
			"`SIGINT`, `SIGTERM` or `SIGHUP`",
			"stopped in two stages, `SIGTERM` to its process group and then `SIGKILL` for what is still running after a grace period",
			"at its timeout and when one of the three signals reaches Walden",
			"A Walden command in the group stops its own step before it ends",
			"A step that ignores `SIGTERM` holds its command for the grace period, four seconds outside a nest",
			"After a stop signal no further proof starts", "recorded neither as passed nor as failed", "Walden ends by the signal",
			"Outside the stop",
			"a process that left the process group of its step", "a Walden that is killed outright or belongs to an earlier release", "`SIGQUIT`", "Windows",
		)
	})
}
