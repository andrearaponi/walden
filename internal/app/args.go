package app

import (
	"fmt"
	"io"
	"strings"
)

// flagSpec declares one flag a command understands, for parsing and help.
type flagSpec struct {
	Name        string
	Description string
	// Placeholder names the value a value-flag consumes, e.g. "<phase>".
	Placeholder string
}

// commandSpec is the single source of truth for one command: its dispatch
// path, invocation syntax, summary, and known flags. Group commands carry
// subcommands instead of flags. The parser and both help renderers (global
// usage and per-command help) all read from this declaration, so parsing
// behavior and documentation cannot drift apart.
type commandSpec struct {
	Path    string
	Syntax  string
	Summary string
	// Details are optional help lines printed under the summary: the cycle a
	// group belongs to, or a command's preconditions, refusals and next step.
	Details     []string
	BoolFlags   []flagSpec
	ValueFlags  []flagSpec
	Subcommands []commandSpec
}

// leaves returns the runnable commands under this spec: the spec itself for
// leaf commands, or every nested leaf for group commands, in declaration order.
func (s commandSpec) leaves() []commandSpec {
	if len(s.Subcommands) == 0 {
		return []commandSpec{s}
	}
	var out []commandSpec
	for _, sub := range s.Subcommands {
		out = append(out, sub.leaves()...)
	}
	return out
}

// commandArgs is the parsed view of a command invocation. Flag reads go
// through the typed accessors, so a flag the spec never declared cannot be
// read by the command body.
type commandArgs struct {
	Positionals []string
	bools       map[string]bool
	values      map[string]string
	counts      map[string]int
}

// Bool reports whether a declared bool flag was passed.
func (a commandArgs) Bool(name string) bool { return a.bools[name] }

// Value returns the argument a declared value flag consumed, or "".
func (a commandArgs) Value(name string) string { return a.values[name] }

// Count reports how many times a value flag was passed; Value keeps the last.
func (a commandArgs) Count(name string) int { return a.counts[name] }

// parseOutcome is the triage verdict for one invocation. Exactly one of the
// three states holds: help requested, unusable arguments (Err), or parsed.
type parseOutcome struct {
	// Help is true when --help or -h appears anywhere in the arguments. It
	// is resolved before positional validation, so a help request never
	// turns into a "feature not found" error.
	Help bool
	// Err reports an unknown flag-shaped argument or a value flag missing
	// its value. The command must emit it and exit non-zero without acting.
	Err error
	// JSONMode is true when --json appears anywhere, so even flag errors
	// honor the JSON envelope contract.
	JSONMode bool
}

// parseCommandArgs triages raw arguments against a command's declaration.
// Flags and positionals may interleave in any order.
func parseCommandArgs(spec commandSpec, args []string) (commandArgs, parseOutcome) {
	outcome := parseOutcome{}
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			outcome.Help = true
		}
		if arg == "--json" {
			outcome.JSONMode = true
		}
	}
	if outcome.Help {
		return commandArgs{}, outcome
	}

	boolNames := make(map[string]bool, len(spec.BoolFlags))
	for _, f := range spec.BoolFlags {
		boolNames[f.Name] = true
	}
	valueNames := make(map[string]bool, len(spec.ValueFlags))
	for _, f := range spec.ValueFlags {
		valueNames[f.Name] = true
	}

	parsed := commandArgs{
		Positionals: []string{},
		bools:       map[string]bool{},
		values:      map[string]string{},
		counts:      map[string]int{},
	}

	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case boolNames[arg]:
			parsed.bools[arg] = true
		case valueNames[arg]:
			if index+1 >= len(args) {
				outcome.Err = fmt.Errorf("%s requires a value: run 'walden %s --help'", arg, spec.Path)
				return commandArgs{}, outcome
			}
			parsed.values[arg] = args[index+1]
			parsed.counts[arg]++
			index++
		case strings.HasPrefix(arg, "-"):
			outcome.Err = fmt.Errorf("unknown flag %s for %q: run 'walden %s --help'", arg, spec.Path, spec.Path)
			return commandArgs{}, outcome
		default:
			parsed.Positionals = append(parsed.Positionals, arg)
		}
	}

	return parsed, outcome
}

