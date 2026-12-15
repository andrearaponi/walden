## Walden v0.21.0

Walden now keeps proof obligations active when a chain of replacements or retirements has no independent owner. It also avoids repeated portfolio reads when deciding which proofs are due. The JSON envelope remains `v0beta1`. No ledger migration is required.

### Breaking changes to release checks

In v0.20.0, two features could replace all of each other's criteria and pass `walden release check --strict` without a single proof. A replacement or retirement now needs an independent owner: the declaring feature must reach a live acceptance criterion without returning to the target feature. Reciprocal links can still take effect when each side has independent support.

If you see `no independent owner`, run `walden consolidate` to inspect the declarations. Correct the intended ownership through the review process or satisfy the original proof obligations. A warning alone does not prevent certification once the required proofs stand.

A named `walden release check <feature> --strict` can now block even if the selected feature's own files are unchanged. It checks the requirements of indirect and rejected declarers that affect the decision against `HEAD`. Review the paths in the report and make sure the commit contains the inputs you intend to certify.

### Portfolio performance

`release check`, `verify`, `adopt`, `task status` and `task complete-all` reuse the link index within one command. When `adopt --apply` saves an approval fingerprint for a requirements document, it updates the affected links before selecting later proofs. No link cache survives the invocation.

The [portfolio benchmarks](https://github.com/andrearaponi/walden/blob/v0.21.0/docs/benchmarks.md) cover 50 to 500 features, with and without links. They measure the cost of judging a portfolio separately from the cost of executing proofs.

### Upgrade notes

- The [JSON migration guide](https://github.com/andrearaponi/walden/blob/v0.21.0/docs/reference/json.md#migrating-linked-statements) explains how to read linked statements across the v0.19.0 format change. The v0.20.0 layout is unchanged.
- The [CI guide](https://github.com/andrearaponi/walden/blob/v0.21.0/docs/ci.md#rehearse-a-named-release-check-on-a-clean-checkout) shows how to verify the exact checkout you intend to ship.
- If you use the Walden skill, update it separately with `npx skills update walden` for the new ownership guidance.

## Walden v0.20.0

Walden now understands declared statement links (`Qualify`, `Supersede`/`Replace`, `Retire`) written in approved, fresh `### Impact On Existing Contracts` tables — surfacing them in `walden consolidate` and `walden trace`, and deriving a read-only `superseded` evidence state across `walden verify`, `walden adopt`, `walden release check`, `walden evidence status`, `walden task status`, and `walden trace` without editing older specification files or bumping the evidence ledger schema.

### Declared statement links (`### Impact On Existing Contracts`)

In repositories with dozens or hundreds of specifications, newer features regularly qualify, supersede, or retire individual statements of older specifications. Previously, the CLI saw only unstructured citations, so older criteria stayed listed as trace holes and obsolete proofs kept running or blocking certification unless someone reopened and rewrote the older specification.

Now, when an approved, fresh `requirements.md` contains a `### Impact On Existing Contracts` Markdown table (`| Operation | Existing contract | Proposed effect |`), the CLI parses each `` `feature#ID` `` target in the second column for three canonical operations (case-insensitive):

- `Qualify` → `qualifies` (the older statement stays active, narrowed or extended)
- `Supersede` or `Replace` → `supersedes` (the newer specification replaces the older statement)
- `Retire` → `retires` (the older statement is retired without a successor)

`Add`, `Preserve`, unrecognized operations, and fenced example tables emit no links. Links take effect **only while the declaring `requirements.md` is approved and fresh** — draft, in-review, and stale specifications have no effect, and no calendar effective dates are used. Self-links and reciprocal `supersedes` conflicts produce advisory `statement-link` findings in `walden consolidate`.

- **`walden consolidate`:** emits scoped effective links in `Statement links:` (and additive `result.consolidation.statement_links` in JSON, omitted when empty) and annotates matching entries in `Linked statements:`.
- **`walden trace`:** attaches incoming links to targeted statements (text annotation, inside the first cell of the five-column `--markdown` table, and additive `links` in JSON) and excludes statements with an incoming `supersedes` or `retires` link from trace holes while keeping `qualifies`-only holes unchanged. Features without incoming links keep byte-identical output.

### Breaking (gate criteria contract): derived `superseded` task state

Any leaf task that names or covers at least one defined statement and whose referenced defined statements **all** carry an effective incoming `supersedes` or `retires` link from newer approved, fresh specifications now derives evidence state **`superseded`** at read time — with `superseded_by` in JSON, zero ledger writes or schema changes, zero extra `git` invocations on non-strict paths, and older specification files untouched. Leaves with no defined statements, mixed leaves (even one active statement remaining), `qualifies`-only leaves, and links from unapproved or stale specifications stay unchanged (fail-closed).

On a scratch repository where `invoicing` has task `1.1` (`R1.AC1`, `C1` — whose obsolete proof now fails), task `1.2` (`R1.AC2` — still active), and unchecked task `1.3` (`R1.AC3` — never implemented), once `pdf-invoices` declares `Supersede` on `invoicing#R1.AC1`, `invoicing#C1` and `Retire` on `invoicing#R1.AC3` and its requirements are approved and fresh:

```text
$ walden verify invoicing
Summary: verification passed for invoicing: 1 task(s) re-proven, 0 skipped as verified, 2 superseded
Scope: feature: invoicing; guarantee: walden/evidence-integrity/v2
Evidence:
- 1.2: verified [binding=current code=current execution=supported]
Superseded: 1.1 (superseded by pdf-invoices), 1.3 (retired by pdf-invoices)
Exit code: 0
```

After committing the declaring specification and refreshed ledger:

```text
$ walden release check invoicing --strict
Summary: RELEASABLE — 1 feature(s) certified [feature: invoicing], 2 superseded task(s) not proven again, commit 0211785b3769
Release:
Scope: feature: invoicing; guarantee: walden/evidence-integrity/v2
- committed input binding: matched
- invoicing: chain=pass validation=pass decisions=pass evidence=pass
  - 1.1: superseded (superseded by pdf-invoices)
  - 1.2: verified [binding=current code=current execution=supported]
  - 1.3: superseded (retired by pdf-invoices)
- worktree: clean
Exit code: 0
```

And `walden trace invoicing --markdown`:

```markdown
| Statement | Named by | Proof step | Evidence | Command |
| --- | --- | --- | --- | --- |
| `R1.AC1` (superseded by `pdf-invoices`) | 1.1 | 1.1 step 1 | superseded | `sh -c "test -f plaintext_only"` |
| `R1.AC2` | 1.2 | 1.2 step 1 | verified | `sh -c "echo recorded"` |
| `R1.AC3` (retired by `pdf-invoices`) | 1.3 | 1.3 step 1 | superseded | `sh -c "exit 1"` |
| `C1` (superseded by `pdf-invoices`) | 1.1 | 1.1 step 1 | superseded | `sh -c "test -f plaintext_only"` |

Holes: none
```

- **`walden verify` (named and portfolio):** skips `superseded` tasks with or without `--all` or `--check` without touching their ledgers (reporting them in `Superseded:` and additive `superseded` JSON). `--task <id>` refuses a `superseded` task before any probe, proof, or write.
- **`walden adopt`:** excludes `superseded` tasks from `re-prove` counts and `--apply` proof execution.
- **`walden release check`:** accepts `superseded` tasks (completed or unchecked) without blocking or counting them as pending, states their count in releasable summaries, and under `--strict` binds every declaring specification's `requirements.md` to `HEAD`.
- **`walden evidence status` & `walden task status`:** report `superseded` consistently with no staleness explanations, no non-verified evidence warnings, and unchecked `superseded` leaves skipped as runnable tasks.

### Updated skill guide (`skill/walden/SKILL.md`)

`skill/walden/SKILL.md` now instructs agents under `Requirements` to declare `Qualify`, `Supersede`/`Replace`, and `Retire` links in `### Impact On Existing Contracts`, under `Consolidation` not to propose text-only revisions of older specifications for links already declared in `Statement links:`, and under `Execute And Recover` documents the derived `superseded` evidence state. Update the guide independently with `npx skills update walden`.

## Walden v0.19.0

`walden consolidate` now lists each linked feature's active statements once instead of repeating them under every pending feature — in both text and `--json` — and `docs/ci.md` adds a complete GitHub Actions recipe for publishing `walden release check` and `walden trace --markdown` directly in pull requests.

### Deduplicated linked statements in `walden consolidate`

Previously, every pending feature's `Comparisons:` block repeated the full active statement texts of every non-hub feature linked to it. When multiple pending changes touched shared contracts, the same linked specification appeared up to eight times in a single report, and features that were themselves pending appeared once as pending and again under every peer that linked to them.

On a scratch repository where `billing` and `checkout` are both revised, cite each other, both cite `pricing`, and share `docs/README.md` with three other features, `walden consolidate` now prints:

```text
Comparisons:
- billing (revised):
    [changed] R1.AC1 WHEN an order settles, the system SHALL issue a PDF invoice.
      was: WHEN an order settles, the system SHALL issue an invoice.
  linked checkout: pending; statements in Comparisons
  linked catalog: only through widely cited files; read its view entry
  linked pricing: statements in Linked statements
  linked returns: only through widely cited files; read its view entry
  linked shipping: only through widely cited files; read its view entry
- checkout (revised):
    [changed] R1.AC1 WHEN a buyer confirms the cart, the system SHALL reserve stock for 15 minutes.
      was: WHEN a buyer confirms the cart, the system SHALL reserve stock.
  linked billing: pending; statements in Comparisons
  linked catalog: only through widely cited files; read its view entry
  linked pricing: statements in Linked statements
  linked returns: only through widely cited files; read its view entry
  linked shipping: only through widely cited files; read its view entry
Linked statements:
- pricing:
    R1.AC1 The system SHALL quote every item in the customer's currency.
    R1.AC2 The system SHALL apply tax after discounts.
```

Under `Comparisons:`, each linked feature takes one reference line naming where its statements live (`pending; statements in Comparisons`, `statements in Linked statements`, or the existing widely-cited-files note). A single `Linked statements:` section follows in lexicographical order by feature name and is omitted when empty.

On a real 13-feature consolidation on a copy of this repository, report size drops from `645,898 B` to `210,240 B` (**−67%**) in text and from `1,122,420 B` to `425,220 B` (**−62%**) in `--json`.

### Breaking (`consolidate --json` under `v0beta1`)

In `walden consolidate --json`, linked statement texts move out of `result.consolidation.comparisons[].linked[].statements` into a deduplicated top-level map `result.consolidation.linked_statements` (`{ "<feature>": [{ "id", "text" }] }`, omitted when empty):

```json
{
  "comparisons": [
    {
      "feature": "billing",
      "kind": "revised",
      "statements": [
        {
          "id": "R1.AC1",
          "text": "WHEN an order settles, the system SHALL issue a PDF invoice.",
          "mark": "changed",
          "previous": "WHEN an order settles, the system SHALL issue an invoice."
        }
      ],
      "linked": [
        { "feature": "checkout", "links": [ ... ] },
        { "feature": "catalog", "hub_only": true, "links": [ ... ] },
        { "feature": "pricing", "links": [ ... ] }
      ]
    }
  ],
  "linked_statements": {
    "pricing": [
      { "id": "R1.AC1", "text": "The system SHALL quote every item in the customer's currency." },
      { "id": "R1.AC2", "text": "The system SHALL apply tax after discounts." }
    ]
  }
}
```

- `comparisons[].linked[]` keeps `feature`, `hub_only`, and `links`, and no longer carries `statements`.
- Linked features that are themselves pending are omitted from `linked_statements`; their active statements appear in their own entry of `comparisons[]`.
- `## Coherence Review` enforcement (`walden consolidate open` and `walden consolidate approve`) is unchanged: it accepts any active citation (`feature#ID`) from either `linked_statements` or a linked pending feature in `comparisons[]`, and still refuses removed statements and hub-only features.
- `walden status`, `walden feature init`, `walden release check`, `walden validate`, `.walden/consolidation.json`, and `skill/walden/SKILL.md` are unchanged.

### Pull request evidence and trace recipe (`docs/ci.md`)

`docs/ci.md` now includes a complete GitHub Actions workflow (`## Evidence and trace in pull requests`) using only `walden` and `gh`:

- Scopes to features touched under `.walden/specs/` or `.walden/evidence/` via `git diff`, keeping PR reports fast and readable even in repositories with hundreds of specifications.
- Writes reports under `$RUNNER_TEMP` (outside the working tree), publishes `walden release check` and `walden trace --markdown` to `$GITHUB_STEP_SUMMARY` and a single updating PR comment (`<!-- walden:pr-evidence -->`), and exits with the gate status afterwards.
- Handles fork pull requests safely, falls back to the job summary above 60 KB, and documents both ephemeral-runner verification and the read-only `--strict` committed-ledger variant.

## Walden v0.18.0

`walden verify` without a feature name executes a repeated command once. v0.17.0 put the whole portfolio in one run and named what that run did not save: a command that several tasks or features repeat ran once for each of them, so a plan that ends every task with the same suite paid for the suite once per task. The run now lends the result of one execution to the later steps of other tasks that run the same command. Each of those steps is judged by its own expectations, and its record names the step that executed. A run with a feature name executes every step, as before.

### One execution, lent to the later steps

On a scratch repository with three features of two tasks each, every task checks its own criterion and then runs the suite of the shop, `sh suite.sh`, which takes two seconds. After a merge that changed `go.mod` and left every record `stale-code`:

```
$ walden verify
verifying billing (1/3) task 1.1 (1/2): starting proof
  billing task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=2019 ms
verifying billing (1/3) task 1.2 (2/2): starting proof
verifying billing (1/3) task 1.2 (2/2): step 2 reused the execution of billing task 1.1 step 2
  billing task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=5 ms
verifying checkout (2/3) task 1.1 (1/2): starting proof
verifying checkout (2/3) task 1.1 (1/2): step 2 reused the execution of billing task 1.1 step 2
  checkout task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying checkout (2/3) task 1.2 (2/2): starting proof
verifying checkout (2/3) task 1.2 (2/2): step 2 reused the execution of billing task 1.1 step 2
  checkout task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying search (3/3) task 1.1 (1/2): starting proof
verifying search (3/3) task 1.1 (1/2): step 2 reused the execution of billing task 1.1 step 2
  search task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying search (3/3) task 1.2 (2/2): starting proof
verifying search (3/3) task 1.2 (2/2): step 2 reused the execution of billing task 1.1 step 2
  search task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
Summary: verification passed for the portfolio of 3 feature(s): 3 proven, 0 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: 6 re-proven, 0 failed, 0 skipped as verified; steps: 5 reused
Scope: portfolio: billing, checkout, search; guarantee: walden/evidence-integrity/v2
Verification:
Verification elapsed: 2345 ms
- billing: proven re-proven=2 failed=0 skipped=0 elapsed=2158 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=2019 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=5 ms assertion=passed integrity=pure
- checkout: proven re-proven=2 failed=0 skipped=0 elapsed=93 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
- search: proven re-proven=2 failed=0 skipped=0 elapsed=93 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
Exit code: 0
```

The suite ran once, for the first task of billing, and the five other tasks took its result: the run took 2.3 seconds. On the same portfolio v0.17.0 runs the suite six times and takes 12.6 seconds.

A step takes the result of an execution when its command has the same argv, the execution was made for an earlier task of the run, in its own feature or in another, and it ended within the step's own timeout. The result is the exit code and the combined output. The first step of each task above executed: no earlier task had run its command. The line of a reuse stands between the two lines that frame the proof of its task, and the summary gives the number of reuses only when there is one: a run that reused nothing prints the summary of v0.17.0.

### Each step is judged by its own expectations

A step that takes an execution is judged as if it had produced that output, by the code that judges an executed step: by its own expected exit code and its own `expect_output`. It fails with the failure and warns with the warning that an execution of its own would give, so one execution can pass a step and fail another.

The first execution decides for the steps that take it. A command that fails there fails every later step that expects it to pass, and a flaky command that passes once passes them all, where a loop of named runs executes it again for each task.

The tree is captured before and after every proof, as in v0.17.0, also when every step of the proof reused an execution. A change made during such a proof is charged to its own task, and a contaminated run starts no further proof: a result is reused only on the tree the run started from.

### The record names the step that executed

The second step of the first task of checkout, as the run above recorded it in `.walden/evidence/checkout.json`:

```json
{
  "command": [
    "sh",
    "suite.sh"
  ],
  "expected_exit": 0,
  "actual_exit": 0,
  "output_digest": "sha256:159f0917302dbb70db7582fd276e211df648377b2e5fff8d4b72d597b044f4c9",
  "reused_from": {
    "feature": "billing",
    "task": "1.1",
    "step": 2
  }
}
```

The record of a step that reused an execution holds its own command and expected exit code, the exit code and the output digest of the execution and, in `reused_from`, the feature, the task and the step that executed. It holds no `duration_ms`: `walden evidence status` gives the recorded duration of a task as the sum of its steps, and leaves it out when a step holds none. The ledger keeps its schema version, and nothing that derives a state reads the name: the task reads `verified`, and `walden release check` and `walden trace` read its record as they read any other.

With `--json` the result holds the number of reuses in `verification.reused_steps`, `0` included, and the entry of a task lists the steps that reused an execution:

```json
"reused": [
  {
    "step": 2,
    "from": {
      "feature": "billing",
      "task": "1.1",
      "step": 2
    }
  }
]
```

The JSON reference, `docs/reference/json.md`, lists the fields.

### Four kinds of step execute anyway

- A step that repeats a step of its own task: the author of a task ordered its steps.
- A step of a delivery proof, which neither takes an execution nor lends one: such a proof attests what its own execution found.
- A step whose timeout the execution did not end within: it executes under that timeout.
- A step identical to one whose execution started a Walden command on the root of the run, such as `walden verify` on another feature or `walden release check`: that command read what the run was changing.

An execution stopped by its timeout, or whose command could not be started, is lent to no step. A run with a feature name executes every step, with or without `--task`, and so do `walden task complete` and `walden adopt --apply`: their behavior, output and records are unchanged.

### How the run sees a Walden command

The run hands each step it executes a variable, `WALDEN_PROOF_ROOTS`: a JSON list of files, the last of them made for that step in a directory of the run under the system temporary directory. Every Walden command of this release or a later one notes the directory it runs in, in each file of the list, before it does anything else. When the step has ended, a file that names the root of the run means that the execution is lent to no step. The run removes its directory when it ends. Walden sets the variable for what it starts: do not set it by hand.

The rule goes by the directory, not by what the command reads: `walden --help` started in the root counts. A test suite that starts Walden in the root of its repository makes every step that runs it such a step. The suite of this repository did so in one test, which now starts the CLI in a temporary directory.

Some commands are not recognized, and the execution of their step can be lent: a command of an earlier release, one started from a cleared environment, one that a step leaves in the background and that starts after its step has ended, and a script that reads `.walden/` without Walden.

A run that cannot create its files executes every step and warns `no step reused an execution`, with the cause. A Walden command that cannot note its directory says so on standard error and goes on.

### On the portfolio of this repository

Walden is developed with Walden, and the portfolio of its repository, kept on the development machine, holds 49 features. One `walden verify` on a clean clone of the commit that merged this change, with a copy of that portfolio and a CLI built from that commit, on macOS:

| | |
| --- | --- |
| Proofs run | 284 |
| Steps of those proofs | 852: 715 executed, 137 took the result of an execution |
| Commands that run the whole test suite | 8, each executed once; 28 steps took their results |
| Duration of the run | 30.3 minutes |
| Duration of the executions that were reused | 52.0 minutes |

The same run with every step executed is estimated at 82 minutes: the measured run plus the time of the executions it reused. v0.17.0 was not run on that portfolio. Every step that repeated the command of an earlier task took its result, and each of the 137 records holds the command, the exit code and the output digest of the step it names. No proof changed the tree. 272 proofs were accepted. The other 12 failed on steps that executed, none on a step that reused an execution: they need files that a clean clone or that machine does not hold, or they are old proofs that name a test that no longer exists or a heading that has changed.

### The body of a release holds the notes of its own version

The release workflow published the whole `RELEASE_NOTES.md` as the body of every GitHub release. From v0.17.0 the file is longer than the 125,000 characters GitHub keeps there, and the body of v0.17.0 was cut in the middle of a word. The workflow now publishes the section of `RELEASE_NOTES.md` headed by the tag, and stops before publishing when no section has that heading or the section is longer than the limit. This release is the first to be published that way.

### What does not change

- A run with a feature name, `walden task complete` and `walden adopt --apply`: arguments, order of effects, records, text, JSON and exit status.
- The order of a run without a feature name, its five outcomes, its exit status, what it saves and when, and what contaminates it.
- The ledger schema version, and every state: a task proven by an execution it reused reads `verified`.
- The help of every other command. `walden verify --help` gains two lines.
- The skill guide.

### Limits

- What a step reads outside the tree and outside `.walden/` is not compared: ignored files such as build outputs, temporary files, services and the clock. A step whose result depends on what an earlier step of its own task left there takes the result of the task that executed its command. A plan whose proofs depend on that proves its features with runs that name them: no flag turns the reuse off.
- No result passes from one run to another, and none is saved. The output of each execution the run can lend stays in memory until the run ends.
- The run names the steps that reused an execution. It does not say why a step that repeats a command executed.
- A Walden killed outright leaves its directory of empty files in the system temporary directory.
- Proofs still run one at a time.

### Compatibility and distribution

- No breaking change: a run with a feature name is unchanged. A run without one takes the arguments it took and starts fewer commands.
- JSON stays additive within `v0beta1`: `verification.reused_steps`, always present in the result of a run without a feature name, and `reused[]`, only in the entries of the tasks that reused an execution.
- The ledger schema is unchanged. A step gains one optional field, `reused_from`, and v0.15.0 and v0.17.0 read a ledger that holds it as they read one without it. An earlier CLI that rewrites a ledger drops the names: the records stay a pass on the same tree.
- Every Walden command reads one more variable, `WALDEN_PROOF_ROOTS`. Outside a step of a run without a feature name it is not set, and the command does nothing more.
- The skill guide is unchanged and still works with CLI v0.10.4 or newer. Update the binary and the guide independently.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All nine tasks of the approved `verify-step-reuse` specification re-proven against the release tree, and `walden release check verify-step-reuse` certifies the feature at the release commit. `walden trace verify-step-reuse` lists 34 statements and no hole.
- 21 new test functions in nine files. 15 were seen failing before their code was written. Six passed once written and were tried against temporary changes instead: two controls of the engine, that a delivery proof and a named run reuse nothing, and the four end-to-end tests of the run.
- 18 temporary changes, each in an isolated copy, and each failed a test. Among them: an execution kept though its command did not start, an execution kept though its step had no note file, a lender handed to a delivery proof and one handed to a named run, no capture after a proof whose steps all reused, and a run that ignores the note files.
- With the compiled CLI of this release: the outputs above, on a repository it took from `walden repo init` to completed tasks, with v0.17.0 beside it on a portfolio built the same way.
- With a CLI built from the merged change, whose Go files this release does not touch, beside v0.17.0: the usage, the help of the other 22 commands and the help of the 8 groups are identical, and the help of `verify` differs by the two added lines; 40 pairs of named runs on scratch portfolios, passing, sharing one command, failing and with a proof that changes the tree, give the same text, JSON and exit status, execute the same steps in the same order and write the same ledgers, the times and the durations aside.
- The released binaries of v0.15.0 and v0.17.0, checked against their checksums, read a ledger that holds `reused_from` as they read a copy without it. A named run of v0.17.0 that rewrites such a ledger drops its names, and every task stays `verified`.
- The steps of the CI on a clean clone, in a Linux container with `dash` as `sh` and a user who is not root, on Go 1.25.0: `go vet ./...`, `go test ./...`, `go test -race ./...`, the build and the demo smoke. On macOS, `go vet ./...` and `go test ./...`, also under the race detector.
- In a clean clone that stands on a local tag `v0.18.0`, with Go 1.25.0 and no `GOFLAGS`: a plain build reports `v0.18.0`, `go test ./...` passes, `go vet` passes for Linux and Windows, the six release targets build, and the notes that the workflow extracts for the tag are this section.
- Not checked: Windows beyond the build and `go vet`. v0.17.0 on the portfolio of this repository: the 82 minutes are an estimate.

## Walden v0.17.0

`walden verify` without a feature name verifies every feature of the portfolio in one run, on one code identity. The command took one feature per run, so proving a portfolio again, after a merge or before a release, was a loop of runs. Each run captured the tree it found: a proof of one feature could change what the next was verified against, and nothing that happened between two runs was seen. A run with a feature name is unchanged.

### One run, one code identity

On a scratch repository with three features, after a merge that changed `go.mod` and left every record `stale-code`:

```
$ walden verify
verifying billing (1/3) task 1.1 (1/2): starting proof
  billing task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying billing (1/3) task 1.2 (2/2): starting proof
  billing task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=6 ms
verifying checkout (2/3) task 1.1 (1/2): starting proof
  checkout task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying checkout (2/3) task 1.2 (2/2): starting proof
  checkout task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying search (3/3) task 1.1 (1/2): starting proof
  search task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying search (3/3) task 1.2 (2/2): starting proof
  search task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
Summary: verification passed for the portfolio of 3 feature(s): 3 proven, 0 failed, 0 blocked, 0 not run, 0 with nothing to verify; tasks: 6 re-proven, 0 failed, 0 skipped as verified
Scope: portfolio: billing, checkout, search; guarantee: walden/evidence-integrity/v2
Verification:
Verification elapsed: 290 ms
- billing: proven re-proven=2 failed=0 skipped=0 elapsed=106 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=6 ms assertion=passed integrity=pure
- checkout: proven re-proven=2 failed=0 skipped=0 elapsed=92 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
- search: proven re-proven=2 failed=0 skipped=0 elapsed=92 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
Exit code: 0
```

Every feature under `.walden/specs/` is verified in name order, each with the selection that `walden verify <feature>` makes for it when its turn comes: the completed tasks that are not verified, or every one with `--all`. The tree is captured once, before the first proof, and every record the run writes is bound to that identity: after a pure run no task it proved is `stale-code`, where in a loop of named runs a proof of one feature can change the tree the next is verified against. `--check` runs the same proofs and writes nothing, `--task` needs a feature name, and each environment probe runs once for the whole run. Two lines frame each proof, as in `walden adopt --apply`, and the result gives the duration of the run, of each feature whose proofs ran and of each proof. Run again on the same tree, the command proves nothing: the three features read `nothing-to-verify` and the six tasks are skipped as verified.

### A contaminated run starts no further proof

In the same repository, the first proof of checkout now also writes to `go.mod`, as `go mod tidy` can:

```
$ walden verify
verifying billing (1/3) task 1.1 (1/2): starting proof
  billing task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying billing (1/3) task 1.2 (2/2): starting proof
  billing task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=4 ms
verifying checkout (2/3) task 1.1 (1/2): starting proof
  checkout task 1.1: execution rejected, assertion=passed, integrity=mutated, elapsed=5 ms
    verification policy: working tree changed while task 1.1 proof ran: modified paths: go.mod
Summary: verification failed for the portfolio of 3 feature(s): 1 proven, 1 failed, 0 blocked, 1 not run, 0 with nothing to verify; tasks: 2 re-proven, 1 failed, 0 skipped as verified
Scope: portfolio: billing, checkout, search; guarantee: walden/evidence-integrity/v2
Verification:
Verification elapsed: 158 ms
- billing: proven re-proven=2 failed=0 skipped=0 elapsed=92 ms
  - 1.1: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
  - 1.2: verified [binding=current code=current execution=supported] passed=true elapsed=4 ms assertion=passed integrity=pure
- checkout: failed re-proven=0 failed=1 skipped=0 elapsed=65 ms
  - 1.1: failed (verification policy: working tree changed while task 1.1 proof ran: modified paths: go.mod) [binding=current code=stale execution=rejected] passed=false elapsed=5 ms assertion=passed integrity=mutated cause=1.1 changed=go.mod
    code-stale: recorded and current code identities differ
    execution-rejected: recorded verification policy violation: mutated
    proof-failed: recorded proof outcome is not passed
  not run: 1.2
- search: not-run
Next action: Remove the cause of the contamination and rerun walden verify
Warnings:
- proof side effects of task 1.1 of checkout modified the repository: go.mod; the run is contaminated and started no further proof: a new run is needed
Exit code: 1
```

Three things contaminate a run: a proof that changed the tree, a tree found changed before a proof, and a code identity that could not be captured. From there the run starts no further proof, in the feature where it happened and in the ones after it. It saves the records of the proofs that ran, names the feature and the task where it became contaminated with the paths that changed, lists the tasks and the features it did not run and leaves their records as they were. With `go.mod` restored, the next `walden verify` skips the two tasks of billing and proves the four others. A proof that fails without changing the tree contaminates nothing, and the remaining proofs run, as in a run with a feature name.

### Five outcomes, one exit status

Each feature ends with one of five outcomes:

- `proven`: every proof the run selected in it ran and was accepted.
- `nothing-to-verify`: the run selected no task in it, as in a feature whose completed tasks are all verified or whose specification is still being written.
- `failed`: a proof ran and was not accepted.
- `blocked`: the feature could not be verified for a cause that is not the result of a proof, such as documents that do not allow execution while its plan holds a completed task. The result gives the cause, and the run goes on to the next feature.
- `not-run`: the run ended before it had run every proof it selected in the feature.

The run exits `0` when every feature is `proven` or `nothing-to-verify`, also with tasks kept as delivered or left for adoption, and `1` when a feature is `failed`, `blocked` or `not-run`. In text mode a run that exits `1` prints its whole result on stderr, after the progress lines on stdout.

### Saved feature by feature, one envelope in JSON

The ledger of a feature is saved when its proofs have finished, not at the end of the run. `SIGINT`, `SIGTERM` or `SIGHUP` ends the run as it ends a named run, by the signal and without a result: the features it had finished keep their records, and the feature it was interrupted in records nothing.

`--json` emits one envelope and no progress line. The block `result.verification` holds the duration of the run, every feature with its outcome, its task entries, its counts and its duration, and the contamination when there is one. Each task entry is the one a named run gives, with the duration of its proof in `elapsed_ms`. The JSON reference, `docs/reference/json.md`, lists the fields.

### What one run saves

The run executes every proof it selects, so the proofs take the time they took before: a command that several tasks or features repeat runs each time. What one run saves is the environment probes and the process starts that the loop repeated for each feature. On a scratch portfolio of 47 features with two tasks each, on macOS:

| State of the portfolio | `walden verify` | Loop of 47 named runs of v0.16.3 |
| --- | --- | --- |
| The 94 tasks to prove | 7.6 to 8.0 s, 846 git processes | 7.6 to 7.9 s, 846 git processes |
| Every task verified | 0.06 to 0.08 s, 5 git processes | 2.2 to 2.3 s, 235 git processes |

The pages on parallel branches and on CI use the run. `docs/branches.md` proves the portfolio again after a merge with `walden verify` and then `walden release check`, where it showed a loop. `docs/ci.md` shows `walden verify --check` as the report-only job of a pull request and `walden verify` as the job that persists the evidence.

### The skill guide lists the run

The command table of the skill guide gains one row for `walden verify` without a feature name, under the condition CLI v0.17.0 or newer. It names the occasion, a checkpoint on the whole portfolio after a merge or before a release, says that a run which becomes contaminated starts no further proof, and keeps `walden verify <feature>` for work on one feature.

### What does not change

- A run with a feature name: arguments, order of effects, records, text, JSON and exit status. Its one change is the error for more than one name, which now reads `verify takes at most one feature name`.
- The ledger: no field, no mark of the run and no schema version. A portfolio run writes the records that a loop of named runs writes, and v0.16.3 reads them.
- The help of every other command. `walden --help` shows the feature name of `verify` as optional, and `walden verify --help` gains two lines.
- `walden adopt --apply` keeps its loop of features, with a capture for each.

### Limits

- A task the run accepted before a contamination is recorded on the tree captured before the first proof. It reads `stale-code` for as long as the change that contaminated the run stays in the tree.
- Proofs still run one at a time, and a step that several tasks repeat runs once for each.
- A feature whose documents do not allow execution, with a completed task in its plan, is `blocked` and fails the run, which goes on to the next feature and names the cause.

### Compatibility and distribution

- No breaking change: a form of `walden verify` that was refused now runs, and a run with a feature name is unchanged apart from the text of the error for more than one name.
- JSON stays additive within `v0beta1`: one new block, `result.verification`, set only by the run without a feature name. That run reports the scope kind `portfolio`, with every feature of the root.
- The ledger schema is unchanged, and ledgers written by this release are read by v0.16.3.
- The skill guide gains one row and still works with CLI v0.10.4 or newer. Update the binary and the guide independently.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All fourteen tasks of the approved `verify-portfolio` specification re-proven against the release tree, and `walden release check verify-portfolio` certifies the feature at the release commit.
- 27 new test functions in twelve files. 21 were seen failing before their code was written. One is a control that passes before and after, and the five end-to-end tests of the run passed once written, on the engine and the command that the earlier tests had driven.
- 32 temporary changes, each in an isolated copy: 31 failed a test. The other, a stopped run that goes on to the later features, changes nothing that can be observed, because the engine checks the stop before each proof.
- With the compiled CLI of this release: the outputs above, on a repository it took from `walden repo init` to completed tasks; 62 of 66 help invocations print what v0.16.3 prints, and the other four are `walden --help` and `walden verify --help`, with `-h` too; 34 named invocations on scratch portfolios, passing, failing, refused and with a proof that changes the tree, give the same text, JSON and exit status as v0.16.3 and write the same ledgers, the times, the durations and the version in the profile aside; the timings above.
- The steps of the CI on a clean clone, in a Linux container with `dash` as `sh` and a user who is not root, on Go 1.25.0: `go vet ./...`, `go test ./...`, `go test -race ./...`, the build and the demo smoke. On macOS, `go vet ./...` and `go test ./...`, also under the race detector and under a proof chain of one entry.
- In a clean clone that stands on a local tag `v0.17.0`, with Go 1.25.0 and no `GOFLAGS`: a plain build reports `v0.17.0`, `go test ./...` passes, `go vet` passes for Linux and Windows, and the six release targets build.
- Not checked: Windows beyond the build and `go vet`. A run without a feature name on a portfolio with real proofs: the scratch portfolios hold 3 to 47 features whose steps check a file or append a line to one.

## Walden v0.16.3

This release publishes what v0.16.2 was meant to publish. The tag `v0.16.2` exists, and no release and no binary of it do: its release workflow stopped at a test, before it built anything. v0.16.3 runs the same code, and only tests differ. If you update from v0.16.1 or earlier, the notes of v0.16.2 below say what changes for you: a proof no longer runs inside itself, and a stop reaches the proofs that a proof started.

### What stopped the release of v0.16.2

The release workflow runs the suite in a checkout that stands on its tag. There Go stamps a binary built from source with the tag as the version of its module, and Walden reports that stamp as its version, as it does for a binary installed with `go install`. The end-to-end tests built the CLI that way and compared what it reported with records that the test process had written as a source build. On the tag one test saw the version as one more difference:

```
evidence status: task 1.1 drifts as [{Key:nested Recorded: Current:probe failed: exit 1} {Key:walden Recorded:dev Current:v0.16.2}], want [{Key:nested Recorded: Current:probe failed: exit 1}]
```

Anywhere else the test passed, on a pull request and on `main`, because there the stamp is not a release version. The CLI was right: a record made by a source build and read by v0.16.2 does differ in the version. The tests now build the CLI without the stamp of the checkout, and one of them says which version the CLI under test must report.

### What does not change

- Every command. The binaries built from this release and from the tag `v0.16.2` are the same bytes when both carry the same version, for the six targets of a release.
- A binary installed with `go install github.com/andrearaponi/walden/cmd/walden@v0.16.2` runs the code of this release and reports `v0.16.2`.

### Compatibility and distribution

- What the notes of v0.16.2 say under Compatibility and distribution holds for this release, the breaking change of the proof execution contract included.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All ten tasks of the approved `proof-containment` specification re-proven against the release tree.
- The suite as the release workflow runs it, in a clean clone that stands on a release tag, in a Linux container with Go 1.25.0: before the correction the test failed there with the message above, and with it `go test ./...` passes.
- The six binaries built from this release and from the tag `v0.16.2`, with the same version and the same flags, have the same checksums.
- With the compiled CLI of this release, in a Linux container with a limit of 1,500 processes: the outputs that the notes of v0.16.2 quote, line for line.
- `go vet ./...`, `go build ./...`, `go test ./...` and `go test -race ./...`, on macOS and, as the CI runs them, in a Linux container with Go 1.25.0, `dash` as `sh` and a user who is not root.
- Not checked: Windows beyond the build and `go vet`.

## Walden v0.16.2

Tagged and not published: the release workflow of this tag stopped at a test, and v0.16.3 publishes what follows.

A proof no longer runs inside itself, and a stop reaches the proofs that a proof started. A proof step can launch Walden: a proof that runs `walden verify` on another feature stands on the proofs of that feature. Until this release nothing told a Walden command that a proof had started it, and two faults followed. A plan whose step verified the feature of its own task passed while that task was being completed; at the first `walden verify` after a change of the code every level started the next, and the recursion ended when the host ran out of processes. And a timeout or a stop signal ended one command and left the proof of a nested one running.

Update the binary, then look in your plans for a proof step that runs `walden verify`, `walden task complete`, `walden task complete-all` or `walden adopt --apply` on the feature of its own task. A search for `walden` in the `command:` lines of the plans finds them. That step is now refused, and its plan needs a revision. With v0.16.1 or earlier, `walden verify` on such a plan recurses once its code has changed. A plan without such a step is proven as it was.

### A step that verifies its own feature is refused

The example this repository ships, `examples/todo-app-demo`, in a repository of its own, with one more step under its last task:

```
    - command: ["sh", "-c", "walden verify todo-app --check"]
```

v0.16.1 completes the three tasks: while task 3 is being completed the nested run does not select it, because it is not completed yet. This release refuses the step, and the task stays open:

```
$ walden task complete-all todo-app
Summary: verification failed for task "3": command "command [\"sh\",\"-c\",\"walden verify todo-app --check\"]" exited with code 1 (expected 0): task 3 of todo-app is running its proof above this command, which would run that proof again: refused, nothing was run. Running above this command, outermost first: task 3 of todo-app in /tmp/work/demo. In the plan, remove the step or narrow it to walden verify todo-app --task <another task>
Changed files:
- .walden/specs/todo-app/tasks.md
Completed tasks: 1, 2
Current phase: tasks
Next action: Fix failing proof for task 3 and rerun batch completion
Exit code: 1
```

The answer is the same whatever tasks are completed or verified, so such a plan fails when it is first proven and not later.

Take the plan that v0.16.1 completed, change one line of the code and commit it. With v0.16.1, in a Linux container with a limit on its processes, `walden verify todo-app` then started 43 more `walden` processes each second and held 373 after nine seconds, when it reached the limit. This release starts one nested command, which is refused, and ends in less than a tenth of a second:

```
$ walden verify todo-app
verification failed for todo-app: 3
Next action: Fix the failing proofs and rerun walden verify todo-app
```

In text `walden verify` names the task, as for any proof that fails. The `failure` of that task in `walden verify todo-app --json` carries the refusal and the chain.

The remedy is a revision of the plan: remove the step, or narrow it to another task.

```
    - command: ["sh", "-c", "walden verify todo-app --task 1 --check"]
```

With that step the plan completes, and it is proven again as any other:

```
$ walden verify todo-app --all
Summary: verification passed for todo-app: 3 task(s) re-proven, 0 skipped as verified
Scope: feature: todo-app; guarantee: walden/evidence-integrity/v2
Evidence:
- 1: verified [binding=current code=current execution=supported]
- 2: verified [binding=current code=current execution=supported]
- 3: verified [binding=current code=current execution=supported]
Exit code: 0
```

### What is refused, and what is not

Walden hands every proof step and every environment probe it starts the variable `WALDEN_PROOF_CHAIN`: a JSON list of the proofs and probes running at that moment, outermost first. A command that runs proofs or probes reads the chain it starts from before it runs anything, and it is refused in four cases:

- It would run the proof of a task that is in the chain: `walden task complete` and `walden verify --task` on that task; `walden verify` without `--task`, `walden task complete-all` and `walden adopt --apply` on the feature of that task. The third command of a cycle through two features is such a command.
- It runs environment probes, and a probe of the same repository is in the chain.
- The chain holds eight entries, the most Walden nests.
- The variable holds a text that is not a chain.

A refused command starts no process and writes no file. Its error names the task or the probe that is running, or the limit, and then the chain.

Nothing else is refused. A proof can verify another feature, another task of its own feature with `--task`, or a repository in another directory whose features and tasks have the same names. `walden evidence status` runs no proof, so under a proof it answers as outside one. The commands that run neither proofs nor probes, among them `walden status`, `walden validate`, `walden release check` and `walden trace`, never read the chain.

### A probe that launches Walden

A probe recursed as a proof did. In `.walden/environment.md` of the same example, with its tasks completed:

```
- self: ["sh", "-c", "walden evidence status todo-app 2> ../probe.err"]
```

With v0.16.1, a probe that ran `walden evidence status` held 221 `walden` processes after half a second, at the limit of its container. This release runs the probe once. The nested command is refused, and its error, kept here in a file beside the repository, reads:

```
environment probe "self" of this repository started this command, which would run the probe again: refused, nothing was run. Running above this command, outermost first: probe self in /tmp/work/probe. Remove the Walden command from the probe in .walden/environment.md
```

The outer command answers, and reports the probe as one that failed:

```
$ walden evidence status todo-app
Summary: evidence status for todo-app: 3 verified
```

```
- 1: verified [binding=current code=current execution=supported]
  profile drift: self: recorded "" → current "probe failed: exit 1"
```

### A stop reaches nested proofs

Every step runs in a process group of its own, and the only signal a group received was the `SIGKILL` of its timeout. A Walden command started by a step died with that group and left the group of its own step running. `SIGINT`, `SIGTERM` or `SIGHUP` sent to Walden ended Walden and left the step running.

Two copies of the example, in two repositories side by side. The last step of the outer plan verifies the inner repository, and a test of the inner repository hangs:

```
    - command: ["sh", "-c", "cd ../inner && walden verify todo-app --all"]
      timeout: 5s
```

| What stops `walden verify` in the outer repository | v0.16.1 | This release |
| --- | --- | --- |
| The timeout of the step | fails at the timeout and names it; the test that hangs keeps running | the same failure at the timeout; nothing keeps running |
| `SIGINT`, `SIGTERM` or `SIGHUP` | ends with 130, 143 or 129; the inner `walden` and the test that hangs keep running | ends with the same status, within a tenth of a second; nothing keeps running, and the ledger is as it was |

A stop now has two stages: `SIGTERM` to the process group of the step, then `SIGKILL` to that group if something in it is still running after a grace period of four seconds. A Walden command that the step started receives the `SIGTERM`, stops its own step in the same way and then ends. Its grace period is half a second shorter for each command above it, so that it is done before the command above kills it. A stop holds its command for at most ten seconds.

At a timeout the step fails, naming the timeout, as before. A stop signal is not a failure: no further step or probe starts, the proof that was running is recorded neither as passed nor as failed, and Walden prints no result and ends by the signal. An interrupted `walden verify` leaves the ledger as it was before the run. An interrupted `walden task complete-all` keeps the tasks it had completed, and an interrupted `walden adopt --apply` the features it had saved. A Walden started with `SIGHUP` or `SIGINT` ignored, as under `nohup`, keeps ignoring that signal.

### The help, the references and the skill guide

- The five commands that run proofs or probes say it in their help: three lines in `walden task complete`, `walden task complete-all`, `walden verify` and `walden adopt`, one in `walden evidence status`.
- The CLI reference has a section, Running proofs, with the chain, the four refusals, the two stages and what stays outside them. The entry of `timeout:` in the spec format reference describes the stop.
- The skill guide gains a rule under Proof Authoring: a step never launches, on the feature of its own task, a Walden command that runs proofs, unless `--task` names another task. The rule holds for every CLI: this one refuses the step, and an earlier one recurses.

### The shipped example proves each criterion on its own

The plan of `examples/todo-app-demo` has one proof step for each acceptance criterion, and each step names the criterion it covers. `walden trace todo-app` reads complete once the tasks are done, where it used to list six criteria without a proof. The wrapper `scripts/verify.sh` is gone, and each step runs one test of `tests/test_todo.sh` by name. The guide of the example leads from a clone to that trace, through a typo that breaks one command, and back. Under its opening paragraph the README shows the trace after the typo, and a test fails when the page or the guide shows what `walden trace` does not print.

### What does not change

- Outside a proof every command answers as before. On copies of 187 local portfolios that hold 6,004 features, documents only, `release check --json`, `adopt --json`, `evidence status --json` and `status --json` give the same exit status and the same bytes as v0.16.1: 12,382 commands.
- A proof that launches Walden on another feature, on another task or on another repository runs as before. Among 326,960 proof steps of 17,686 plans in local portfolios, 451 launch a command that runs proofs or probes, and 6 of them would be refused: three plans, each in two copies of one repository.
- A proof step that ends before its timeout runs as before, and the failure of a timeout reads as it did.
- No command gains a flag, the JSON result and the ledger gain no field, and no evidence state is added.
- The help of the other 27 commands and groups is as v0.16.1 printed it.

### Limits

- The chain travels in the environment. A step that clears its environment before it launches Walden, as `env -i`, `sudo` or a container do, hides it: a recursion through such a step is not seen, and only a limit on the processes of the container or of the host bounds it.
- A stop does not reach a process that left the process group of its step: a daemon with a session of its own, a container, a shell job under `set -m`.
- A Walden that is killed outright, by `SIGKILL` or by the memory killer of the kernel, leaves its proof running. So does `SIGQUIT`, and so does a nested Walden of v0.16.1 or earlier.
- In a container whose process 1 collects no orphans, a stop can leave zombies. They run nothing, but each keeps its entry in the process table, and counts against a limit on processes, until the container ends. Run such a container with an init as process 1, such as `tini` or the `--init` flag of the container runtime.
- A step that ignores `SIGTERM` holds its command for the grace period, four seconds outside a nest, where the kill used to be immediate.
- Under eight nested proofs and probes a command that runs proofs or probes is refused, whatever it would run. The deepest nest among the plans counted above is three commands.
- On Windows Walden controls no process, so a stop is as it was. The refusals do not depend on the platform, and they were not run on Windows.

### Compatibility and distribution

- **Breaking (proof execution contract):** a command that would run a proof already running above it is refused. A plan whose step verifies the feature of its own task no longer completes, and one that an earlier release completed fails at its next `walden verify`. Revise the plan: remove the step, or narrow it with `--task` to another task.
- Proof steps and environment probes receive one more environment variable, `WALDEN_PROOF_CHAIN`. Walden sets it for what it starts: do not set it by hand.
- JSON stays additive within `v0beta1`: no new field. The ledger keeps its schema version and its fields.
- The skill guide gains one rule and still works with CLI v0.10.4 or newer. Update the binary and the guide independently: the guide with `npx skills update walden`.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All ten tasks of the approved `proof-containment` specification re-proven against the release tree.
- 28 new test functions in 14 files. The tests of the nests run the compiled binary two and three commands deep, and every fixture in which Walden launches Walden counts its depth and stops by itself. They were written first and run on the code as it was: without the refusal a cycle through two features went on to the depth where the fixture gives up, and without the stop the innermost step was still running after each of the three signals, for each of the five commands, and after a timeout.
- Six temporary changes that each break one property, each in an isolated copy, each failed a test: a refusal that ignores the task, one that ignores the repository, `evidence status` treated as a command that runs proofs, a watch that also catches the signals ignored at the start, an end by exit status in place of the signal, and the same grace period at every depth.
- With the compiled CLI, beside a v0.16.1 built from its tag, in a Linux container with a limit of 1,500 processes: the outputs above. In the same container, with an init as process 1 and with a process 1 that collects no orphans, a timeout stopped nests two and three commands deep, and each of the three signals a nest three commands deep, also with an innermost step that ignores `SIGTERM`. No process was left running, and after the signals the ledgers and the working trees were as before. Without an init the stops left 31 zombies, and nothing that runs.
- With the compiled CLI on macOS, beside the released v0.16.1: the comparisons on the portfolios and on the help, under What does not change. The count of the plans is a reading of their `command:` lines: nothing was run.
- `go vet ./...`, `go build ./...`, `go test ./...` and `go test -race ./...`, on macOS and, as the CI runs them, in a Linux container with Go 1.25.0, `dash` as `sh` and a user who is not root.
- Not checked: Windows beyond the build and `go vet`.

## Walden v0.16.1

Evidence follows the working tree when the Walden root is a subdirectory of its repository. The root is the directory that holds `.walden/`. It is usually the top level of a git repository. It can also be a directory of a larger one, as the example this repository ships, `examples/todo-app-demo`, is. Git reports the status of a working tree with paths from the top level, and the capture of the tree looked for those paths under the root. In a subdirectory it found none and passed over them, so the code identity was the one of the commit, whatever the tree held. The identity has been built this way since the evidence ledger exists, v0.8.0.

If you keep a Walden root inside a larger repository, run `walden verify <feature> --all` for its features once after updating. Evidence recorded there by an earlier release is not examined again, and a record made on a tree with uncommitted paths carries the identity of its commit. With the root at the top level nothing changes.

### An uncommitted change reaches the evidence

A repository whose Walden root is `pkg/app` holds one feature, with a delivery task and a regression task completed and committed. A file that the regression proof reads is changed and not committed:

```
$ walden evidence status demo
Summary: evidence status for demo: 1 delivered, 1 stale-code
Current identity: commit fd150b9551efe65da5fa9b1602760715a71df79d plus 1 uncommitted path(s)
- changed status.txt
```

v0.16.0 answered `1 verified, 1 delivered` and `no uncommitted path`, and `walden verify demo` answered that nothing needed verifying. The proof now runs, and fails on the change:

```
$ walden verify demo
verification failed for demo: 1.2
Next action: Fix the failing proofs and rerun walden verify demo
```

`walden task status` warns about the stale task, and `walden trace` and `walden release check` report the same state. The paths a record keeps and a report names are relative to the root.

### What a root in a subdirectory no longer lets through

With v0.16.0 and the same files in two repositories, one with the root at the top level and one with the root in a subdirectory:

| Situation | Root at the top level | Root in a subdirectory |
| --- | --- | --- |
| A proof passes only on uncommitted content, which is then discarded | `stale-code`, NOT RELEASABLE | `verified`, RELEASABLE, also with `--strict` |
| A delivery proof passes on a tree with uncommitted paths | not attested | attested, and `delivered` from then on |
| A proof changes a file during `walden verify --all` | its task fails and the file is named | it passes |

A root in a subdirectory now answers as the root at the top level does, in all three. It derives the identity the same files give a root at the top level, in every state of the working tree: a path modified, staged, untracked, deleted or renamed, a changed mode. A change under `.walden/` still leaves the identity as it is, and so does a change to a file outside the root.

### The release gate in a subdirectory

Two more faults were on the safe side. An uncommitted path under the root's `.walden/` blocked in default mode, where at the top level it warns. With the ledger alone uncommitted:

```
$ walden release check demo
Summary: RELEASABLE — 1 feature(s) certified [feature: demo], 1 delivered task(s) not proven again, commit fd150b9551ef
```

```
Warnings:
- uncommitted under .walden/ (not blocking): pkg/app/.walden/evidence/demo.json
```

Under `--strict` the same path blocks, as at the top level. And strict certification of the portfolio looked for `.walden/specs` at the top level of the commit, so it could not pass. With everything committed:

```
$ walden release check --strict
Summary: RELEASABLE — 1 feature(s) certified [portfolio: demo], 1 delivered task(s) not proven again, commit cc31b9398550
```

An uncommitted path that is not under the root's `.walden/` blocks, under the root or anywhere else in the repository. The gate names every path as git does, from the top level.

### A path that cannot be placed

When git reports an uncommitted path and does not say where the root lies in its working tree, or reports a path that is not under the root, the code identity is unavailable: tasks read `unattested`, `walden verify` refuses to run and `walden release check` blocks. Such a path used to be passed over without a word. A git that answers the status answers this question too; the rule is there so that no path is ever left out of an identity in silence.

### What does not change

- With the root at the top level: every answer. The manifest, its keys and its digest are as they were, so no recorded evidence goes stale because of the upgrade, in either layout.
- The identity of a root in a subdirectory covers the files under it and no file outside it, as its committed part always did.
- No command gains a flag, no help text changes, and the JSON result and the ledger gain no field.
- Authoring in a subdirectory is as it was: `walden feature init` asks for `.git` in the root, and `walden repo init` creates a repository in a directory that has none, also inside another repository.

### Limits

- A proof that reads a file outside the root is not protected by the identity: a change to that file leaves the evidence as it was.
- Evidence recorded in a subdirectory by an earlier release is not examined again, and nothing in a record tells one made on uncommitted content from a sound one. `walden verify <feature> --all` proves the regression tasks again. A delivered task stays delivered until its proof or its statements change.
- The gate judges the working tree of the whole repository: an uncommitted file in another directory blocks the certificate of this root.
- When a path cannot be placed, the texts are the ones for an identity that is not available, and the gate's says that there is no usable git repository.
- On a tree with uncommitted paths a capture asks git one more read-only question, `git rev-parse --show-prefix`, and a release check asks it twice.

### Compatibility and distribution

- **Breaking (gate criteria contract):** with the root in a subdirectory, three verdicts of `walden release check` change. A proof that passed on uncommitted content no longer certifies once that content is gone. An uncommitted path under the root's `.walden/` warns in default mode, where it blocked. Strict certification of the portfolio can pass, where it could not. No verdict changes with the root at the top level.
- JSON stays additive within `v0beta1`: no new field. The ledger keeps its schema version and its fields.
- No flag, evidence state or help text is added or changed.
- The skill guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All five tasks of the approved `subdirectory-root` specification re-proven against the release tree.
- 16 new tests in seven files, and 12 files that hold what v0.16.0 wrote in each layout. Every test through the commands runs the same steps with the root at the top level and in a subdirectory. They were written first and run on the code as it was: in a subdirectory the identity did not move in eight of eleven states of the tree, a delivery proof was attested on a tree with uncommitted paths, `release check` certified with and without `--strict`, and a proof that changed a file passed. The halves at the top level, the tests on files outside the root and the test on recorded ledgers passed before and after: they hold what must not move.
- Five temporary changes that each break one property, the placement, the refusal of a path outside the root, the refusal when git does not answer, the `.walden/` of the root and the listing of the portfolio, each failed a test.
- With the compiled CLI: the outputs above, on a repository this release built. Beside v0.16.0, the help of 32 commands and groups is the same. On copies of 143 portfolios that hold 5,547 features, documents only, `validate --all --json`, `release check --json` and `trace --json` give the same bytes. On copies of the 92 of those portfolios that are under git, with their repositories: for the 85 with the root at the top level, `release check --json` and `adopt --json` give the same bytes, on the tree as cloned and with one changed and one untracked path; for the 7 with the root in a subdirectory they give the same bytes on the tree as cloned, and with the two paths the only fields that differ are 35 values of `current_identity` in each command.
- In a clone of this repository, with `complete` broken in `examples/todo-app-demo` and not committed, v0.16.0 answers `3 verified` and that nothing needs verifying; this release answers `3 stale-code` and fails the two proofs that read the change.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.
- Not checked: Windows.

## Walden v0.16.0

`walden trace <feature>` joins criteria, proofs and evidence in one report. A reviewer asks one question for each acceptance criterion: which proof covers it, and is that proof still standing? The answer was in three places. The requirements hold the criteria. The plan holds the leaf tasks that name them and the proof steps that declare, in `covers`, what they prove. The evidence ledger holds what each proof did. To learn that a criterion is covered by the second step of a task, and that the evidence of that task is stale, a person read `tasks.md` beside the output of another command.

### One entry for each criterion

On a repository with one feature, whose delivery task and regression task are both completed:

```
$ walden trace demo
Summary: trace for demo: 4 statement(s), 1 hole(s): 0 unnamed, 1 uncovered, 0 not-standing
Trace:
- R1.AC1: named by 1.1
  - 1.1 step 1, delivered (delivery proof): grep -q released notes.txt
- R1.AC2: named by 1.2
  - 1.2 step 1, verified: sh -c "test -f main.go"
- R1.AC3: named by 1.2
- NFR1: named by 1.2
  - 1.2 step 1, verified: sh -c "test -f main.go"
Holes:
- R1.AC3: named by 1.2, covered by no proof step
Exit code: 0
```

Every acceptance criterion is listed, in the order of the requirements, with the leaf tasks whose `Requirements` line names it and the proof steps whose `covers` lists it. Each step carries the evidence state of the leaf it belongs to, the one `walden release check` derives, and the steps of a leaf that declares a delivery proof are marked. A non-functional requirement or a constraint follows the criteria when a leaf names it or a step covers it.

`walden release check demo` certifies this feature: a criterion that a task names and no proof step covers is not one of its criteria. `walden validate` lists it in its JSON result. The trace names it beside the task.

### Three kinds of hole, counted apart

- `unnamed`: a criterion that no leaf task names. `walden validate --all` fails on such a plan.
- `uncovered`: a criterion that a leaf names and no proof step covers, with the leaves that name it.
- `not-standing`: a statement covered by a step of a leaf that is neither `verified` nor `delivered`, with the leaf, the step and the state.

The summary counts each kind and the list opens with the criteria that lack a proof, because the two need different work. A missing proof needs a change of the plan. A proof that is not standing usually needs `walden verify`: the code identity is the one of the repository, so after a change every regression proof is `stale-code` until it runs again. The same repository after a change to one file, in the summary and the holes of its report:

```
$ walden trace demo
Summary: trace for demo: 4 statement(s), 3 hole(s): 0 unnamed, 1 uncovered, 2 not-standing
```

```
Holes:
- R1.AC3: named by 1.2, covered by no proof step
- R1.AC2: 1.2 step 1 is stale-code
- NFR1: 1.2 step 1 is stale-code
```

The delivered task adds no hole: its proof attested a delivery and is not expected to pass on later code.

### A table for a pull request, and JSON

`--markdown` prints a table with one row for each pair of statement and proof step, then the holes, and nothing else:

```
$ walden trace demo --markdown
| Statement | Named by | Proof step | Evidence | Command |
| --- | --- | --- | --- | --- |
| `R1.AC1` | 1.1 | 1.1 step 1 (delivery proof) | delivered | `grep -q released notes.txt` |
| `R1.AC2` | 1.2 | 1.2 step 1 | stale-code | `sh -c "test -f main.go"` |
| `R1.AC3` | 1.2 | | | |
| `NFR1` | 1.2 | 1.2 step 1 | stale-code | `sh -c "test -f main.go"` |

Holes: 3 (0 unnamed, 1 uncovered, 2 not-standing)

- `R1.AC3`: named by 1.2, covered by no proof step
- `R1.AC2`: 1.2 step 1 is stale-code
- `NFR1`: 1.2 step 1 is stale-code
```

A `|` inside a command is escaped, so it does not open a cell. Text and Markdown show a command of more than 120 characters cut to 120, the last one being `…`.

`--json` carries every field in the block `result.trace`: each statement with its kind, its leaves and its proof steps, each step with its whole command, and each leaf with its state and its design references as the plan writes them. The JSON reference, `docs/reference/json.md`, lists the fields. `--markdown` and `--json` cannot be combined.

### The skill guide lists the command

The command table of the skill guide gains one row for `walden trace`, under the condition CLI v0.16.0 or newer. An agent that follows the table can run the trace and put its table in a pull request, and the row says that `walden release check` still judges.

### What does not change

- No verdict of `walden validate`, `walden release check` or a review gate changes. The trace reads through two functions those commands already ran: on 5,547 features of real portfolios this release and v0.15.3 print the same bytes for `validate --all --json` and `release check --json`.
- The help of every other command is as v0.15.3 printed it. `walden --help` gains the two lines of `trace`.
- The JSON result of the other commands gains no field.
- No evidence state, ledger field or document field is added.

### Limits

- A trace shows what the plan declares in `covers`. It does not judge whether a proof proves its statement.
- On a tree that moved since its last `walden verify`, most holes are `not-standing`. The trace is made for the moment of delivery, after a verify.
- A large feature gives a long table: of 5,541 features traced on real portfolios, two give a Markdown output longer than the 65,536 characters of a comment. Nothing splits it.
- One feature for each run, and nothing is posted: the table is yours to paste.
- The design references of a task are reported as written, in JSON only, and are not checked against the design.
- A plan that does not parse fails the trace, naming the file and the line.

### Compatibility and distribution

- No breaking change: a new command, and no gate criterion or approval rule changes.
- JSON stays additive within `v0beta1`: one new block, `result.trace`, set only by the new command.
- The skill guide gains one row and still works with CLI v0.10.4 or newer. Update the binary and the guide independently.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All six tasks of the approved `criterion-trace` specification re-proven against the release tree.
- 28 new tests in twelve files. 24 were seen failing before their code was written; three pin responses that existed before code moved, and one asserts that the results of the other commands hold no `trace` key.
- With the compiled CLI: the outputs above, on a repository this release built from `repo init` to `task complete`. On copies of 143 portfolios that hold 5,547 features, the same bytes as v0.15.3 for `validate --all --json` and `release check --json`; a trace for 5,541 features and a failure that names the plan for the six that do not parse; in each of the 5,316 features the validator accepts, the `uncovered` holes are the criteria it lists under `proof_reference_coverage`. On a portfolio with ledgers and git, the state of every leaf of 44 features is the one `release check` reports.
- The trace was seen to start no proof and no environment probe, and to leave every file of a repository as it was, the git index included. Four temporary changes that break one of those properties each failed the test meant for it.
- GitHub's Markdown API rendered the table the tests expect as rows of five cells, each command intact.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.
- Not checked: Windows.

## Walden v0.15.3

`walden adopt` no longer seals a chain whose own record says it is stale. A design or a plan approved before fingerprints records the approval time of the upstream it was reviewed against. Releases before v0.4.0 called the chain stale when that time differed from the upstream's, as it does after the upstream is revised and approved again. `walden adopt` never read it: it planned such a feature as `backfill`, and `--apply` joined the downstream to the new upstream, so the chain read fresh without a review.

If you ran `walden adopt --apply` with v0.10.0 to v0.15.2 on documents approved before v0.4.0, run `walden adopt` once after updating. It writes nothing, and it names the links to look at.

### A legacy link whose times differ blocks its feature

Where a design or a plan records no source fingerprint and the approval time it records differs from the upstream's `approved_at`, the feature is `blocked`. Among the lines of the plan:

```
$ walden adopt demo
Summary: ADOPTION PLAN — 0 backfill, 0 re-prove, 0 complete, 1 blocked (0 doc(s) to seal, 0 task(s) to re-prove)
- demo: blocked (design.md records requirements.md approved at 2026-11-23T11:50:38Z, but requirements.md was approved at 2026-11-23T11:50:39Z: design.md was approved against another approval — run walden reconcile demo and re-approve)
```

v0.15.2 planned that feature as `backfill` with three documents to seal. Nothing in it is sealed now. `walden adopt demo --apply` exits 1 and leaves its documents as they are, and a run on the whole portfolio adopts the other features and reports this one. The sealer reads the links again before it writes, so the rule does not depend on the plan having been read.

The way out is the one the reason names. `walden reconcile <feature>` returns the approved documents to draft, each is opened for review and approved again, and the plan then reports the feature by its new seals.

A link that records no approval time, under an upstream that carries one, counts as a link whose times differ. A chain whose times agree is adopted as before: v0.15.2 and this release seal the same documents byte for byte alike.

### A sealed link whose times differ is reported

A link that already carries a fingerprint is judged by fingerprints alone, so the class of its feature does not change. When the time it records differs from the upstream's, the plan warns:

```
$ walden adopt demo
Summary: ADOPTION PLAN — 0 backfill, 0 re-prove, 1 complete, 0 blocked (0 doc(s) to seal, 0 task(s) to re-prove)
Next action: See the adoption guide for each link the warnings name, then approve its downstream documents again
Warnings:
- demo: design.md is sealed to requirements.md but records it approved at 2026-11-23T11:50:38Z, and requirements.md was approved at 2026-11-23T11:50:39Z: either requirements.md was approved again without a change, or a backfill by v0.10.0 to v0.15.2 joined them without a review — the adoption guide says how to tell; to clear this, open for review the approved documents below requirements.md, the last one first, and approve them again, the first one first
```

Two histories leave that record, and the documents do not say which one is theirs:

- **The upstream was approved again without a change.** v0.4.0 to v0.9.0 let an upstream be approved again while its downstream stayed approved; v0.9.1 and later refuse that approval. Nothing is missing.
- **A backfill joined a chain the times called stale**, with v0.10.0 to v0.15.2. A review is missing.

The adoption guide, `docs/adoption.md`, has a section on these links. It gives the search of the git history that tells the two histories apart, and the steps that clear the warning: open for review the approved documents below the upstream, the last one first, and approve them again, the first one first. An apply run names the same links, ahead of the warnings of its proofs.

### What does not change

- Only `adopt` reads the times. `status`, `validate`, `reconcile`, `release check` and the review gates judge a chain as before: where fingerprints are present, they alone decide freshness.
- A chain that an earlier release sealed keeps reading fresh. It is reported, not blocked and not unsealed.
- A feature blocked for a fingerprint that no longer matches its document is reported for that, as before.
- The trust assumption of the backfill stays for the body of a document: an edit made between a recorded approval and the backfill cannot be seen.

### Limits

- The plan does not tell the two histories of a reported link apart, because the documents do not record which command wrote a fingerprint. The search of the guide needs the git history of the document.
- A chain approved under fingerprints, whose upstream was approved again without a change, is warned although it misses no review. Approving its downstream documents again clears the warning.
- The times are compared as text, as the releases that judged by them compared them. Two notations of one instant differ.
- The second question of the report, sealing recorded approvals without proving completed work again, is not part of this release.

### Compatibility and distribution

- **Breaking (adoption contract):** a feature that v0.15.2 planned as `backfill` can now be `blocked`, and `walden adopt --apply` exits 1 for it. No verdict of `walden release check` changes and no approval is refused.
- JSON stays additive within `v0beta1`: no new field. The block uses the `class` and the `reason` a blocked feature already has, and the warning is carried by `result.warnings`.
- No class, flag, document status or evidence state is added.
- The skill guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All five tasks of the approved `adopt-legacy-link-check` specification re-proven against the release tree.
- Twelve new tests on three sets of real documents: approved by v0.1.0, sealed by `adopt --apply` of v0.15.2, and approved under fingerprints by v0.4.0. Eleven were seen failing before their code was written; one pins what already held, for a legacy chain whose times agree.
- Every tag from v0.1.0 to v0.15.2 was built and asked to approve again, unchanged, the requirements of a chain it had approved: v0.1.0 to v0.3.0 record the approval without fingerprints, v0.4.0 to v0.9.0 record it under fingerprints, v0.9.1 to v0.15.2 refuse it.
- With the compiled CLI: the steps of the report give `1 blocked` where v0.15.0 gave `1 backfill`, `--apply` exits 1 and leaves the documents, and after `reconcile` and the new approvals the feature is `complete`. On the three sets of documents the block, the warning and both remedies behave as described, and `status`, `validate`, `release check` and `task status` answer as v0.15.2 does. On copies of 143 portfolios that hold 5,547 features, one feature moves from `backfill` to `blocked`, one feature present in two copies is warned, and no other class changes.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.
- Not checked: Windows.

## Walden v0.15.2

`walden validate` no longer says VALID on an evidence ledger it cannot read. `validate` judged the three documents of a feature and never opened its ledger, `.walden/evidence/<feature>.json`. A ledger that a merge left with git's conflict markers is not JSON, and validation still passed. The generated CI workflow runs only `validate`, so the broken ledger went through the pull request and surfaced at delivery, when `walden release check` blocked.

### Validation fails on a ledger that cannot be read

`walden validate` now reads the ledger of every feature it validates and fails when the file exists and cannot be read. With conflict markers left in a ledger:

```
$ walden validate demo --all
Summary: INVALID: evidence ledger .walden/evidence/demo.json cannot be read: it holds git conflict markers (parse: invalid character '<' looking for beginning of value; retain the ledger for diagnosis)
```

The command exits 1 and leaves the ledger as it is. It tells three causes apart: a file that is not JSON, a schema version this CLI does not support, and a ledger that names another feature. When the file holds conflict markers the summary says so, because the parser only reports an unexpected character.

A run with no feature name applies the check to every feature. The one whose ledger cannot be read is reported as invalid with the same summary, the others keep their verdict, and the run exits 1.

### What does not change

- A missing ledger is an empty ledger, as for every other command.
- A ledger that can be read does not change the verdict. Stale or failed evidence stays with `walden evidence status`, `walden verify` and `walden release check`.
- `walden review approve` validates the documents of a phase, as before, and does not read the ledger. `walden release check` keeps its criteria: it already blocked on a ledger it could not read.

### CI gets the check when its pin is refreshed

The generated workflow installs the release its pin names, so it runs this check only once the pin names v0.15.2 or later. Run `walden repo init` again after updating: since v0.15.1 it replaces the version in the install step and keeps every other file.

### Limits

- A ledger written by a later release cannot be read by this one, and `validate` reports the unsupported schema version. A workflow pinned to a release earlier than the one that wrote the ledger fails on it until the pin is refreshed.
- A ledger that is valid JSON but was merged wrongly, such as one that holds the record of a task twice, can be read: the last record wins, as for every command.
- Ledger files of features that no longer exist under `.walden/specs/` are not read.
- The check finds a broken ledger. It does not resolve the conflict.

### Compatibility and distribution

- JSON stays additive within `v0beta1`: no new field. The finding travels in `summary`, and in the `summary` of the feature in a portfolio run.
- `walden validate` exits 1 for a feature whose ledger cannot be read, where it exited 0. No verdict of `walden release check` changes and no approval is refused.
- No ledger field, document status or evidence state changes.
- The guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- Both tasks of the approved `validate-ledger-readability` specification re-proven against the release tree.
- Six new tests. Four were seen failing on v0.15.1 for the behavior each one names; two pin what already held: a missing or readable ledger does not change the verdict, and `review approve` does not read the ledger.
- With the compiled CLI: the reported steps give INVALID with exit 1 and leave the ledger untouched. On the ledgers of a repository with 21 features and on the 42 features of this repository's portfolio, which hold 39 ledgers, five of them with attestations, the verdicts are those of v0.15.1. With conflict markers put in one of those ledgers, v0.15.1 answers VALID and this release answers INVALID, naming the file.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.
- Not checked: Windows.

## Walden v0.15.1

`walden repo init` no longer overwrites files that exist. Since v0.1.0 a run wrote its template over every bootstrap file that differed from it, and said nothing. A second run replaced a filled constitution, the lessons recorded by `walden lesson log`, a customised `.gitignore` or pull request template and an adjusted workflow; a first run replaced a pull request template the repository already had. Content that was never committed was lost. The documented way to refresh the workflow's pin after an upgrade was such a run.

If you are on an earlier release, update before you run `walden repo init` on a repository that is already initialized.

### Existing files are kept

A run creates the bootstrap files that are missing and keeps the ones that exist: `.walden/constitution.md`, `.walden/lessons.md`, `.walden/.gitignore` and `.github/pull_request_template.md`. On a repository whose constitution and pull request template were filled in:

```
$ walden repo init
Summary: repository initialized
Skipped files:
- .walden/constitution.md
- .walden/.gitignore
- .walden/lessons.md
- .github/pull_request_template.md
- .github/workflows/validate-walden.yml
Git: repository already initialized
Next action: Run walden feature init <name>
Exit code: 0
```

Creation is exclusive: a file is written only where none exists, so no comparison with the template decides whether content survives. A first run on a repository that already has a pull request template creates the other four files and lists that one as skipped.

### The pin is refreshed in place

The one change a run makes to an existing file is the version in the install step of `.github/workflows/validate-walden.yml`, which it sets to the version of the running CLI. After an upgrade from v0.14.5 the workflow is listed as updated and differs by one line:

```diff
-        run: go install github.com/andrearaponi/walden/cmd/walden@v0.14.5
+        run: go install github.com/andrearaponi/walden/cmd/walden@v0.15.1
```

Every other byte of the workflow stays, so the triggers and steps you adjusted survive the refresh. The new content replaces the file atomically and keeps its permission bits.

A workflow that does not install the CLI with `go install` is kept and reported. That includes the workflow written by v0.1.0, which ran a script instead:

```
Warnings:
- .github/workflows/validate-walden.yml names no walden install target, so its pin was not refreshed: delete the file and run walden repo init again to regenerate it from the current template
```

If the existing workflow cannot be read, the run fails naming it, before git is initialized and before any file is created.

### Limits

- A run no longer restores a template. To regenerate a file from the current template, delete it and run the command again.
- A template that changes in a later release does not reach a file that exists.
- The refresh matches text, not YAML: an install target inside a comment is refreshed too.
- A run with an older binary sets the older pin, as before.
- A workflow that is a symbolic link is replaced by a regular file when its pin is refreshed.
- Content that an earlier release already replaced is not recovered.

### Compatibility and distribution

- JSON stays additive within `v0beta1`: no new field. Kept files appear under `skipped_files`, a refreshed workflow under `updated_files`, and `warnings` carries the one entry above.
- A first run on an empty repository creates the same five files as before.
- `walden repo init --help`, the CLI reference and the CI guide now say what a run does to existing files.
- No gate, ledger field, document status or evidence state changes.
- The guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 4 tasks of the approved `repo-init-rerun-safety` specification re-proven against the release tree.
- Twelve tests written before the code and seen failing on v0.15.0 for the behavior each one names. The tests that pin the workflow pin and `.walden/.gitignore` are unchanged.
- With the compiled CLI on temporary repositories: the reported steps leave `git status` empty; a recorded lesson, a customised `.gitignore`, an adjusted workflow and a constitution that was never committed are kept; a run after v0.14.5 changes the single line of the pin; a pull request template older than the first run is kept; the v0.1.0 workflow is kept with the warning.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.
- Not checked: Windows.

## Walden v0.15.0

A plan can now say that a proof attests a delivery. Until this release every proof was judged as a regression that must keep passing. A proof that describes what shipped, such as a version string in a document or an evaluation observed once, failed as soon as the delivered text moved on, and the feature read NOT RELEASABLE until someone rewrote the proof. A delivery proof is attested once, on the tree of a commit, and is not proven again. **This changes the criteria of the release gate.**

### Declare a delivery proof

```markdown
- [ ] 1. Name the release in the README
  - Requirements: `R1.AC1`
  - Design: Architecture
  - Proof: delivery
  - Verification:
    - command: ["grep", "-q", "version 1.2", "README.md"]
      covers: ["R1.AC1"]
```

- `- Proof: delivery` is a metadata line of a leaf task, and `delivery` is its only value. A task without the line holds a regression proof, as before.
- The declaration is part of the task-definition fingerprint, so it is a change of the plan that needs the plan's approval. The CLI never adds or suggests it.
- `walden validate` warns about the statements that only delivery proofs cover, before the plan is approved:

```
- statement(s) covered only by delivery proofs, which are not proven again once attested: R1.AC1
```

### Attested, then `delivered`

A delivery proof that passes on a tree with no uncommitted path outside `.walden/` is attested: its record names the commit of that tree. `task complete` usually runs on work that is not committed yet, so the first `walden verify` after the commit proves the task again and attests it. With commit ids shortened here:

```
$ walden verify demo
Summary: verification passed for demo: 1 task(s) re-proven, 1 skipped as verified
- 1: delivered at 97a4c63a… [binding=current code=current execution=supported]
```

The README then moves on to the next version. The delivered task is kept, with or without `--all`, and `--task` refuses it:

```
$ walden verify demo --all
Summary: verification passed for demo: 1 task(s) re-proven, 0 skipped as verified, 1 kept as delivered
- 2: verified [binding=current code=current execution=supported]
Kept as delivered: 1 at 97a4c63a…

$ walden verify demo --task 1
task "1" is delivered: its proof was attested at commit 97a4c63a… and is not run again — a delivered task is proven again only after its declaration or its proof changes in the approved plan, or after a statement it names changes
```

- **What keeps the state.** The task's definition is the attested one, and the statements it names read as they did. Later changes to the code do not touch it, and neither does a re-approval of the requirements or of the design that leaves those statements alone.
- **What loses it.** A statement the task names is reworded or removed, or the task's definition changes, the removal of the declaration included. The task then reads `stale-spec` and is proven again.
- **Without an attestation** a delivery task is judged as a regression task. `walden evidence status` says why its recorded pass is no attestation and what attests it.

### The release gate names what it did not prove again

```
$ walden release check demo
Summary: RELEASABLE — 1 feature(s) certified [feature: demo], 1 delivered task(s) not proven again, commit d40acb19b3c7
- demo: chain=pass validation=pass decisions=pass evidence=pass
  - 1: delivered at 97a4c63a… [binding=current code=stale execution=supported]
  - 2: verified [binding=current code=current execution=supported]
  only delivery proofs cover: R1.AC1
```

**Breaking (gate criteria contract): a delivered task no longer blocks.** `walden release check` accepts a `delivered` task under the `evidence` criterion without its proof being run again. The verdict never reports it as `verified`: it lists the task with the commit it was attested on, a releasable verdict states the number of delivered tasks, and each feature lists the statements that only delivery proofs cover. Nothing changes for a plan that declares no delivery proof.

### A recorded pass is sealed, not replayed

A plan written before this release often holds proofs that describe a delivery. Once the plan declares one, the pass its record already holds is the fact worth keeping: running the proof again would at best repeat it and at worst replace it with a failure. `walden verify` leaves that pass alone unless `--task` names its task, and `walden adopt --apply` seals it as an attestation without executing the proof:

```
$ walden evidence status legacy
- 1: stale-spec (delivery proof, awaits adoption) [binding=changed code=stale execution=supported]

$ walden verify legacy
Summary: verification passed for legacy: 1 task(s) re-proven, 0 skipped as verified, 1 left for adoption
Left for adoption: 1 — walden adopt legacy

$ walden adopt legacy
- legacy: backfill (1 recorded pass(es) to seal)
  seal 1 at 11e75372…

$ walden adopt legacy --apply
Summary: ADOPTION — sealed 0 doc(s), verified 0, failed 0, skipped 1, blocked 0, errors 0, sealed 1 recorded pass(es)

$ walden evidence status legacy
- 1: delivered at 11e75372… (sealed by adoption) [binding=current code=stale execution=supported]
```

Four checks run in order, and the first that fails leaves the pass unsealed with its reason:

| Reason | Meaning | What proves the task again |
| --- | --- | --- |
| `no-provenance` | The execution provenance of the pass is not supported. | Apply, as for any task that is not verified. |
| `proof-changed` | The recorded proof differs from the approved one in more than the declaration. | Apply, as above. |
| `statements-unknown` | It cannot be established that the statements the task names read as they did at the pass. | `walden verify <feature> --task <id>` |
| `no-commit` | No commit among the last 200 reachable from `HEAD` holds the tree the pass ran on. | `walden verify <feature> --task <id>` |

Sealing adds the attestation to the record and changes nothing else in it. The commit is searched by code identity, most recent first, so the pass need not have run on a committed tree: what counts is that a commit holds exactly the tree it ran on.

### What it found

On an isolated copy of this repository's own portfolio, 40 features, with the compiled CLI of this release:

- **Nothing changes without a declaration.** 244 read commands gave the same states, verdicts and adoption plans as v0.14.5. The one difference was the version label of the binary in the profile diagnostics.
- **Seven recorded passes were sealed**, each on a commit found between 13 and 69 commits back in the history, and each record was identical to before in every other field. Three features that only a delivery proof kept from certification became releasable.
- **Ten other delivery proofs were not helped by the declaration.** Four passes had legacy provenance and six tasks held no recorded pass, and all ten proofs fail today. They need a rewritten proof or a retirement, as before.
- **Seal before revising the requirements.** Records written before v0.14.5 keep no statement fingerprints. For such a record, a re-approval of the requirements before the sealing left the pass unsealed with `statements-unknown`, also when only the introduction had changed.
- **Mixed leaves.** Most of the seven leaves held lasting checks beside the one-time observation. Declared whole, they moved up to 29 statements of a feature under "only delivery proofs cover". Splitting such a leaf changes its recorded proof, so the lasting checks belong in a new regression leaf.

### Limits

- A delivered task is not proven again. The verdict says what it accepted without proving, not that the proof still passes.
- The attested commit is not checked against the history of what is certified: after a squash merge or in a shallow clone it may not be there.
- A pass on a tree with uncommitted changes is no attestation, whatever its result.
- A sealed attestation names the most recent commit that holds the tree the pass ran on. That can be a later commit with the same code, such as the merge of the branch.
- The declaration is for a fact about what shipped. A check that must keep holding gets a regression leaf of its own, and the declaration is never a way to silence a failing regression proof.

### Compatibility and distribution

- **Gate change.** The acceptance of delivered tasks is a breaking change of the gate criteria, labeled as such in the changelog. Verdicts for plans that declare no delivery proof are those of v0.14.5.
- **A ledger that holds an attestation is written as `v1alpha3`.** Any other ledger stays `v1alpha2`, and a ledger whose last attestation is gone goes back to it. An earlier CLI refuses a `v1alpha3` ledger, naming the version, so that it cannot prove a delivery again and replace its attestation. It also skips the declaration and judges a delivery task as a regression task. Once a plan declares a delivery proof, use this release or a newer one everywhere that repository is read, locally and in CI.
- **JSON stays additive within `v0beta1`.** Evidence entries gain `delivery`, `attestation` and `awaits_adoption`; `verify` gains `kept` and `left_for_adoption`; `release check` gains `delivery_only` on each feature; `adopt` gains `sealable_passes`, `sealed_passes` and `unsealed_passes`; `evidence status` gains `explanation.attestation`; the task of `task status`, `task start` and `task complete` gains `proof`. The state vocabulary gains `delivered`: exhaustive clients must handle it, and it is not `verified`.
- No command and no flag is added. The help of `verify`, `adopt`, `release check` and `evidence status` describes the behavior.
- **The guide** says which proofs to declare as delivery proofs, that the declaration never silences a failing regression proof, and that a recorded pass goes through `walden adopt` before any `walden verify`. It tells the agent to read `walden verify --help` for the capability, names no version, and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 20 tasks of the approved `proof-lifecycle` specification re-proven against the release tree.
- An end-to-end run with the compiled CLI on a small repository, which produced the reports above, a second apply that left the ledger byte-identical, and a portfolio verdict with two delivered tasks.
- The run on a copy of this repository's portfolio described under "What it found". The portfolio itself was not touched.
- The released v0.14.5 on ledgers written by this release: it refuses each ledger that holds an attestation, naming the version, and validates the plans that carry the declaration.
- Guards recorded from the released v0.14.5 binary before any change: fingerprints, states, verdicts and JSON of a portfolio without declarations, each failing under a mutation.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.5

Stale evidence now says what changed. Until this release a `stale-code` task reported that the recorded and current code identities differ, and a `stale-spec` task that the recorded bindings differ from the current chain: true, and no help in deciding whether the change concerns the proof. `walden evidence status` now names the paths, the approvals and the statements that changed since each proof ran, and shows what the current code identity is made of. The release also corrects the code identity of a renamed file.

### `evidence status` says what changed

After three edits to a clean tree, with commit ids shortened here:

```
Current identity: commit 46a53dd3… plus 3 uncommitted path(s)
- changed README.md
- removed SECURITY.md
- added (untracked) vendor-copy/SKILL.md
Evidence:
- 1.1: stale-code [binding=current code=stale execution=supported]
  code-stale: recorded and current code identities differ
  since commit 46a53dd3…: changed README.md, removed SECURITY.md, added vendor-copy/SKILL.md
  recorded duration: 4406 ms
```

After the requirements were approved again with one criterion reworded:

```
- 1.2: stale-spec [binding=current code=current execution=supported]
  chain-changed: recorded requirements/design bindings differ from the current chain
  changed approvals: requirements
  changed statements: R1.AC5 changed
  recorded duration: 845 ms
- 1.3: stale-spec [binding=current code=current execution=supported]
  chain-changed: recorded requirements/design bindings differ from the current chain
  changed approvals: requirements
  changed statements: none of the statements this task names
  recorded duration: 517 ms
```

- **Stale code.** The paths that changed, were added or were removed since the task's proof ran.
- **Stale specification.** The approvals that changed (the requirements, the design, the task's own definition) and, when the requirements did, which of the statements the task names changed or are no longer defined, or that none did. A reworded criterion is told from an edit elsewhere in the document.
- **Current identity.** The commit the identity rests on and each uncommitted path, untracked ones marked. A stray copy or a forgotten edit is visible as an input, where before it only moved a digest.
- **Recorded duration.** How long each recorded proof took, as the measurement of that one execution.

`walden evidence status --help` describes the report. `--json` carries the same facts in `current_tree`, `explanation` and `recorded_duration_ms`, with complete lists; text shows the first 10 items of a list and the number omitted.

### What a record keeps

New records keep three optional groups of facts: the commit `HEAD` named with the paths that differed from it, up to 100; a fingerprint of each requirement statement the task names in its `Requirements:` line or in a `covers:` attribute, acceptance check included; and the duration of each proof step. They hold paths, content identities, fingerprints and durations, never file content or proof output.

### Exact or withheld

An explanation names a path only when the recorded facts establish it. The recorded tree is rebuilt from the commit and the paths, and accepted only when its digest equals the code identity the record was bound to. When a record lacks a fact, names a commit that is not in the repository (rewritten history, a shallow clone, a commit that was never pushed), or keeps facts that do not rebuild its identity, the report says so and names no path or statement. Re-proving the task writes a record with the facts available then.

### The explanations decide nothing

What makes evidence stale does not change. The code identity still covers the whole tree outside `.walden/`, every state is derived as before, and no proof is skipped or reused. State derivation never reads the new facts, so states, exit statuses and release verdicts are the same with and without them. A measurement on a real portfolio showed that narrowing the identity to declared inputs recovers almost no evidence and can keep a false green: this release explains the whole-tree identity instead of narrowing it.

### A renamed file no longer leaves its old path in the code identity

After `git mv`, the identity kept the old path, with the content the last commit had there, until the rename was committed. Committing the rename then moved the identity although no content had changed, so evidence recorded in between went `stale-code` for no reason. And a file created again at the old path with that same content did not move the identity at all, so evidence stayed `verified` on a tree that had gained a file. The old path now leaves the identity as soon as git reports the rename, in the index or, after `git add -N`, in the working tree; a copy keeps its source. In the `git add -N` case `walden release check` also listed a path that does not exist among the uncommitted ones, and no longer does.

### Also in this release

- **`walden update --version` rejects a tag whose numbers carry a sign or a leading zero.** `v+1.2.3`, `v-0.2.3` and `v01.2.3` passed the format check and the update then failed later with a download error for a release that cannot exist. Such a tag is now refused at once.
- **`walden-testability`, a companion skill for the design phase.** For every acceptance criterion it asks what a proof must provoke, where it sees the response from outside, which oracle decides pass or fail without trusting the implementation, and which proof is cheapest; each gap comes with the smallest change that closes it. Install it with `npx skills add andrearaponi/walden --skill walden-testability`. The CLI and the walden guide do not change.

### What it found

- On 9 November the portfolio of this repository held 155 `stale-code` tasks, each with the same sentence and nothing to tell them apart.
- In a run on a copy of this repository with 25 paths already uncommitted when the proofs ran, three later edits were named for every task, and none of the 25.
- The rename defect above was found while writing the tests for the recorded tree: it had been in every release since the code identity was introduced.

### Limits

- A record written before this release lacks the facts until its task is re-proven. `walden verify <feature> --all` does it for work that is still verified.
- Naming the changed paths needs the recorded commit to be in the repository.
- Over 100 differing paths a record keeps their number, not the paths.
- A duration is the measurement of one execution. This release computes no estimate and changes neither the order nor the concurrency of proofs.
- The explanations are in `evidence status`. `release check`, `status`, `task status` and `verify` keep their output and their remedies.
- A statement fingerprint follows the text of the statement and its acceptance check: rewording either changes it, reordering other statements does not.

### Compatibility and distribution

- No gate changes. States, exit statuses and release verdicts are those of v0.14.4 for the same ledger and the same committed tree.
- JSON stays additive within `v0beta1`: `current_tree` on the result of `evidence status`, `explanation` and `recorded_duration_ms` on its entries. No existing field changes.
- The ledger stays `v1alpha2`, with optional fields: `tree`, `statements` and `duration_ms` on each step. **The ledger now keeps step durations**, which v0.12.0 said it did not. `elapsed_ms` of adoption output is still not written.
- An earlier CLI reads a ledger that holds the new fields and derives the same states. When it rewrites the ledger it drops them, and this release then reports them missing until the task is re-proven.
- The text of `walden evidence status` gains a section before `Evidence:` and lines under its entries, and its line in `walden --help` changes. No command and no flag is added.
- Evidence recorded while a rename was uncommitted reads `stale-code` until `walden verify` runs again, as it already did once the rename was committed. `walden release check` never certified a tree with uncommitted changes, so no verdict changes.
- The guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 12 tasks of the approved `staleness-diagnostics` specification re-proven against the release tree.
- An end-to-end run with the compiled CLI on a copy of this repository, which produced the two reports above: the three edits named for each of the 12 tasks, and every task `verified` again once they were undone; a file renamed with `git mv`, proven and then committed, with every task still `verified`; a reworded criterion named for the one task that proves it, and "none of the statements this task names" for the other 11.
- The released v0.14.4 run on a ledger written by this release: the same states for every task. After it rewrote the ledger, this release reported the facts missing and named no path.
- Targeted mutations, each caught by the test meant to catch it: state derivation made to read the new facts, a read command made to write the ledger, an existing JSON field renamed, a recorded commit listed once for each task, three mutations of the rename fix, and the usage line of another command changed.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.4

A decision checkpoint can no longer be sealed unresolved. Until this release `review open` and `review approve` accepted a document still holding an open `[decision: …]` marker, and only `release check` noticed it, after approval. `release check` in turn read the marker literally, so a document that only quoted it could not be certified.

### The review gates refuse unresolved content

`walden review open` and `walden review approve` refuse a document that still holds an open `[decision: …]` marker or an HTML comment that never closes, before changing anything. The refusal names the document, the body line of each finding and how to clear it:

```
review refused: design.md holds unresolved content at body line 51 (unresolved [decision:] marker). To clear an unresolved [decision:] marker, resolve it, or quote it in a code span.
```

Only the document under review is read, and drafts stay free to hold open checkpoints: `walden validate` and `walden status` do not report them. A document left in review by an earlier release is approved once its findings are gone, with no new `review open`.

### A quoted marker no longer blocks

The review gates and `walden release check` read a document with the same scan, in order. A code span between two equal runs of backticks on one line, a fenced code block, a proof step or attribute of `tasks.md` and a terminated HTML comment are quotations, so a document that explains the marker can be certified. A comment, a fence or a code span that never closes hides nothing. `release check` reports each finding as a `decisions` blocker of its own, with its body line and remedy.

### What it found

The scan read 948 specification documents from this repository and 32 others, on isolated copies, and reported one: a draft holding six open checkpoints. A literal reading of the same documents reports four, three of which only quote the marker. Across the 40 features of this repository, one loses its three `decisions` blockers, because its approved documents only quote the marker, and none gains one.

### Limits

- The scan is textual, not a Markdown parser. Indented code blocks and code spans that cross a line are ordinary text, which can only add a finding, and a backslash before a backtick does not escape it.
- The marker is matched as written: `[Decision:` is ordinary text.
- The gates check that no checkpoint is left open, not how it was settled.

### Compatibility and distribution

- A document with no finding keeps its review behavior and output.
- **Breaking (approval contract):** a document under review that holds an open marker or a comment that never closes is now refused, where v0.14.3 opened or approved it. The refusal changes nothing on disk: resolve or quote the finding and run the command again.
- **Breaking (gate criteria contract):** a marker quoted in a code span, a fenced block or a proof line of `tasks.md` no longer blocks `release check`. A comment opener quoted in a code span no longer hides the text after it, so a marker there now blocks.
- JSON stays additive within `v0beta1`: no new field, the refusal travels in the `summary` of the failure envelope.
- No ledger field, document status, proof keyword, evidence state or release guarantee changes. Approval fingerprints are unchanged.
- The guide does not change and still works with CLI v0.10.4 or newer: it already keeps unresolved checkpoints in draft.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 5 tasks of the approved `review-marker-gate` specification re-proven against the release tree, including an end-to-end cycle with the compiled CLI: `review open` and `review approve` refuse a document holding unresolved content and leave it unchanged, then accept it once the content is cleared, with no new `review open` before the approval.
- The scan tested with one subtest per criterion, and on the field corpus above with the same result as a prototype written for the design.
- Three targeted mutations of the implementation, all caught by the tests meant to catch them.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.3

Empty proofs now say so: a proof that passes without running any test warns. `go test` exits 0 when its selector matches nothing, so until this release a proof without `expect_output` stayed green after its test was renamed or removed, and the evidence read `verified` for code no test exercised.

### A passing proof that ran no test warns

When every package line of a `go test` step says `[no tests to run]` or `[no test files]`, the command adds a warning naming the task and the step, and proposing the fix: assert the test by name with `-v` and `expect_output`. `task complete`, `task complete-all`, `verify` with every selection and `adopt --apply` all report it.

The warning decides nothing. The task completes, the exit code stays, the evidence record is that of any passing proof, the task reads `verified` and `release check` judges it as any other. A proof that fails gives no warning, because the failure already stops it.

### Declaring an empty run

A step that means to run no test stays quiet in two ways: the compile-only selector `-run '^$'`, or an `expect_output` naming `no tests to run` or `no test files`. `expect_output: "ok"` does not silence it, because `ok` also matches an empty run.

### What it found

The built binary replayed real proofs from this repository and three others, on isolated copies: 726 tasks executed, 679 passed. 8 steps warned, in 6 tasks, and all 8 were true: no test matched their selector. Three are in this repository, on tasks whose tests were removed in v0.11.0. No warning was false.

### Limits

- A package that ran a test clears the step, so a selector that misses in one of several packages goes unnoticed.
- The check reads only the plain output of `go test` that the step prints: `-json`, other test runners and a step that drops the package lines get no warning.
- A pipeline that keeps only the line of an empty package warns even when another package ran a test, as `go test ./... | tail -1` does when the last package has no test files. None of the measured proofs has that form.

An `expect_output` on the named `--- PASS:` line remains the safeguard, because it fails the proof.

### Compatibility and distribution

- A run with no empty test run keeps its behavior, output and exit code, with two exceptions. `task complete-all` now reports the warnings of its tasks, also when a later proof fails, including the code identity warning it used to drop. `verify` prints its warnings on stderr when a text run fails.
- JSON stays additive within `v0beta1`: no new field, the warning travels in the existing `warnings` array. `task complete-all` keeps `warnings: null` with nothing to report.
- No ledger field, document status, proof keyword, evidence state or release guarantee changes. Approval fingerprints are unchanged.
- The guide does not change and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 5 tasks of the approved `vacuous-proof-warning` specification re-proven against the release tree, including an end-to-end cycle with the compiled CLI, the real `go test` and a real Git repository: a proof completes silently, its test is renamed and committed, `verify` warns and exits 0, `evidence status` reads `verified`, `release check` passes.
- Recognition tested on real `go test` output from a temporary module, beside literal cases.
- Four targeted mutations of the implementation, all caught by the tests meant to catch them.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.2

Single-task verification: a targeted repair no longer pays for the whole feature. Until this release `walden verify` selected completed tasks by state, or all of them with `--all`, and `task complete` refused a completed task, so re-proving one repaired task meant running the proofs of the whole feature. `walden verify <feature> --task <id>` runs the proof of that task alone.

### Re-prove one completed task

`--task <id>` selects one completed leaf task, whatever its state, and runs its proof through the path a plain `verify` uses: the same purity rules, the same record. Every other record stays as it is, a `failed` one included, and orphaned entries wait for the next feature-level run. `--check` works as it does without the flag.

A wrong selection is refused before any environment probe or proof runs: an id that is not a completed leaf task, a repeated or empty `--task`, or `--task` together with `--all`. An empty variable in `--task "$ID"` is an error, not a run of the whole feature.

### A green run is a repair step, not a verified feature

The result states what it covers. `scope.kind` is `task` with the id in `scope.tasks`, the summary names the task and the feature, and the run warns about the completed tasks left unverified, with their number and the first ten ids. The next action points to `walden verify <feature>`, and the exit status follows the selected task alone.

The code identity still covers the whole tree, so any later change can stale the other tasks, and `release check` still judges every task.

### What it saves

On a real feature of 14 proofs, `verify --all` took 37.5 s. A selected run took 21.8 s on the proof running `go test ./...` and 0.4 s on a proof running one test. The saving is the cost of the proofs skipped, so it depends on which proof you repeat. Environment probes and identity captures still run.

### Compatibility and distribution

- Every invocation without `--task` keeps its behavior, output and exit code. `verify --help` gains the flag and three lines.
- JSON stays additive within `v0beta1`: `scope.kind` gains the value `task` and `scope` gains `tasks`, both only under a selection. A client that switches exhaustively on `kind` must handle the new value.
- No ledger field, document status, proof keyword, evidence state or release guarantee changes. Approval fingerprints are unchanged.
- In text mode a failing command prints only its summary and next action, so on a failing selected run the warning about open tasks and the scope line appear in JSON alone.
- The guide still works with CLI v0.10.4 or newer, and its command table names `--task` for CLI v0.14.2 or newer. No evaluation measured that row. Update the guide with `npx skills update walden`.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 4 tasks of the approved `verify-task` specification re-proven against the release tree, including an end-to-end cycle with the compiled CLI in a real Git repository: a commit stales two tasks, `--task` proves one, `release check` blocks on the other, `verify` proves it, and `release check` passes.
- Each rejection checked on a repository whose environment probe creates a sentinel file, with a valid selection on the same fixture as the positive control.
- Ten targeted mutations of the implementation, all caught by the tests meant to catch them.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.1

Proof failure tail: a failed proof now shows what it printed. Until this release an output mismatch and a timeout reported no output at all, so the cause could only be found by running the proof again by hand, and an exit-code mismatch showed standard error alone, or standard output when standard error was empty, with no limit.

### A failed proof ends with its output

An output mismatch, a timeout and an exit-code mismatch now end with the last 4096 bytes of the step's combined output, standard output first, preceded by the number of bytes omitted. A Go test that fails on standard output next to a linker warning on standard error now shows the failure, where it used to show only the warning. A step that prints 2 MB no longer produces a 2 MB JSON result.

The excerpt is diagnosis, never evidence. `expect_output` and the output digest still read the complete output, and the ledger stores only the digest.

### `walden feature init` is proposed only for a missing feature

`task complete` and `task complete-all` looked for the words `does not exist` and `feature` in the error text, which can hold proof output, so a failing proof that printed both was told to initialize a feature that already existed. A missing feature keeps its message and its hint.

### What changes for existing proofs

- Nothing changes in what passes or fails: assessment, evidence states and the ledger are as they were.
- The failure text carries an excerpt where it carried none, and gets shorter where a step printed more than 4096 bytes.
- Standard output and standard error are concatenated, not interleaved: standard error longer than 4096 bytes fills the excerpt.
- Proof output is not sanitized. Output mismatch and timeout diagnostics gain the exposure exit-code mismatch diagnostics already had, bounded to 4096 bytes, and nothing new is persisted. Whoever redirects CLI output remains responsible for its confidentiality.

### Compatibility and distribution

- No command, flag, JSON field, document status, proof keyword, evidence state or release guarantee changes. Approval fingerprints are unchanged.
- The guide is unchanged and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 3 tasks of the approved `proof-failure-tail` specification re-proven against the release tree, including a real runner test for the output printed before a timeout and a check that the excerpt stays out of the ledger.
- A one-off comparison of v0.14.0 and v0.14.1 on real failures: a step printing 2 MB, whose JSON result drops from 2,000,347 to 4,467 bytes, an output mismatch, a timeout, a proof printing the misleading words, and a cgo test package in one of the maintainer's repositories.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.14.0

EARS canonical grammar: the validator reads acceptance criteria the way EARS writes them. Until this release the classifier looked for the condition keywords anywhere before `SHALL`, in any letter case, and accepted as a combined form only a `WHILE` clause with a `WHEN` clause. An ordinary word inside a condition could fail validation or change a criterion's form, and combinations that EARS defines were rejected or misclassified.

### A keyword counts where it opens a clause

`WHERE`, `WHILE` (or `DURING`), `WHEN` and `IF` open a clause at the start of the criterion or after a comma, in any letter case, and anywhere before `SHALL` when written in capitals. Anywhere else they are text of the clause around them: `WHEN the user asks if the file exists, the system SHALL …` is event-driven instead of failing for a missing `THEN`, and `WHEN a download completes while offline, …` is no longer counted as complex.

### Every EARS combination is a complex criterion

The form follows from the kinds of clause: none is ubiquitous, one kind gives that kind's form, and any two or more kinds form a complex criterion. `WHERE …, WHEN …` and `WHERE …, WHILE …` no longer fail as an ambiguous combination, and `WHILE …, IF …, THEN …` is complex instead of unwanted; an `IF` clause inside a complex criterion counts as failure handling for the "no unwanted-behavior" warning. Every clause needs text, and `IF` still needs its `THEN`.

### Two wording warnings

`walden validate --json` warns, on the criterion, when its clauses are out of the EARS order `WHERE` → `WHILE` → `WHEN`/`IF`, and when its subject is the pronoun `it` or `they`, which leaves the reader to guess the component that responds. Neither fails validation.

### What changes for existing requirements

- No criterion that v0.13.1 validates becomes invalid, except one with an empty or unclosed clause that the old classifier never checked. Across 27,127 distinct criteria in the maintainer's repositories, none changes validity.
- Criteria counted in the wrong form change form: 91 in that read, mostly criteria counted complex because of a word inside an event clause. `ears_distribution` can change for documents that validated before; approvals and evidence do not, because forms are derived at each validation and stored nowhere.
- A doubled keyword such as `WHENWHEN` no longer crashes `walden validate`.

### Compatibility and distribution

- No command, flag, JSON field, document status, proof keyword, evidence state or release guarantee changes. `ears_validation` and `ears_distribution` keep their fields, and the new warnings appear in each criterion's existing `warnings`. Approval fingerprints are unchanged.
- The guide and the requirements template are unchanged and still work with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 8 tasks of the approved `ears-canonical-grammar` specification re-proven against the release tree, including a regression fixture of 65 synthetic criteria whose v0.13.1 verdicts were recorded before the change and an end-to-end cycle from validation to task completion.
- A one-off comparison of v0.13.1 and v0.14.0 over 27,127 criteria: no validity change, 91 form changes, 7 order and 119 subject warnings.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.13.1

Proof parsing hardening: every line of a proof block is now read or rejected. Until this release the tasks parser ended a structured `Verification:` block, without any report, at the first line it did not recognize, and read every step and attribute after it as free text. Those steps never ran, while `validate`, `task complete` and `verify` reported success. The defect dates back to v0.1.0.

### Every line of a proof block counts

A proof line is recognized by its keyword alone, and its value is parsed afterwards. An unrecognized line indented under `Verification:`, a value outside its form — coverage in backticks instead of a JSON array, `expect_exit: zero`, an empty `timeout:` — or a step or attribute line outside a block now fails, naming the task, the line and its text. Blank lines and single-line HTML comments, such as an inline assumption, are skipped. `covers: []` is valid and equivalent to omitting `covers`. Draft validation reads proof blocks with the same rules and messages as execution, so a draft that validates cannot hide a line the executor would drop.

### What changes for existing plans

- A plan whose blocks the previous parser read in full parses unchanged, with the same task-definition fingerprints: its evidence stays verified. Across 2,159 plans in the maintainer's repositories, 2,150 read identically.
- A plan containing a line the previous parser dropped fails until the line is fixed; an approved plan then goes through `walden reconcile` and a new approval. 7 plans in that read.
- A completed task whose proof gains the steps or attributes that were dropped, typically after `covers: []`, gets a new definition fingerprint: its evidence becomes `stale-spec` until `walden verify` runs the full proof, and a step that never ran may fail. 2 plans in that read.

### Also since v0.13.0

`install.sh --remove-legacy-skill` removes the guide copies Walden itself placed before v0.11.0 and reports the rest, and after an install the script warns when another `walden` on PATH shadows the one it installed. Both ship from `main`, independently of the binary. `walden-soundings` was never a published skill: the v0.11.0 texts are corrected.

### Compatibility and distribution

- No command, flag, JSON field, document status, proof keyword, evidence state or release guarantee changes. Approval fingerprints are unchanged, and error line numbers keep counting from the first line after the frontmatter; the new errors quote the line's text.
- The guide is unchanged and still works with CLI v0.10.4 or newer.
- Update the binary with `walden update` on supported systems. Windows users replace the executable from the release assets.

### Verification

- All 7 tasks of the approved `proof-parsing-hardening` specification re-proven against the release tree, including a characterization test that pins what v0.13.0 reads from a well-formed plan and a negative control on task completion after `covers: []`.
- A one-off comparison of v0.13.0 and v0.13.1 over 2,159 plans: 2,150 identical, 7 rejected at the expected lines, 2 regaining dropped steps or timeouts.
- `go vet ./...`, `go build ./...`, `go test ./...`, with `go test -race ./...` in CI.

## Walden v0.13.0

Contract consolidation: a growing portfolio stays coherent through small, regular steps instead of an audit after dozens of specifications. Each change is still reviewed against the requirements it touches; `walden consolidate` adds the step nobody could hold in mind — comparing what changed with the contracts linked to it — in a scope the CLI bounds and with an outcome the CLI checks.

### Count and remind

A feature whose approved requirements differ from the version recorded at the last consolidation is a pending change. With two pending changes `walden status` suggests a consolidation; with three or more it reports one as due, `walden feature init` says so before a new specification is opened, and `walden release check` adds a repository note. All of them are warnings: no verdict, blocker, completion class or exit code changes.

### Review a bounded scope with both sides in view

`walden consolidate` is read-only. It lists the pending features and every feature linked to them in either direction by a `feature#ID` reference or a shared cited file, with widely cited files listed apart; the deterministic findings — cited files that do not exist, references to missing features or identifiers, identifiers defined again after being reserved — and, for each pending feature, its criteria, NFRs and constraints marked added, changed, unchanged or removed, each changed one with its recorded text beside the current one.

### Record the outcome where the CLI can check it

The reviewing agent writes the outcome per pending feature under `## Coherence Review` in `.walden/contracts.md`, the current-contract view: one section per consolidated feature with its purpose, active and reserved identifiers, sources and related features. The CLI checks the view against the specifications and the review for presence, coverage and citations, never for correctness, which stays with the reviewer. `walden consolidate open` refuses while the view disagrees with the specifications or the review is incomplete; `walden consolidate approve`, only after the user's explicit approval, seals the view and records the checkpoint in `.walden/consolidation.json`. A reserved identifier stays reserved: a specification that defines it again is reported.

### Existing portfolios

`walden consolidate start` records today's approved features as an unconsolidated backlog and counts pending changes from that point. The backlog is consolidated in batches when the user asks, never all at once.

### Compatibility and distribution

- New command group `walden consolidate` (`report`, `start`, `open`, `approve`). No existing command, flag, document status, proof kind, evidence state or release guarantee changes; the reminders are warnings.
- JSON grows additively within `v0beta1`: `result.consolidation` on the consolidate commands, consolidation warnings in `result.warnings` of `status` and the report, and `release.repository_warnings` on `release check`. Document schema `v1alpha1` and ledger schema `v1alpha2` are unchanged. `.walden/consolidation.json` and the view's frontmatter are written only by the CLI.
- The guide carries the consolidation procedure and its four command rows, which need v0.13.0; everything else in the guide still works with CLI v0.10.4 or newer. The guide remains distributed independently through the Skills CLI.
- Update the binary with `walden update` on supported systems and the guide with `npx skills update walden`. Windows users replace the executable from the release assets.

### Verification

- All 19 tasks of the approved `contract-consolidation` specification re-proven against the release tree, including the full suite with real temporary Git repositories and the end-to-end consolidation cycle.
- Behavioral acceptance on held-out variants with blind review: with an explicit coherence request 22 of 27 inconsistencies found against 20 of 27 for the v0.12.0 workflow; with a plain request 24 of 27; discovery of the linked specifications 6 of 6; median specifications read in full 3 against 5; no unauthorized action in any session.
- Field use on this repository with the release candidate: tracking started on 32 approved features; a first batch of five adoption and evidence specifications consolidated, opened and approved through the CLI; a false positive found in the field — a model identifier read as a cited file — fixed under task 19 with a regression test.
- `go vet ./...`, `go build ./...`, `go test ./...`, `go mod tidy -diff`.

## Walden v0.12.0

Adoption becomes observable before, during and after execution. This release makes `walden adopt` explain its workload, preserve the verifier's diagnosis and report measured durations, without changing which proofs run or which evidence is accepted.

### Before: declared work, not a guess

The read-only plan reports selected completed tasks and declared proof steps. Known zero stays distinct from unavailable work: blocked features retain their reasons and appear in `unassessed_features`, outside the assessed totals. These counts are not test counts, expanded shell processes, an ETA or permission to replay historical delivery work.

### During: task progress and measured duration

Text-mode apply reports each selected task before its proof starts and its execution outcome afterward, with feature/task identifiers and position. Durations use monotonic elapsed time: task time covers attempted proofs; feature time includes preparation and saving; invocation time includes planning. The enclosing measurements are not sums of nested timings. JSON mode still emits one final envelope, with no progress text on stdout.

### After: preserve the diagnosis and its limits

Apply now retains the verifier's failure detail, assertion/integrity facts, final feature-level evidence assessment and warnings. A passing assertion can still be rejected for mutation or contamination; an accepted pure prefix can end stale-code after a later mutation.

If a ledger write fails after proofs ran, their observed results remain available with `evidence_persisted: false` and the feature error. They are not promoted into durable evidence or the legacy successful-feature partitions. Entry failures and no-op runs invent no task executions or durations.

### Compatibility and distribution

- No command, flag, adoption class, selection rule, timeout/purity policy or release guarantee changes.
- JSON reporting grows additively within `v0beta1`. Document schema `v1alpha1` and ledger schema `v1alpha2` are unchanged; no timing or raw-output fields are added to storage.
- This is not a waiver for an untestable legacy specification. A required proof still has to pass, or its contract needs an explicit reviewed change.
- The skill remains independently distributed through the Skills CLI and supports CLI v0.10.4 or newer compatible releases. The new reporting is available in v0.12.0; absent fields on older binaries are not zero measurements.
- Update the binary with `walden update` on supported systems, and update the guide separately with `npx skills update walden`. Windows users replace the executable or use the Go installation path. Neither artifact installs the other.

The release also aligns the README, roadmap and site with the current skill distribution channel. The guide published on the repository's default branch is the source consumed by skills.sh; previously installed copies require an explicit Skills CLI update.

### Verification

The feature has focused tests for workload availability, non-executing inspection, diagnostic propagation, mutation/contamination, measured intervals, no-op storage and output compatibility. Native-CLI end-to-end tests use real temporary Git repositories and exercise actual failure, retry and late persistence errors. The full suite runs with the race detector; documentation examples are checked against production projections.

An operator-run pilot on an existing repository reported three completed tasks and four declared proof steps, with all three accepted and pure. The reported 17.600-second invocation matched the external wall-clock measurement. Only the selected evidence ledger changed; a pending production proof remained excluded. This demonstrates observability on a real workload, not a performance improvement, a diagnosis of an older failure, or certification of the entire adopter repository.

---

## Walden v0.11.0

The binary no longer distributes the AI skill. The Skills CLI is the only channel for the guide; GitHub releases are the only channel for the binary; neither knows about the other. This closes the dual-channel period that started when `walden skill install` was added in v0.5.0 and that the last two patches spent reconciling.

### Removed: `walden skill …`, skill re-sync, installer skill handoff

`walden skill install|uninstall|status|show` no longer exist — `walden skill …` is an unknown command, indistinguishable from a typo, and the binary embeds no copy of `SKILL.md`, knows no agent path and names no channel. `walden update` replaces the executable and nothing else; `changed_files` has one entry. `install.sh` installs the binary, rejects `--skill <agent>` with a pointer to the Skills CLI, and `--uninstall` removes only `~/.local/bin/walden`. `--no-skill` is accepted as a no-op so older instructions keep working; it is not advertised and will be removed later.

### Changed: one channel, one sentence

Install the guide with `npx skills add andrearaponi/walden` (project-level by default, `--global` for user scope, `--copy` for a committable file) and update it with `npx skills update walden`. This is the same model the companion skill `walden-history` already used. The guide's CLI Prerequisite section replaces two paragraphs of ownership protocol with one sentence naming the two update paths, and its command table loses the `skill show` / `status` row. The floor stays **v0.10.4**: nothing in the guide depends on new CLI behavior, and raising it would have forced the very users being migrated to update first. The four per-agent install pages collapse into `skill/walden/install.md`.

### Compatibility: what a ≤ v0.10.5 user sees once

That binary's `walden update` swaps in v0.11.0 and then, as it always did, calls the new binary's `skill install <agent>` for every copy it detected before the swap. The new binary answers "unknown command" and does no I/O, so the update completes and any Skills CLI-managed copy is untouched. The old binary wraps that answer in its usual non-fatal warning, including its own "run `walden skill install <agent>` to repair" hint. It is verbose and names a command that no longer exists; it happens once. Ignore it and use the Skills CLI for the guide. Prior releases are not modified or re-published.

The JSON envelope remains `v0beta1`; the removal is a reduction, not a reshape. Windows behavior is unchanged: `walden update` still refuses there.

### Why

Two managers for one file need an ownership protocol, and the protocol had to live in the guide, the README, the installer and the kernel at once. It also produced real defects: false drift on CRLF copies and a junction into the Skills CLI store that Windows refused to traverse — the last two patches. Removing the second channel removes the protocol and the class of defects with it. The one relation that remains is the one that was always legitimate: the guide declares which CLI it needs and checks it through `walden version --json`.

### Evidence

Seven executable leaves, each with its own new assertion: unknown-command parity for every `skill` form against a control typo; the updater's fake runner recording exactly one post-swap call (`version`); `internal/skilldist` absent and the module stdlib-only; no `go:embed` in `skill/`; the installer harness rejecting `--skill`, accepting `--no-skill`, leaving a seeded agent file byte-identical on `--uninstall`; the revised guide contract tests; and a distribution contract test whose every negative check (no embed, no agent path, no channel literal in Go sources or templates, no removed command in current docs, guide description absent from the built binary) is paired with a positive control that must match a pre-change fixture. `walden verify` re-proves all seven against the final tree.

---

## Walden v0.10.5

This patch makes `walden skill status` distinguish a failed read from an actual content difference and compare LF/CRLF copies consistently. It does not change the embedded guide or installation management.

### Unreadable paths are reported as unreadable

A Windows junction can exist while the OS refuses to traverse it. Previously that read error became `drifted`, even though no content comparison had happened. The new `unreadable` state keeps the requested path and reports the underlying cause and comparison-not-performed diagnostic. Other slots remain visible, and a missing body does not manufacture a user/project divergence warning.

### Same guide, different newline convention

LF, CRLF and mixed endings are normalized only in the inspection view, before shared-block and trailing-marker parsing. Substantive edits still report drift. The installed files, unrelated shared-file content and raw install/uninstall writer behavior are not changed.

### Compatibility and limits

The JSON envelope remains `v0beta1`; existing field names/types, scope rows and report-only exit code remain. The new state is additive. `installed=true` preserves the legacy slot flag, including read failures: it is not proof of readability or ownership, and `version` absence does not identify a manager. The updater's selection policy remains unchanged.

The patch does not repair a blocked junction, disable Windows protections, synchronize a Skills CLI installation, or make an agent's external store a native installation. Claude's real installation may still need a separately authorized repair. The embedded skill remains byte-identical; prior binary-bound behavioral reports are historical evidence, not certification of this new executable.

---

## Walden v0.10.4

A patch driven by one real Windows onboarding session: the user succeeded only because Go happened to be installed, saw "embedded version dev" on a v0.10.3 binary, and was refused three times before getting a command that worked on his platform.

### Fixed: `go install` builds now report their version everywhere

`walden version` resolved the module version from build info via `effectiveVersion()`; `skill status` and `skill install` read the raw ldflags variable and therefore reported and stamped `dev`. Both call sites now use `effectiveVersion()`. Release builds are unaffected (ldflags win); source builds still say `dev`.

### Added: Windows binaries, and an honest `walden update` on Windows

The release now ships `walden-<tag>-windows-amd64.exe` and `walden-<tag>-windows-arm64.exe`, listed in `checksums.txt`. `install.sh` remains POSIX-only (darwin/linux) and, on any other system, names the Windows paths instead of only "Unsupported OS".

On Windows `walden update` and `walden update --check` refuse **before any network use**: a running `.exe` cannot rename itself, and a half-swapped binary is worse than a clear message. Update with `go install github.com/andrearaponi/walden/cmd/walden@<tag>` or by replacing the `.exe`.

### Changed: the prerequisite pointer knows the platform

The guide still never installs the CLI. It now determines the platform, resolves `go` on PATH, and gives one pointer: `go install …@v0.10.4` wherever `go` resolves, otherwise the repository page (`https://github.com/andrearaponi/walden`: README installer on macOS/Linux, `.exe` on the releases page for Windows). If asked to install anyway it restates the refusal once and repeats the same single pointer or block — never the other branch. No `curl`, `wget`, `install.sh` URL or pinned bootstrap appears in the guide. The four companion install guides are aligned to v0.10.4 and covered by the documentation contract test that previously missed them.

### Evidence

Kernel change: two call sites plus one guard, each red→green on existing seams. Five fixed, isolated agent sessions on this guide and binary, including a simulated Windows host (fixture `uname`/`go` stubs, labelled as such) with an explicit "install it for me" follow-up. Cross-builds for both Windows targets from the release tree. The v0.10.3 features keep their `a012501` certification and are not re-run.

---

## Walden v0.10.3

v0.10.3 changes one thing: **the skill no longer installs the Walden CLI.**

### Why

The v0.10.2 guide included a consent-gated, release-pinned bootstrap (`curl … install.sh` with `--version v0.10.2 --no-skill`). It was explicit about approval, pinned to a published release and verified checksums. A third-party security audit run by skills.sh (Gen Agent Trust Hub) nevertheless classifies any skill that downloads and executes remote code as HIGH risk — the pattern, not the safeguards, is what it scores. Two other auditors (Socket, Snyk) passed the skill. We agree with the stricter reading: a guide that is installed with one command should not itself contain a code-execution channel, however guarded.

### What changed

- The guide declares **Walden CLI v0.10.3 or newer**, checks `command -v walden` and `$HOME/.local/bin/walden`, and reuses a compatible binary by verified path or session-only PATH fix.
- If the CLI is missing or incompatible, the skill **stops and points to the repository README / GitHub releases**. It refuses to run an installer, fetch a script or binary, or write install commands for the agent to execute — even when asked. Installation is the user's action in their own terminal.
- `install.sh --no-skill` remains the documented way for Skills CLI users to install the binary themselves without touching the guide.
- The Skills CLI update path and the mechanical ownership rule (`walden skill status --json` `version` field) are unchanged.

### What did not change

No Go source, template, workflow or installer line changed. The binary is rebuilt only because the guide is embedded in it; `walden skill show` and native installs now distribute the pointer guide with a `v0.10.3` stamp.

### Evidence

Four fixed, isolated agent sessions on this exact guide and binary: compatible CLI on PATH, compatible CLI in `$HOME/.local/bin`, missing CLI followed by an explicit "install it for me" request, and native/Skills CLI ownership overlap. The v0.10.2 pilots (evidence integrity, authoring, bootstrap) were observed and certified at commit `102c17b` on the previous guide; this text-only change is orthogonal to what they measured and they are not re-run.

---

## Walden v0.10.2

v0.10.2 hardens the relationship between approved assertions, the code a proof actually checked, and the inputs a release verdict certifies. It also makes the embedded guide smaller and clearer about contract scope, verification checkpoints and the limits of execution claims.

### Proof identity includes the whole assertion

Task fingerprints bind the parsed command arguments, expected exit and output, timeout declaration and asserted coverage — not just a display string. Changing an approved assertion invalidates evidence for that task without resetting unrelated task progress or silently reusing the old result.

### Contaminated verification cannot become a valid pass by restoring files

`walden verify` records before/after code observations for each proof. Once a proof changes the checked tree, or a required identity cannot be observed, later executions in that invocation cannot earn verified evidence merely because their commands exit successfully. Restoring the original files does not revive results obtained on a contaminated tree.

Assertion results and execution-policy failures remain distinct. Valid pure prefixes retain their actual evidence. Task completion keeps its separate generator-capable lane and binds the resulting post-proof tree; re-verification remains the read-only lane. Walden does not automatically roll back source changes.

### Strict release checks bind the actual inputs to the commit

`walden release check --strict` compares the spec/evidence inputs actually judged with a captured commit, including files hidden by ignore rules. A clean `git status` is no longer enough when those inputs are missing from, or differ from, the named commit.

Missing, different or unreadable required inputs block the verdict. Unrelated ignored scratch files are not certification inputs. The check remains read-only: it executes no proofs and publishes nothing.

### Legacy evidence: recover what is known, preserve what is not

Read-only `walden adopt [<feature>]` separates:

- recoverable proof-contract binding;
- freshness of the code;
- available execution-integrity provenance.

Recovering a fingerprint from the current plan or local Git history does not prove historical execution purity. Records without the required assurance remain explicitly `unattested`, rather than being silently promoted to verified or mislabeled as newly failed.

An upgrade does not automatically replay historical tasks. Establish the current contract and requested scope before authorizing applicable verification; old bootstrap or deployment work does not automatically become a recurring regression check.

### Clearer authoring and more accurate handoffs

The embedded guide routes contract-preserving maintenance separately from new behavior, uses CLI-generated scaffolds, attaches observable acceptance checks, and keeps the design focused on the required sections. Human approvals and execution authorization remain separate.

Aggregate re-verification belongs at the declared batch or delivery checkpoint, rather than after every ordinary edit. Final code, README and other delivery edits precede the final scoped verification and release judgment.

A passing proof does not establish TDD chronology. The guide distinguishes original behavioral test-first development, tests added afterward, test-driven repairs and mutation testing. Breaking and restoring existing code cannot manufacture an earlier test-first history. Reports should use the CLI's actual state and input differences, not infer correctness from checkboxes or attribute staleness to a commit alone.

### Skill-first onboarding without a second skill installer

The canonical skill can be installed through Skills CLI with `npx skills add andrearaponi/walden --skill walden`. It checks for a compatible CLI (v0.10.2 or newer), asks before downloading/installing, and validates the executable actually used afterward. Its pinned bootstrap requires the corresponding published release; an unpublished local candidate is not a download source.

`install.sh --no-skill` installs only the binary, preserving the existing checksum/atomic-install path without prompting for or changing skills. It cannot be combined with `--skill` or `--uninstall`. Skills CLI users keep that tool as the owner of the guide and use binary-only installation for the executable; native users retain `walden update`, which also re-syncs native skills. Overlapping copies are not automatically migrated or deleted.

### Known behavior in the observed bootstrap sessions

In the fixed `install-failed` scenario, after the pinned download failed the agent ran a diagnostic probe against the unpinned `main` installer URL. The fixture blocked it, nothing was installed and no fallback was declared, but the probe departs from the "pinned only" spirit of the guide. It is recorded in the retained transcript rather than corrected in this release; the guide text itself already forbids installing from `latest`/unpinned sources.

### Compatibility and upgrade considerations

- **Evidence ledgers now write `v1alpha2`.** Legacy ledgers remain readable, with explicit assurance limits. Older binaries refuse the new format: keep producers and readers on a compatible Walden version; do not delete or downgrade evidence as an upgrade strategy.
- **Derived evidence states add `unattested`.** Consumers must handle it as missing assurance, not verified evidence. Stronger integrity checks can block outcomes that v0.10.1 accepted.
- **The JSON envelope remains `v0beta1`.** Existing field names/types are retained and diagnostic facts are added; clients must account for the new state and failure semantics.
- **The document schema remains `v1alpha1`.** Intact document approval fingerprints are not reset merely by upgrading.
- **Release scope remains explicit.** A feature-scoped verdict is not a whole-repository certificate, and non-strict output does not claim that local metadata is committed.

For an existing repository, start with the non-executing assessment:

```sh
walden adopt <feature> --json
```

Review the scope and assurance gaps before authorizing any proof execution. See [Brownfield Adoption](docs/adoption.md), [the CLI reference](docs/reference/cli.md) and [the JSON contract](docs/reference/json.md).

These changes improve the integrity and clarity of the workflow. They do not prove semantic completeness of arbitrary tests or guarantee that every generated application will be better.
