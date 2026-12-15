# Spec File Format

The complete file-level contract: the `.walden/` layout, document frontmatter, EARS criteria, the task and proof grammar, and every convention file. Everything here is plain Markdown and JSON in your repository — reviewable, diffable, recoverable from git.

## Layout

```text
.walden/
  constitution.md          # optional stable project context (no approval workflow)
  environment.md           # optional declared toolchain probes
  lessons.md               # append-only structured lessons
  RETIRED.md               # retirement index (convention; created at first retirement)
  .gitignore               # excludes transient staging artifacts only
  specs/<feature>/
    requirements.md
    design.md
    tasks.md
  evidence/<feature>.json  # execution evidence ledger (committed, reviewed)
```

Feature names are kebab-case (`feature init` normalizes). A feature is a directory by contract; plain files under `specs/` are ignored.

## Frontmatter

Every spec document opens with YAML frontmatter:

```yaml
---
walden_schema_version: v1alpha1
status: draft            # draft | in-review | approved
approved_at:             # stamped at approval (UTC, RFC 3339)
last_modified: 2026-07-17T10:00:00Z
approved_fingerprint:    # sha256:… — recorded at approval
source_requirements_approved_at:      # design.md only
source_requirements_fingerprint:      # design.md only
source_design_approved_at:            # tasks.md only
source_design_fingerprint:            # tasks.md only
---
```

Rules the loader enforces:

- **Schema version.** `walden_schema_version: v1alpha1` is scaffolded on new documents and stamped on every CLI save (existing repositories migrate through normal use). A document declaring an unsupported version is refused, naming the declared version, the supported one, and the remedy. Documents without the field load as legacy.
- **Unknown fields are refused** — the writer's allowlist is the loader's rejection list, so a typo'd field cannot silently vanish on the next save.
- **`x-` extensions survive.** Fields prefixed `x-` (e.g. `x-tracking-url`) are preserved verbatim through every CLI mutation, serialized in lexicographic order after the core keys. They never participate in fingerprints: attaching metadata cannot invalidate an approval.

### Fingerprints

`approved_fingerprint` is SHA-256 over the document **body** — frontmatter never participates, so timestamps, status flips, and extensions don't break seals. One path-aware rule: for `tasks.md` only, checkbox states (`[ ]`/`[x]`) are normalized out — executing the plan is not editing the plan. Everywhere else, every body byte counts.

The `source_*` pairs chain approvals: design binds to the requirements fingerprint, tasks to the design's. Freshness derives from these fields alone; see [the lifecycle](../lifecycle.md#the-chain).

## `requirements.md`

Required structure (validated):

```markdown
# Requirements Document

## Introduction
## Requirements
### R1 <Short title>
**User Story:** As a <role>, I want <capability>, so that <benefit>
#### Acceptance Criteria
1. `R1.AC1` WHEN <trigger>, the system SHALL <response>
   - Acceptance check: <Observable success/failure distinction, not an implementation command>
## Non-Functional Requirements
- `NFR1` <requirement> (bridged by `R1.AC1`)
## Constraints And Dependencies
- `C1` <constraint>
## Out Of Scope
```

The skill adds an `Acceptance check:` continuation below each criterion. It is ordinary body text, separate from the EARS sentence; it does not add a required parser field or choose a test framework.

### EARS acceptance criteria

Every criterion has a stable ID (`R<n>.AC<m>`) and one EARS form, classified by the validator:

| Form | Shape |
| --- | --- |
| ubiquitous | `The system SHALL <response>` |
| event-driven | `WHEN <trigger>, the system SHALL <response>` |
| state-driven | `WHILE <state>, the system SHALL <response>` |
| optional | `WHERE <feature is present>, the system SHALL <response>` |
| unwanted | `IF <undesired condition>, THEN the system SHALL <response>` |
| complex | `[WHERE <feature>,] [WHILE <state>,] [WHEN <trigger>,] [IF <undesired condition>, THEN] the system SHALL <response>` with clauses of two or more kinds |

A condition keyword — `WHERE`, `WHILE` (or `DURING`), `WHEN`, `IF` — opens a clause at the start of the criterion or after a comma, in any letter case, and anywhere before `SHALL` when written in capitals. A keyword in lowercase or mixed case counts only at the start of the criterion or after a comma; anywhere else it is text of the clause around it, so `WHEN the user asks if the file exists, the system SHALL …` is event-driven. The form follows from the kinds of clause: none is ubiquitous, clauses of one kind give that kind's form, and any two or more kinds of clause form a complex criterion. EARS orders the clauses `WHERE` → `WHILE` → `WHEN`/`IF`, where `WHEN` and `IF` share the last place.

One `SHALL` per criterion (two SHALLs = two criteria); every clause needs text, and `IF` requires a matching `THEN` before the `SHALL`. The validator reports the form distribution and warns when no criterion has an unwanted-behavior (IF/THEN) clause, in any form — failure modes deserve criteria too. It also warns on clauses out of the EARS order, and on a criterion whose subject, the text between its last clause and `SHALL`, is the pronoun `it` or `they`, which leaves the reader to guess the component that responds. EARS warnings never fail validation; per criterion, they appear in the `ears_validation` entries of `walden validate --json`. IDs are the traceability currency: tasks and proofs reference them, and they should never be renumbered once referenced.