// printCommandHelp renders one command's usage: syntax, summary, and flags
// for leaf commands; the subcommand list for group commands.
func printCommandHelp(w io.Writer, spec commandSpec) {
	_, _ = fmt.Fprintf(w, "Usage:\n  %s %s\n      %s\n", binaryName, spec.Syntax, spec.Summary)
	if len(spec.Details) > 0 {
		_, _ = fmt.Fprintln(w)
		for _, line := range spec.Details {
			_, _ = fmt.Fprintf(w, "  %s\n", line)
		}
	}

	if len(spec.Subcommands) > 0 {
		_, _ = fmt.Fprintln(w, "\nSubcommands:")
		for _, sub := range spec.Subcommands {
			_, _ = fmt.Fprintf(w, "  %s\n      %s\n", sub.Syntax, sub.Summary)
		}
		_, _ = fmt.Fprintf(w, "\nRun '%s <subcommand> --help' for details on a subcommand.\n", binaryName)
		return
	}

	if len(spec.BoolFlags) > 0 || len(spec.ValueFlags) > 0 {
		_, _ = fmt.Fprintln(w, "\nFlags:")
		for _, f := range spec.BoolFlags {
			_, _ = fmt.Fprintf(w, "  %-18s %s\n", f.Name, f.Description)
		}
		for _, f := range spec.ValueFlags {
			label := f.Name
			if f.Placeholder != "" {
				label += " " + f.Placeholder
			}
			_, _ = fmt.Fprintf(w, "  %-18s %s\n", label, f.Description)
		}
	}
}

var jsonFlag = flagSpec{Name: "--json", Description: "Emit machine-readable JSON instead of text"}

// emptyRunDetail is the help line of the commands whose proofs can warn about
// an empty test run.
const emptyRunDetail = "A proof that passes while go test ran no test warns and keeps its exit code: assert the test by name with -v and expect_output."

// selfProofRemedy is what a plan author changes when a step is refused.
const selfProofRemedy = "in the plan, remove the step or narrow it to walden verify <feature> --task <another task>."

// selfProofDetail is the help line of the commands that run proofs: one that
// a proof step started is refused when it would run the proof of that step.
const selfProofDetail = "Refused, running nothing, when a proof step started the command and the command would run the proof of that step's task again: " + selfProofRemedy

// selfProofApplyDetail is the same line for adopt, which runs proofs only
// with --apply.
const selfProofApplyDetail = "--apply is refused, running nothing, when a proof step started the command and it would run the proof of that step's task again: " + selfProofRemedy

// stopDetail and stopLimitsDetail are the help lines on what stops a running
// proof and what does not.
const stopDetail = "A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL."
const stopLimitsDetail = "A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts."

// probeRefusalDetail is the help line of evidence status, which runs probes
// and no proof.
const probeRefusalDetail = "Refused, running nothing, when an environment probe of the same repository started the command, which would run the probe again: remove the Walden command from the probe in .walden/environment.md."

// unresolvedContentDetail is the help line of the review commands, which
// refuse a document holding unresolved content.
const unresolvedContentDetail = "An open [decision: …] marker or an HTML comment that never closes refuses the command, naming its body line: resolve the marker or close the comment, or quote it in a code span, a fenced block or a proof line of tasks.md."

