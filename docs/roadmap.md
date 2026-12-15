# Roadmap

This is the public roadmap for Walden. It distinguishes committed open source work from exploratory and enterprise-only work.

## Current Release: v0.21.0

The open source core today includes:

- Deterministic CLI with all core commands
- Content-fingerprint freshness chain: tamper detection and provable approval binding on every spec document, with document schema versioning (`walden_schema_version: v1alpha1`) and preserved `x-` frontmatter extensions
- Versioned JSON output contract (`v0beta1`), honored on success and error paths alike
- AI skill for Claude Code, Codex, Copilot, and OpenCode, distributed through the Skills CLI independently of the binary
- One-liner installer consuming checksum-verified release binaries
- Self-update from GitHub releases (`walden update`) with fail-closed verification and rollback
- Execution evidence ledger: task completions bound to spec fingerprints and a code identity of the files under the Walden root, uncommitted ones included, whether the root is the top level of its repository or a subdirectory of it, derived states including explicit unattested legacy assurance, `walden verify` with per-proof identities and sticky contamination, per-step proof timeouts, `expect_exit`/`expect_output` assertions, and execution profiles with declared environment probes
- Portfolio verification (`walden verify` without a feature name): every feature proven again in one run, in name order, on one code identity captured before the first proof; a run that becomes contaminated starts no further proof and leaves what it did not run as it was; each feature ends with one of five outcomes, and each ledger is saved when its feature has finished
- One execution for a repeated command in a portfolio run: a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout, is judged by its own expected exit code and output, and its record names the step that executed; a run with a feature name, `walden task complete` and `walden adopt --apply` execute every step
- Contained proofs: every proof step and environment probe is stopped in two stages, `SIGTERM` to its process group and then `SIGKILL`, at its timeout and when `SIGINT`, `SIGTERM` or `SIGHUP` reaches Walden, and a Walden command that the step started stops its own proof first. Steps and probes receive the chain of what is running above them, and a command that would run a proof of that chain again is refused before it runs anything
- Stale evidence that explains itself: `walden evidence status` names the paths and the criteria that changed since a proof ran and shows what the current code identity is made of, and each record keeps how long its proof took. The code identity keeps covering the whole tree: a measurement on a real portfolio showed that narrowing it to declared inputs recovers almost no evidence and can keep a false green
- Delivery proofs: a plan can declare that a leaf's proof attests a delivery (`- Proof: delivery`), a fact that was true when the work shipped and is not expected to hold forever. Once the proof passes on a committed tree the task reads `delivered` with that commit and is not proven again; `walden release check` accepts it, names it and lists the statements that only delivery proofs cover, and `walden adopt --apply` seals a pass recorded before the declaration without executing its proof
- Criterion trace (`walden trace`): one read-only report that joins each acceptance criterion with the leaf tasks that name it, the proof steps that cover it and the evidence state of their leaf, and lists the holes by kind, a criterion without a proof apart from a proof that is not standing; as text, as a Markdown table for a pull request, or as JSON. It judges nothing: `walden release check` stays the gate
- Aggregate release gate (`walden release check`): one deterministic releasability verdict per declared feature/portfolio scope — chain freshness, full-spec validation, decision-marker lint, evidence states, clean-worktree policy — judging only, executing nothing; pending work blocks by default, with recorded waivers (`--allow-pending --reason`), completion classes, and a certified commit in every verdict
- Brownfield adoption lane (`walden adopt`): read-only classification and declared-step workload with explicit unavailable features, fingerprint backfill for recorded approvals, refused for a chain whose own record says it is stale, non-executing legacy binding/freshness/provenance assessment and explicitly scoped re-proving; apply retains failure/integrity diagnoses, final evidence assessments, persistence outcomes, task progress and measured durations
- Contract consolidation (`walden consolidate`): pending contract changes counted since the last consolidation, advisory reminders at two and three, a read-only report with the bounded review scope, deterministic findings, statement comparisons with deduplicated linked statements (each non-pending linked feature listed once in text and in `linked_statements` JSON), declared statement links (`Qualify`, `Supersede`/`Replace`, `Retire` from approved, fresh `### Impact On Existing Contracts` tables in `Statement links:` and `statement_links` JSON), and a CLI-checked current-contract view with its coherence review, sealed only after explicit approval
- A leaf task derives `superseded` only if it names or covers at least one defined statement and every such statement has an effective replacement or retirement. The declarer must reach a live acceptance criterion without returning to the target feature. Otherwise ordinary proof obligations remain. `walden verify` and `walden adopt` skip superseded tasks without rewriting their evidence. A named `walden release check --strict` binds indirect and rejected declarations that affect the verdict to `HEAD`.
- Portfolio performance: `release check`, `verify`, `adopt`, `task status` and `task complete-all` reuse the link index within each invocation. The [portfolio benchmarks](https://github.com/andrearaponi/walden/blob/main/docs/benchmarks.md) cover 50 to 500 features, with and without links.
- Retirement convention (`.walden/RETIRED.md`) and the `walden-history` companion skill for sourced chronicles over committed spec history
- Documentation pack (quickstart, lifecycle, workflow, adoption, CI including pull request evidence and criterion trace recipes, parallel branches, and full CLI/JSON/format references)
- Example project with shell-safe verification, validated in CI as a compatibility fixture
- Repository bootstrap and feature scaffolding templates (generated CI pinned to the generating version). `walden repo init` is safe to run again: it creates the files that are missing, keeps the ones that exist, and changes only the pin of an existing workflow
- Apache-2.0 license

## Near-Term (Open Source)

These improvements are planned for the open source core:

- **CLI polish** — improved error messages, help text, and edge case handling.
- **JSON contract stabilization** — now at `v0beta1`; move toward a stable `v1` schema as the contract matures.
- **Skill refinement** — tighter CLI delegation, fewer redundant instructions, better example conversations.
- **Additional examples** — backend service demo, multi-feature workflow example.
- **Multi-root identity** — code identity spanning multiple repositories, unblocking cross-repo proofs and multi-repo certification.
- **Rework provenance** — recording the origin of post-approval rework to close the loop between shipped specs and what they missed.

## Medium-Term (Enterprise, Exploratory)

These capabilities are under design but not committed:

- **GitHub App (read-only)** — listen to repository events and project spec state into GitHub Issues and Projects.
- **GitHub App (read-write)** — automate review gate transitions based on PR approvals and writeback frontmatter updates.
- **Governance pack** — organization-level repository templates, reusable workflows, and ruleset defaults.

## Long-Term (Enterprise, Target State)

These represent the full platform vision:

- **Multi-repo sync** — coordinated workflow state across an organization.
- **Org dashboards** — centralized metrics for delivery health, stale specs, and progress.
- **Assignment automation** — rule-based task assignment integrated with GitHub team membership.
- **Pilot and rollout model** — structured adoption path for large organizations.

## What Is Not Planned

- Replacing human review with automated approval
- Building a proprietary workflow engine separate from the open source CLI
- Vendor lock-in to any specific AI provider

## Versioning

The open source CLI follows semantic versioning. The JSON output contract is at `v0beta1` and remains pre-stable until the CLI stabilizes at v1.0.0, at which point it will bump to `v1` with a documented migration guide. Breaking CLI changes are documented in the changelog.