### Impact On Existing Contracts

An optional `### Impact On Existing Contracts` subsection under `## Introduction` can hold a Markdown pipe table (`| Operation | Existing contract | Proposed effect |`) declaring how the specification affects statements of earlier specifications:

- `Qualify` → `qualifies` (the older statement stays active, narrowed or extended)
- `Supersede` or `Replace` → `supersedes` (the newer specification replaces the older statement)
- `Retire` → `retires` (the older statement is retired without a successor)

`Add`, `Preserve`, unrecognized operations, and fenced code blocks emit no links. Each `` `feature#ID` `` span in the existing-contract column becomes one link, taking effect only while the declaring `requirements.md` is approved and fresh. For transfers, including `Retire`, require an independent owner: the declaring feature must reach a live AC without returning to the target feature. An unsupported declaration grants no exemption. Older specification files are never modified. See [Contract Consolidation](../consolidation.md#declared-statement-links).

## `design.md`

The validator requires six headings, checked for presence:

- `## Architecture`
- `## Options Considered`
- `## Simplicity And Elegance Review`
- `## Failure Modes And Tradeoffs`
- `## Verification Plan`
- `## Requirement Coverage`

The coverage table must map every `R*`/`NFR*` ID to what covers it. These are the only sections expanded by the canonical scaffold. Overview, components/interfaces, data models, error handling, security, testing strategy, and diagrams are optional additions when relevant.

The skill asks for a real alternative or a concise reason that none is meaningful. A non-applicable discussion may use one line rather than invented detail, but coverage and verification must remain substantive. Structural validation cannot establish the semantic quality of the design.

Open forks are parked as decision markers and recorded assumptions go in HTML comments: see [Unresolved content](#unresolved-content).

## `tasks.md`

A two-level plan; only leaf tasks execute:

```markdown
# Implementation Plan

- [ ] 1. <Top-level objective>
  - [ ] 1.1 <Concrete step>
    - Requirements: `R1.AC1`, `NFR1`
    - Design: <Design section name>
    - Verification:
      - command: ["go", "test", "-v", "-count=1", "-run", "^TestX$", "./internal/x"]
        expect_exit: 0
        expect_output: "--- PASS: TestX"
        timeout: 30m
        covers: ["R1.AC1"]
```

Per leaf task:

- **`Requirements:`** — acceptance-criterion IDs this task implements. Validated against known IDs.
- **`Design:`** — the design section it follows.
- **`Proof: delivery`** — optional, on a leaf task only: a metadata line at the indentation of `Requirements:`, before or after the `Verification:` block. It declares that the task's proof attests a delivery: a fact that was true when the work shipped, such as a version string in a document, and that is not expected to hold forever. A task without the line holds a regression proof, which must keep passing. `delivery` is the only value: any other value fails validation naming the task and the value, in a draft and in review, and so does the line on a task that has subtasks. The declaration is part of the task-definition fingerprint, so adding or removing it changes the task's definition. It is a change of the plan and needs the plan's approval: the CLI never adds or suggests it. See [Delivery proofs](../lifecycle.md#delivery-proofs).
- **`Verification:`** — one or more proof steps. Each step:
  - `command:` — argv as a JSON array; no shell interpretation, no quoting pitfalls.
  - `expect_exit:` — required exit code (default `0`).
  - `expect_output:` — substring the combined output must contain. Use it when appropriate to prevent a zero-test pass; native runner failure or structured results can also provide the anti-vacuity safeguard. Go's named PASS output needs `-v`, and `-count=1` disables test-cache reuse.
  - `timeout:` — positive Go duration (`90s`, `30m`) bounding the step; default 10 minutes. At expiry Walden stops the step and fails the proof naming the budget. A stop has two stages: `SIGTERM` to the process group of the step, then `SIGKILL` for what is still running after a grace period, and it holds the command for at most ten seconds. A Walden command that the step started stops its own proof before it ends. Three things stay outside a stop: a process that left the process group of its step, a Walden that is killed outright, and Windows, where Walden controls no process. See [Running proofs](cli.md#running-proofs), which also says when a step that launches Walden is refused. A *declared* timeout participates in the task-definition fingerprint; the default does not.
  - `covers:` — acceptance-criterion IDs the step asserts. The skill requires explicit mappings for asserted ACs; the kernel validates supplied IDs and reports reference coverage separately from task references. Declaring an ID does not prove the assertion is semantically sufficient. `covers: []` is equivalent to omitting `covers`: both declare a step that asserts no criterion and give the task the same definition fingerprint.

A proof can pass without testing anything: `go test` exits `0` when its selector matches no test. When every package line of a step's output says `[no tests to run]` or `[no test files]`, the commands that run proofs add a warning naming the task and the step. A step that declares its empty run stays quiet: the compile-only selector `-run '^$'`, or an `expect_output` naming `no tests to run` or `no test files`. The warning never fails a proof: the exit code, the evidence record and the derived state are those of any passing proof. A package that ran a test clears the step, so a selector that misses in one of several packages goes unnoticed. The check reads only the plain output of `go test` that the step prints: `-json`, other test runners and a step that drops the package lines get no warning, and a pipeline that keeps only the line of an empty package warns even when another package ran a test. An `expect_output` on the named `--- PASS:` line remains the safeguard, because it fails the proof.

A `Verification:` block accepts only proof steps, their attributes, blank lines and single-line HTML comments, such as an inline assumption. Any other line indented under `Verification:` is an error, and so is an attribute value outside its form (`` covers: `R1.AC1` `` instead of a JSON array, `expect_exit: zero`, an empty `timeout:`) or a proof step or attribute outside a block. Each error names the task, the line and its text; line numbers count from the first line after the frontmatter. Earlier releases ended the block silently at such a line, so the steps after it never ran.

A legacy single-line form (`Verification: go test ./...`) still parses but supports no quotes, pipes, or attributes.

Checkbox flips are workflow state, not content: they are excluded from the tasks fingerprint, and `task complete` is the intended way to flip them (proof first, checkbox second).

## Unresolved content

Open forks can be parked as `[decision: which store backs this?]` markers, visible and greppable, and HTML comments (`<!-- assumed: … -->`) hold recorded assumptions. A draft may hold both freely. Two conditions leave a document unresolved:

- a decision marker, the text `[decision:`;
- a comment opener `<!--` with no `-->` after it, which would hide everything that follows.

`walden review open` and `walden review approve` refuse a document holding either one, before changing anything. The refusal names the document and the body line of each finding, counted from the first line after the frontmatter, and how to clear each kind: resolve the marker or close the comment, or quote it. Only the document under review is read. A document that gains a finding while in review is approved once the finding is gone, with no new `review open`. `walden release check` reads approved documents the same way, one `decisions` blocker per finding, so a document sealed by an earlier release still blocks certification. `walden validate` and `walden status` do not report these conditions.

The scan reads the document in order, and the construct that opens first governs the text until it closes. It ignores:

- text between two equal runs of backticks on one line, a code span;
- fenced code blocks, opened by three or more backticks or tildes, indented or not, and closed by a line holding only a run of the same character at least as long;
- the proof steps and attributes of `tasks.md`, which a proof may need to hold verbatim;
- decision markers inside a terminated HTML comment, such as an inline assumption.

A comment, a fence or a code span that never closes hides nothing: the scan reads the text after its opening as ordinary text. Indented code blocks and code spans that cross a line are ordinary text too, which can only add a finding, and a backslash before a backtick does not escape it.

## `constitution.md`

Optional, repo-wide, and deliberately outside the approval workflow: project summary, tech stack, conventions, sanity-check commands, key files, hard rules. No freshness rules, no gates — the CLI never validates it. Agent skills read it to avoid rediscovering stable context per feature.

## `environment.md`

Declared toolchain probes, in the same argv format as proof steps:

```markdown
# Environment Probes

- go: ["go", "version"]
- node: ["node", "--version"]
```

Probe outputs (trimmed) join every evidence record's execution profile alongside the reserved keys `platform` and `walden`. Probes run once per command under a 30-second shared budget; a failing or hung probe degrades to a marker value, never a failed command. Prefer commands with stable output — timestamps or absolute paths in probe output read as permanent drift.

## `lessons.md`

Append-only, written by `walden lesson log`: feature, phase, trigger, lesson, guardrail. The structured form is the point — a lesson without a guardrail is a story; with one, it is a check.

## `RETIRED.md`

The retirement index (see [Adoption](../adoption.md#retirement)): one line per retired feature — name, date, reason, last commit where the spec was alive. The spec directories themselves are deleted; git keeps the full history and `git show <commit>:.walden/specs/<name>/requirements.md` recovers any of it.

## `evidence/<feature>.json`

The execution ledger writes schema `v1alpha2`, or `v1alpha3` when at least one record holds an `attestation`, independently of document schema `v1alpha1`. An `attestation` says that the recorded pass of a delivery proof ran on the tree of a commit: it holds that commit, the task definition it attests and the fingerprints of the statements the task named, with `sealed` when adoption wrote it. Releases before delivery proofs refuse a `v1alpha3` ledger, naming the version, so they cannot prove a delivery again and replace its attestation; a ledger whose last attestation is gone is written as `v1alpha2` again. Each task record holds the complete task-fingerprint scheme, ordered proof outcomes, chain/code bindings, diagnostic profile, completion/verify execution facts, `result` and `verified_at`. States, including `unattested`, are derived; no container upgrade fabricates legacy provenance. Older `v1alpha1`/missing-version records remain readable, while incompatible readers must not discard or downgrade the file. History is recoverable only when actually preserved. See the [JSON reference](json.md#evidence-one-shape-three-surfaces) for fields and compatibility.