// commandRegistry declares every walden command. Dispatch paths, help output,
// and flag parsing all derive from this table.
var commandRegistry = []commandSpec{
	{
		Path:      "version",
		Syntax:    "version [--json]",
		Summary:   "Print the CLI and schema version",
		BoolFlags: []flagSpec{jsonFlag},
	},
	{
		Path:    "update",
		Syntax:  "update [--check] [--version <tag>] [--json]",
		Summary: "Update the walden binary from GitHub releases",
		BoolFlags: []flagSpec{
			{Name: "--check", Description: "Report the available update without applying it"},
			jsonFlag,
		},
		ValueFlags: []flagSpec{
			{Name: "--version", Description: "Pin the update to a release tag", Placeholder: "<tag>"},
		},
	},
	{
		Path:    "repo",
		Syntax:  "repo <subcommand>",
		Summary: "Repository-level operations",
		Subcommands: []commandSpec{
			{
				Path:    "repo init",
				Syntax:  "repo init [--json]",
				Summary: "Initialize Walden in the current repository",
				Details: []string{
					"Creates the bootstrap files that are missing and keeps every file that exists.",
					"The only change to an existing file is the version of the workflow's walden install target, set to the version of this CLI.",
					"A workflow that names no walden install target is kept as it is, with a warning.",
					"To regenerate a file from its template, delete it and run the command again.",
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
		},
	},
	{
		Path:    "feature",
		Syntax:  "feature <subcommand>",
		Summary: "Feature spec operations",
		Subcommands: []commandSpec{
			{
				Path:      "feature init",
				Syntax:    "feature init <name> [--json]",
				Summary:   "Scaffold a new feature spec",
				BoolFlags: []flagSpec{jsonFlag},
			},
		},
	},
	{
		Path:      "status",
		Syntax:    "status <feature> [--json]",
		Summary:   "Show a feature's phase, blockers, and next action",
		BoolFlags: []flagSpec{jsonFlag},
	},
	{
		Path:      "reconcile",
		Syntax:    "reconcile <feature> [--json]",
		Summary:   "Re-sync the approval chain after upstream edits",
		BoolFlags: []flagSpec{jsonFlag},
	},
	{
		Path:    "lesson",
		Syntax:  "lesson <subcommand>",
		Summary: "Lessons-learned operations",
		Subcommands: []commandSpec{
			{
				Path:      "lesson log",
				Syntax:    "lesson log --feature <name> --phase <phase> --trigger <text> --lesson <text> --guardrail <text> [--json]",
				Summary:   "Append a structured lesson to .walden/lessons.md",
				BoolFlags: []flagSpec{jsonFlag},
				ValueFlags: []flagSpec{
					{Name: "--feature", Description: "Feature the lesson belongs to", Placeholder: "<name>"},
					{Name: "--phase", Description: "Workflow phase that produced the lesson", Placeholder: "<phase>"},
					{Name: "--trigger", Description: "Event that triggered the lesson", Placeholder: "<text>"},
					{Name: "--lesson", Description: "Mistake pattern to remember", Placeholder: "<text>"},
					{Name: "--guardrail", Description: "Rule that would have prevented it", Placeholder: "<text>"},
				},
			},
		},
	},
	{
		Path:    "task",
		Syntax:  "task <subcommand>",
		Summary: "Task execution operations",
		Subcommands: []commandSpec{
			{
				Path:      "task status",
				Syntax:    "task status <feature> [--json]",
				Summary:   "Show execution readiness and the next runnable task",
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:      "task start",
				Syntax:    "task start <feature> [task-id] [--json]",
				Summary:   "Resolve normalized execution context for a task",
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:      "task complete",
				Syntax:    "task complete <feature> <task-id> [--json]",
				Summary:   "Run a task's proofs and mark it complete",
				Details:   []string{emptyRunDetail, selfProofDetail, stopDetail, stopLimitsDetail},
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:      "task complete-all",
				Syntax:    "task complete-all <feature> [--json]",
				Summary:   "Complete all runnable tasks in order",
				Details:   []string{emptyRunDetail, selfProofDetail, stopDetail, stopLimitsDetail},
				BoolFlags: []flagSpec{jsonFlag},
			},
		},
	},
	{
		Path:    "verify",
		Syntax:  "verify [<feature>] [--all] [--check] [--task <id>] [--json]",
		Summary: "Re-prove completed tasks against the current code and refresh evidence",
		Details: []string{
			"Without a feature name every feature under .walden/specs is verified in one run, in name order, on one code identity: --all and --check then apply to every feature, and --task needs a feature name.",
			"A run without a feature name that becomes contaminated starts no further proof and leaves the rest as it was. It saves each ledger when its feature has finished, so an interrupted run keeps the features it finished.",
			"A run without a feature name executes a command once: a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout, and is judged by its own expected exit code and output.",
			"The record names the step that executed. A step that repeats one of its own task, a step of a delivery proof and a step whose execution started Walden on the root execute anyway, and a run with a feature name executes every step.",
			"A superseded task is skipped with or without --all, and --task refuses it. Every referenced statement must transfer to an independent owner: an approved, fresh declarer that can reach a live criterion without returning to the target feature. Otherwise ordinary proof selection applies.",
			"--task re-proves one completed leaf task for a repair and leaves every other record as it is.",
			"Refused, running nothing, with --all, when repeated or empty, or for an id that is not a completed leaf task.",
			"It proves nothing about the feature: release check still judges every task, so finish with walden verify <feature>.",
			emptyRunDetail,
			"A delivered task is not proven again, with or without --all, and --task refuses it.",
			"On a tree without uncommitted changes outside .walden/, a run without --task also proves each completed delivery task that holds neither an attestation nor a pass that awaits adoption, and a pass attests it.",
			"A recorded pass that awaits adoption, recorded before the plan declared the delivery, is left for walden adopt <feature>; only --task proves its task again.",
			selfProofDetail,
			stopDetail,
			stopLimitsDetail,
		},
		BoolFlags: []flagSpec{
			{Name: "--all", Description: "Re-prove every completed task except delivered or superseded tasks and passes that await adoption"},
			{Name: "--check", Description: "Report without persisting evidence"},
			jsonFlag,
		},
		ValueFlags: []flagSpec{
			{Name: "--task", Description: "Re-prove one completed task unless delivered or superseded", Placeholder: "<id>"},
		},
	},
	{
		Path:    "adopt",
		Syntax:  "adopt [<feature>] [--apply] [--json]",
		Summary: "Plan or apply brownfield adoption: seal recorded approvals, re-prove unrecorded work",
		Details: []string{
			"A document approved before fingerprints blocks its feature when the upstream approval time it records differs from the upstream's: nothing in that feature is sealed; run walden reconcile <feature> and approve again.",
			"The plan warns when a sealed document records an upstream approval time that differs from the upstream's: the upstream was approved again without a change, or a backfill by v0.10.0 to v0.15.2 joined them without a review.",
			"--apply seals as an attestation the recorded pass of a completed delivery task, without executing its proof, when the pass was recorded before the plan declared the delivery; the plan names each pass it can seal with the commit that holds its tree.",
			"A pass is left unsealed when its execution provenance is not supported or its proof differs from the approved one in more than the declaration: --apply proves its task again.",
			"A pass is also left unsealed when no commit among the last 200 reachable from HEAD holds its tree, or when its statements cannot be shown to read as they did: the pass stays, and walden verify <feature> --task <id> proves its task again.",
			selfProofApplyDetail,
			stopDetail,
			stopLimitsDetail,
		},
		BoolFlags: []flagSpec{
			{Name: "--apply", Description: "Execute the plan: seal absent fingerprints and recorded delivery passes, re-prove evidence"},
			jsonFlag,
		},
	},
	{
		Path:    "evidence",
		Syntax:  "evidence <subcommand>",
		Summary: "Execution evidence operations",
		Subcommands: []commandSpec{
			{
				Path:    "evidence status",
				Syntax:  "evidence status <feature> [--json]",
				Summary: "Report each completed task's derived evidence state and what changed since its proof ran",
				Details: []string{
					"Before the tasks: what the current code identity is made of, the commit and each uncommitted path, untracked ones marked.",
					"Under a task whose code is stale: the paths that changed, were added or were removed since its proof ran.",
					"Under a task whose specification is stale: the approvals that changed and the statements it names that changed or are no longer defined.",
					"Under a task whose record keeps step durations: how long that recorded execution took.",
					"An explanation is exact or withheld: when a record lacks a fact, names a commit that is not in this repository, or keeps facts that do not rebuild its code identity, the report says so and names no path or statement. Re-proving the task writes a record with the facts available then.",
					"Text lists show the first 10 items and the number omitted; --json carries them whole.",
					"A delivered task is reported with the commit it was attested on, marked when adoption sealed the attestation, and with no explanation of later changes; a completed delivery task without an attestation says why its recorded pass is not one and what attests it.",
					"A superseded task is reported with the declaring feature(s) that supersede or retire all of its referenced statements, and with no staleness explanation.",
					probeRefusalDetail,
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
		},
	},
	{
		Path:    "trace",
		Syntax:  "trace <feature> [--markdown] [--json]",
		Summary: "Report each statement of a feature with the proof steps that cover it and their evidence state",
		Details: []string{
			"A row is one statement, a criterion or a non-functional requirement or constraint the plan names, with one proof step whose covers lists it and the evidence state of the leaf task that step belongs to.",
			"A hole is a criterion that no leaf task names (unnamed), a criterion that no proof step covers (uncovered), or a covered statement whose leaf task is neither verified nor delivered (not-standing).",
			"Only effective supersedes or retires links exclude a statement from holes: the declarer needs an independent owner reachable without returning to the target feature. A qualifies link only annotates.",
			"The summary counts the holes of each kind, and they are listed in that order: the criteria that lack a proof come first.",
			"Text by default; --markdown prints a table and the holes, to paste into a pull request; --json carries every field.",
			"Text and --markdown show a command of more than 120 characters cut to 120, the last one being …; --json carries it whole, with the design references of each leaf task as the plan writes them.",
			"A report and not a gate: it exits 0 with holes, writes nothing in the repository and runs no proof. walden release check judges, and walden evidence status explains a state.",
		},
		BoolFlags: []flagSpec{
			{Name: "--markdown", Description: "Print a Markdown table and the list of holes, and nothing else"},
			jsonFlag,
		},
	},
	{
		Path:    "release",
		Syntax:  "release <subcommand>",
		Summary: "Release certification operations",
		Subcommands: []commandSpec{
			{
				Path:    "release check",
				Syntax:  "release check [<feature>] [--strict] [--allow-pending --reason <text>] [--json]",
				Summary: "Certify the repository (or one feature) as releasable: chain, validation, decisions, evidence, worktree",
				Details: []string{
					"A delivered task satisfies the evidence criterion without being proven again: the verdict lists it with the commit it was attested on, and a releasable verdict states the number of delivered tasks in its summary.",
					"For each feature the verdict lists the statements that only delivery proofs cover.",
					"A superseded task satisfies the evidence criterion without blocking or being counted as pending: a releasable verdict states the number of superseded tasks in its summary, and --strict binds requirements.md for indirect and rejected declarers too. Without an independent owner reachable without returning to the target feature, ordinary evidence rules apply.",
				},
				BoolFlags: []flagSpec{
					{Name: "--strict", Description: "Also require committed .walden/ state (final certification)"},
					{Name: "--allow-pending", Description: "Waive pending tasks for this verdict; requires --reason"},
					jsonFlag,
				},
				ValueFlags: []flagSpec{
					{Name: "--reason", Description: "The recorded justification for waiving pending tasks", Placeholder: "<text>"},
				},
			},
		},
	},
	{
		Path:    "validate",
		Syntax:  "validate [<feature>] [--all] [--json]",
		Summary: "Check EARS, traceability, and freshness (all features when no name is given)",
		Details: []string{
			"Also fails when the evidence ledger of a feature, .walden/evidence/<feature>.json, cannot be read: after a merge that left conflict markers in it, for instance.",
			"A ledger that is missing or readable does not change the verdict: evidence status, verify and release check judge its content.",
		},
		BoolFlags: []flagSpec{
			{Name: "--all", Description: "Validate the full spec, not just the current phase"},
			jsonFlag,
		},
	},
	{
		Path:    "review",
		Syntax:  "review <subcommand>",
		Summary: "Review gate operations",
		Subcommands: []commandSpec{
			{
				Path:      "review open",
				Syntax:    "review open <feature> --phase <phase> [--json]",
				Summary:   "Open the review gate (move to in-review)",
				Details:   []string{unresolvedContentDetail},
				BoolFlags: []flagSpec{jsonFlag},
				ValueFlags: []flagSpec{
					{Name: "--phase", Description: "Target requirements|design|tasks", Placeholder: "<phase>"},
				},
			},
			{
				Path:      "review approve",
				Syntax:    "review approve <feature> --phase <phase> [--json]",
				Summary:   "Approve the review gate (move to approved)",
				Details:   []string{unresolvedContentDetail},
				BoolFlags: []flagSpec{jsonFlag},
				ValueFlags: []flagSpec{
					{Name: "--phase", Description: "Target requirements|design|tasks", Placeholder: "<phase>"},
				},
			},
		},
	},
	{
		Path:    "consolidate",
		Syntax:  "consolidate <subcommand>",
		Summary: "Contract consolidation: report changes since the last consolidation and maintain the current-contract view",
		Details: []string{
			"The cycle:",
			"  1. walden status suggests a consolidation when two specifications changed their approved requirements since the last one, and reports it due at three or more; walden feature init and walden release check repeat the due warning. Warnings never block.",
			"  2. walden consolidate (read-only) reports the pending changes, the features linked to them, deterministic findings, the comparisons (each changed statement with its previous text and its linked feature references) and a deduplicated Linked statements section listing each non-pending linked feature once.",
			"  3. Compare each pending change with its linked statements. Record the outcome per pending feature under ## Coherence Review in .walden/contracts.md, citing the compared statements as `feature#ID` in inline code; propose fixes as normal revisions of the affected specifications; update the feature sections of the view.",
			"  4. walden consolidate open puts the view in review; present it to the user.",
			"  5. walden consolidate approve, only after the user's explicit approval, records the checkpoint; the pending count restarts from zero.",
			"On an existing portfolio, run walden consolidate start once before the first consolidation.",
			"Never edit .walden/consolidation.json or the view frontmatter by hand.",
		},
		Subcommands: []commandSpec{
			{
				Path:    "consolidate report",
				Syntax:  "consolidate report [--json]",
				Summary: "Report pending contract changes, the review scope, findings and comparisons (read-only; also plain walden consolidate)",
				Details: []string{
					"Read-only: writes nothing and runs no proofs.",
					"Shows tracking, pending changes, backlog, threshold, view state, the review scope with link reasons and widely cited files, deterministic findings (missing-file, dangling-reference, reserved-reuse, view-mismatch, coherence-review, statement-link), the comparisons, the deduplicated linked statements (each non-pending linked feature listed once), Statement links declared in approved, fresh ### Impact On Existing Contracts tables (Qualify, Supersede/Replace, Retire), and each feature's identifiers.",
					"The list shows effective links. A transfer needs an independent owner reachable without returning to the target feature; refusals are advisory statement-link findings.",
					"The next action names the step to take.",
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:    "consolidate start",
				Syntax:  "consolidate start [--json]",
				Summary: "Start consolidation tracking; approved features become the unconsolidated backlog",
				Details: []string{
					"Run once per repository; refused once tracking has started.",
					"Records every approved, fresh feature as the unconsolidated backlog in .walden/consolidation.json and creates .walden/contracts.md in draft when absent.",
					"Then consolidate the backlog in small batches when the user asks.",
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:    "consolidate open",
				Syntax:  "consolidate open [--json]",
				Summary: "Put .walden/contracts.md in review; refused while it disagrees with the specifications or its coherence review is incomplete",
				Details: []string{
					"Refused, changing nothing, while the view omits a covered feature or identifier, or lists one that does not exist.",
					"While changes are pending, also refused until ## Coherence Review holds one non-empty ### <feature> entry per pending feature, citing one of its linked statements as `feature#ID` in inline code, and no entry for other features.",
					"Then present the view to the user; approve it only after their explicit approval.",
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
			{
				Path:    "consolidate approve",
				Syntax:  "consolidate approve [--json]",
				Summary: "After the user's explicit approval, seal the reviewed view and record the consolidation checkpoint",
				Details: []string{
					"Run only after the user's explicit approval of the view.",
					"Requires the view in review, no mismatch, a complete coherence review and approved, fresh requirements for every covered feature; a revision still in review must be approved first.",
					"Seals the view and records the checkpoint in .walden/consolidation.json; the pending count restarts from zero.",
				},
				BoolFlags: []flagSpec{jsonFlag},
			},
		},
	},
}

// commandSpecByPath resolves a registry entry by its dispatch path.
func commandSpecByPath(path string) commandSpec {
	for _, spec := range commandRegistry {
		if spec.Path == path {
			return spec
		}
		for _, sub := range spec.Subcommands {
			if sub.Path == path {
				return sub
			}
		}
	}
	return commandSpec{Path: path, Syntax: path, Summary: ""}
}

// buildCommandUsages derives the flat global usage table from the registry,
// preserving declaration order.
func buildCommandUsages() []commandUsage {
	var usages []commandUsage
	for _, spec := range commandRegistry {
		for _, leaf := range spec.leaves() {
			usages = append(usages, commandUsage{Syntax: leaf.Syntax, Summary: leaf.Summary})
		}
	}
	return usages
}

// triageArgs runs the shared parse for one leaf command and resolves the two
// short-circuit outcomes uniformly: help goes to stdout with exit 0, an
// argument error goes through emitResult (JSON envelope when --json was
// passed) with exit 1. When handled is true the caller must return code.
func triageArgs(commandPath, emitName string, args []string, stdout, stderr io.Writer) (commandArgs, bool, int) {
	spec := commandSpecByPath(commandPath)
	parsed, outcome := parseCommandArgs(spec, args)
	if outcome.Help {
		printCommandHelp(stdout, spec)
		return commandArgs{}, true, 0
	}
	if outcome.Err != nil {
		return commandArgs{}, true, emitResult(emitName, errorResult(outcome.Err), outcome.JSONMode, stdout, stderr)
	}
	return parsed, false, 0
}

// groupHelp answers --help/-h at a group dispatcher when it is the first
// argument (e.g. `walden task --help`). Later positions belong to the
// subcommand, which renders its own leaf help.
func groupHelp(commandPath string, args []string, stdout io.Writer) bool {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		printCommandHelp(stdout, commandSpecByPath(commandPath))
		return true
	}
	return false
}
