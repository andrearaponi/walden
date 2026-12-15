# CLI Reference

Every command, with behavior, flags, and exit codes. Global conventions first:

- **`--json`** on any command emits the [versioned envelope](json.md) instead of text — same facts, same exit code.
- **Exit codes** are the contract: `0` means the command's claim holds (valid, releasable, all proofs passed); `1` means blockers, failures, or a refused invocation — always with the remedy named. A successful diagnostic read (such as `evidence status`) exits `0` regardless of derived states; malformed inputs and refused reads still exit `1`.
- **Refusals over surprises**: unknown flags, missing required values, and invalid combinations are rejected with the fix named, on every command uniformly. Each command supports `--help`.
- Commands run against the current working directory's repository.

## Setup

### `walden version [--json]`

Prints CLI version, JSON contract version (`v0beta1`), and supported document schema (`v1alpha1`).

### `walden update [--check] [--version <tag>] [--json]`

Self-updates the binary from GitHub releases with checksum verification and rollback on failure. It changes one file: the executable. `--check` reports availability without applying; `--version` pins a specific tag (strict `vX.Y.Z` tags only).

The AI skill is not part of this flow: it is distributed and updated through the Skills CLI (`npx skills update walden`). The current guide requires v0.10.4 or a newer compatible CLI and available matching release assets.

Release assets are named `walden-<tag>-<os>-<arch>` for `darwin`/`linux` × `amd64`/`arm64`, and `walden-<tag>-windows-<arch>.exe` for Windows; `checksums.txt` lists all of them. **On Windows `walden update` refuses before any download**: a running `.exe` cannot replace itself in place. Update with `go install github.com/andrearaponi/walden/cmd/walden@<tag>` or by replacing the `.exe` from the releases page.

### `walden repo init [--json]`

Initializes Walden in the current repository: `.walden/` (`constitution.md`, `lessons.md`, scoped `.gitignore`), a PR template, and the generated CI workflow pinned to this CLI version. Initializes git first if absent.

It is safe to run again, and on a repository that already has some of these files: it creates the files that are missing and keeps the ones that exist. A filled constitution, recorded lessons and your own PR template are never overwritten. The only change it makes to an existing file is the version in the workflow's `go install …/cmd/walden@<version>` step, which it sets to the version of this CLI; the rest of the workflow stays as you left it. A workflow that does not install the CLI that way is kept, with a warning. To regenerate a file from its template, delete it and run the command again.

### `walden feature init <name> [--json]`

Scaffolds `.walden/specs/<kebab-name>/` with the three draft documents. Refuses names that normalize to empty.

## Authoring and gates

### `walden status <feature> [--json]`

Current phase, blockers, and the next action. Read-only.

### `walden validate [<feature>] [--all] [--json]`

Structural validation: frontmatter contract, EARS criteria shape, traceability (task references to criteria and design sections), proof coverage (`covers:`), freshness of the approval chain. Without `--all`, validates up to the current phase; with it, the full spec. With no feature name, validates the whole portfolio. Exit `1` on any finding.

It also fails when the feature's evidence ledger, `.walden/evidence/<feature>.json`, cannot be read: a file that is not JSON, as after a merge that left conflict markers in it, a schema version this CLI does not support, or a ledger that names another feature. The summary names the file and the cause. A missing ledger is not a finding, and the content of a readable ledger is not judged here: stale or failed evidence stays with `evidence status`, `verify` and `release check`.

### `walden review open <feature> --phase <requirements|design|tasks> [--json]`

Opens the review gate: moves the phase document to `in-review`. Refuses out-of-order phases and a document holding unresolved content: an open `[decision: …]` marker or an HTML comment that never closes. The refusal names the document, the body line of each finding and how to clear it; quoting the text in a code span, a fenced block or a proof line of `tasks.md` is one way ([spec format](spec-format.md#unresolved-content)).

### `walden review approve <feature> --phase <phase> [--json]`

Runs full phase validation, then seals the approval: `status: approved`, `approved_at`, and the body's `approved_fingerprint`; downstream documents record the upstream fingerprint as their `source_*_fingerprint` when they are approved in turn. Nothing invalid can be sealed. Refuses a document holding unresolved content, as `review open` does: a document that gained a finding while in review is approved once it is fixed, with no new `review open`.

### `walden reconcile <feature> [--json]`

Repairs a stale chain after upstream edits: resets the modified document and everything downstream to draft, clearing their fingerprints for re-approval. Read-only on fresh chains.

## Execution

### `walden task status <feature> [--json]`

Execution readiness: gate state, blockers, the next runnable task, and evidence warnings when completed tasks are no longer verified.

The next task is the first ordinary unchecked leaf. Only supported transfers can exempt a leaf; completed work restored by a refusal can warn again.

### `walden task start <feature> [task-id] [--json]`

Resolves normalized execution context for a task (the next runnable one when no id is given): requirements referenced, design sections, verification steps.

### `walden task complete <feature> <task-id> [--json]`

Runs the task's proof steps; on pass, records the complete proof fingerprint, chain bindings, post-proof code identity, profile and completion-policy facts, then checks the box. On failure the box stays unchecked and the failing step is named. Every step runs under its declared `timeout:` or the 10-minute default; expiry stops the step and fails the proof. [Running proofs](#running-proofs) says how a step is stopped and when a step that launches Walden is refused.

A proof that passes without running any test adds a warning to the result and keeps the exit code, in this command and in every command that runs proofs: see [Spec File Format § tasks.md](spec-format.md#tasksmd).

### `walden task complete-all <feature> [--json]`

Completes all runnable tasks in order, stopping at the first failing proof while preserving earlier completions. The warnings of the completed tasks stay in the result when a later proof fails.

## Evidence

### `walden evidence status <feature> [--json]`

Derives `verified`, `delivered`, `stale-spec`, `stale-code`, `failed`, `unattested`, `unrecorded`, or `pending`, reporting proof binding, code freshness and execution provenance separately. Profiles are diagnostic and do not gate state. This command executes declared profile probes but does not write evidence; use `adopt <feature>` for a probe-free legacy assessment. Successful inspection exits `0` even for non-verified states; unreadable inputs are errors.

A refused transfer grants no credit. Read the ordinary state and its evidence gaps instead.

The report also explains what it derives. Before the entries it shows what the current code identity is made of: the commit and each uncommitted path, as changed, added or removed, with untracked paths marked. Under a task whose code is stale it names the paths that differ from the tree its proof ran on; under a task whose specification is stale, the approvals that changed and the statements the task names that changed or are no longer defined. A task whose record keeps step durations shows how long that execution took. When a record lacks the facts an explanation needs, or names a commit that is not in the repository, the report says which fact is missing rather than naming a path. Text lists show the first 10 items and the number omitted; `--json` carries them whole. The explanations change no state and no exit status. See the [JSON reference](json.md#explanations-evidence-status---json).

A delivered task is reported with the commit it was attested on, marked `(sealed by adoption)` when adoption wrote the attestation, and is not explained: that the code moved on since a delivery is what the state allows. A delivery task in any other state is marked `(delivery proof)`, or `(delivery proof, awaits adoption)` when it holds a pass that adoption can seal. When it holds a recorded pass that is no attestation, the report says why, in one line: the proof ran on a tree with uncommitted paths, no commit could be read, the record keeps no commit and no paths, or the pass was recorded by a run that did not read the proof as a delivery proof. The line then names what attests the task: a pass of `walden verify` on a tree without uncommitted changes or, for a pass that awaits adoption, `walden adopt`. See [Delivery proofs](../lifecycle.md#delivery-proofs).

### `walden trace <feature> [--markdown] [--json]`

Joins what three files hold: each acceptance criterion of the requirements, the leaf tasks whose `Requirements` line names it, the proof steps whose `covers` lists it, and the evidence state of the leaf task each step belongs to. The criteria come in the order of the document; a non-functional requirement or a constraint follows them when a leaf names it or a step covers it. The state of a leaf is the one `release check` derives, and a step of a leaf that declares a delivery proof is marked `(delivery proof)`.

The report lists three kinds of hole, the criteria that lack a proof first:

- `unnamed`: a criterion that no leaf task names. `walden validate --all` fails on such a plan.
- `uncovered`: a criterion that a leaf names and no proof step covers, with the leaves that name it. They are the criteria `validate --json` lists under `proof_reference_coverage`.
- `not-standing`: a statement covered by a step of a leaf whose state is neither `verified` nor `delivered`, with the leaf, the step and the state.

The summary counts the holes of each kind, so a missing proof is told from a proof that is not standing. After a change to the code every regression proof is `stale-code` until `walden verify` runs again: a trace has no hole of the third kind at delivery, after a verify on the tree it reads. Only effective incoming statement links declared by other approved, fresh specifications (`qualifies`, `supersedes`, `retires`) annotate the targeted statements in text, inside the first cell of the five-column `--markdown` table, and in the additive `links` array in `--json`; statements with an effective incoming `supersedes` or `retires` link are excluded from holes, while `qualifies`-only statements keep their holes unchanged. Features with no incoming links keep byte-identical output.

Three formats. Text by default: the summary, one entry for each statement and the holes. `--markdown` prints a table with one row for each pair of statement and proof step, then the holes, and nothing else: it is made to be pasted into a pull request. `--json` carries every field, with the design references of each leaf as the plan writes them; see the [JSON reference](json.md#trace-trace---json). Text and Markdown show a command of more than 120 characters cut to 120, the last one being `…`; JSON carries it whole. `--markdown` and `--json` cannot be combined.

The trace shows what the plan declares and whether its proofs still stand. It does not judge whether a proof proves its statement, and it is not a gate: a completed report exits `0` with holes, writes nothing in the repository and runs no proof and no environment probe. `walden release check` judges, and `evidence status` explains a state. A feature without a specification, or a document, a plan or a ledger that cannot be read, is an error that names the file and the cause.

### `walden verify [<feature>] [--all] [--check] [--task <id>] [--json]`

Re-executes the proofs of completed tasks against the current tree: those no longer `verified` by default, every eligible one with `--all`, delivery and superseded proofs aside (see below). In a run without a feature name, a step whose command the run already executed for an earlier task takes the result of that execution instead of executing again (see below), and its task is proven again by that result. Fresh evidence replaces each task's record; `--check` reports without persisting anything. A failing proof never aborts a run with a feature name — every selected task is re-proven and failures are collected. Exit `1` if any proof failed; in text mode such a run prints its warnings on stderr.

Re-verification is **pure by contract**: each task records its captured before/after identities. Mutation or a missing required identity creates sticky contamination; later executed tasks cannot earn verified evidence in that invocation, even after source restoration. Assertion and policy outcomes remain distinct. An unavailable initial identity rejects execution, and no source rollback occurs automatically. `--check` prevents ledger writes, not command side effects. Detection is manifest-based boundary sampling, not a sandbox. Normal verify prunes orphaned records only in the selected feature; with a feature name, default selection and `--all` never expand to other features.

Without a feature name the run is the portfolio: every feature under `.walden/specs/` is verified in one run, in name order, each with the selection that a run with its name makes when its turn comes. `--all` and `--check` then apply to every feature, and `--task` needs a feature name. The tree is captured once, before the first proof, and every record the run writes is bound to that one code identity: after a pure run no task it proved is `stale-code`, where in a loop of named runs a proof of one feature can change the tree the next is verified against. Each environment probe runs once for the whole run.

A run without a feature name executes a command once. A later step of another task with the same argv takes the result of that execution, its exit code and its combined output, when the execution ended within the step's own timeout. The step is judged by its own expected exit code and its own `expect_output`, as if it had produced that output: it fails with the failure and warns with the warning that an execution of its own would give, so one execution can pass a step and fail another. Its record holds its own command and expected exit code, the exit code and the output digest of the execution and, in `reused_from`, the feature, the task and the step that executed; it holds no duration. In text mode the step prints a line between the two that frame the proof of its task, as in `verifying ledger-demo (2/3) task 1.1 (1/2): step 1 reused the execution of aaa task 1.1 step 1`, and the summary of a run that reused executions gives their number, as in `; steps: 5 reused`.

Four kinds of step execute anyway: a step that repeats a step of its own task, because the author of a task ordered its steps; a step of a delivery proof, which neither takes an execution nor lends one; a step whose timeout the execution did not end within, which executes under that timeout; and a step identical to one whose execution started a Walden command on the root of the run, such as `walden verify` on another feature or `walden release check`, because that command read what the run was changing. A run with a feature name executes every step, with or without `--task`, and so do `walden task complete` and `walden adopt --apply`.

The run recognizes a Walden command that a step starts through `WALDEN_PROOF_ROOTS`, a variable it hands each step it executes: a JSON list of files in which every Walden command of this release or a later one notes the directory it runs in. Walden sets the variable for what it starts: do not set it by hand. A command of an earlier release is not recognized, nor is one started from a cleared environment, nor a step that reads `.walden/` without Walden, such as a script that reads a ledger. A run that cannot create these files, in the system temporary directory, executes every step and warns `no step reused an execution`, with the cause. A Walden command that cannot note its directory says so on standard error and goes on. The tree is captured before and after every proof, whether its steps execute or reuse, so a result is reused only on the tree the run started from. What a step reads outside the tree and outside `.walden/` is not compared: ignored files such as build outputs, temporary files, services and the clock. A step whose result depends on what an earlier step of its own task left there takes the result of the task that executed its command; a plan whose proofs depend on that proves its features with runs that name them. No result passes from one run to another.

A run without a feature name that becomes contaminated starts no further proof, in the feature where it happened and in the ones after it. Three things contaminate it: a proof that changed the tree, a tree found changed before a proof, and a code identity that could not be captured. The run saves the records of the proofs that ran, names the feature and the task where it became contaminated with the paths that changed, lists the tasks and the features it did not run and leaves their records as they were: a new run is needed. A proof that fails without changing the tree contaminates nothing, and the remaining proofs run, as in a run with a feature name.

Each feature of such a run ends with one of five outcomes. `proven`: every proof the run selected in it ran and was accepted; a proof whose steps reused executions counts as a proof that ran. `nothing-to-verify`: the run selected no task in it, as in a feature whose completed tasks are all verified or whose specification is still being written. `failed`: a proof ran and was not accepted. `blocked`: the feature could not be verified for a cause that is not the result of a proof, such as documents that do not allow execution while its plan holds a completed task; the result gives the cause, and the run goes on to the next feature. `not-run`: the run ended before it had run every proof it selected in the feature. The exit status is `0` when every feature is `proven` or `nothing-to-verify`, also with tasks kept as delivered or left for adoption, and `1` when a feature is `failed`, `blocked` or `not-run`. In text mode a run that exits `1` prints its whole result on stderr.

The ledger of a feature is saved when its proofs have finished, not at the end of the run: an interrupted run keeps the features it finished and records nothing for the feature it was interrupted in. In text mode two lines frame each proof, as in `walden adopt --apply`, and the result gives the measured duration of the run, of each feature whose proofs ran and of each proof. The [JSON reference](json.md#portfolio-verification-verify---json) lists the fields of the result.

`--task <id>` re-proves one completed leaf task, whatever its state unless it is delivered or superseded, under the same purity rules, and leaves every other record as it is, orphaned ones included. It serves a repair, not a release: the code identity still covers the whole tree, the run warns with the completed tasks left unverified, and `release check` still judges every task. `--task` cannot be combined with `--all`. A repeated or empty `--task`, or an id that is not a completed leaf task, is rejected before any environment probe or proof runs. Its exit code follows the selected task alone.

Delivery proofs are treated apart. A delivered task is kept: no run executes its proof, with or without `--all`, and `--task` refuses it before any probe, proof or write, naming the commit it was attested on. It is proven again only after its declaration or its proof changes in the approved plan, or after a statement it names changes. On a tree without uncommitted changes outside `.walden/`, a run without `--task` also proves each completed delivery task that holds neither an attestation nor a pass that awaits adoption, although it may read `verified`: a pass there attests it. A recorded pass that awaits adoption, recorded before the plan declared the delivery, is left for `walden adopt`: only `--task` proves its task again, and replaces the pass. The run names the tasks it kept, with their commits, and those it left for adoption, apart from the tasks it proved and those it skipped as verified.

Superseded tasks are also skipped. Each transfer, including retirement, requires an independent owner: the declarer can reach a live criterion without returning to the target feature (see [statement links](../consolidation.md#declared-statement-links)). When every defined statement a leaf names or covers (at least one) carries an effective incoming `supersedes` or `retires` link from newer approved, fresh specifications, the leaf derives `superseded`: `walden verify` skips it (with or without `--all`) without modifying its ledger, `--task` refuses it before any probe or proof, and `walden adopt` excludes it from `re-prove` and `--apply`.

### `walden adopt [<feature>] [--apply] [--json]`

Brownfield lane. Default is a read-only plan for the named feature or, when omitted, the portfolio: technical class (`backfill` / `re-prove` / `complete` / `blocked`) plus independent binding/freshness/provenance assessments. It executes no proof or environment probe. Recoverable legacy bindings do not supply missing execution attestations; `complete` means nothing to adopt, not a finished product plan.

Only supported supersession or retirement exempts a leaf from ordinary re-proving. A rejected declaration does not by itself trigger replay.

`--apply` explicitly executes the selected scope: seal eligible recorded approvals, then re-prove needed completed work through verify. A present contradictory fingerprint is never resealed automatically. A document approved before fingerprints records the upstream approval time it was reviewed against: a link without a fingerprint whose time differs from the upstream's blocks its feature and is never sealed, and the way out is `walden reconcile <feature>` and a new approval. The plan warns about a link that is already sealed and whose times differ: either its upstream was approved again without a change, or a backfill by v0.10.0 to v0.15.2 joined it without a review. The [adoption guide](../adoption.md#sealed-links-that-record-another-approval) says how to tell them apart and how to clear the warning. Apply resumes by classification and exits `1` for failures, blocked selections or errors, preserving the partition. No inspection or binary upgrade automatically replays historical work. Establish current business applicability before applying; see [Brownfield Adoption](../adoption.md).

`--apply` also seals the recorded pass of a completed delivery task as an attestation, without executing its proof, when the pass was recorded before the plan declared the delivery. The plan names each pass it can seal with the commit that holds the tree the pass ran on, and counts it: a feature with a pass to seal is not `complete`. Four checks run in order, and the first that fails leaves the pass unsealed with its reason. `no-provenance`: the execution provenance of the pass is not supported. `proof-changed`: the recorded proof differs from the approved one in more than the declaration. In both cases apply proves the task again, as any task that is not verified. `statements-unknown`: it cannot be established that the statements the task names read as they did at the pass. `no-commit`: no commit among the last 200 reachable from `HEAD` holds the tree of the pass. In these two cases the pass stays as recorded and no run without `--task` executes its proof: `walden verify <feature> --task <id>` proves the task again. After a declaration on a completed task the order is therefore `walden adopt` first, then `walden verify <feature> --task <id>` for a pass left unsealed. Sealing adds the attestation to the record and changes nothing else in it. A pass left unsealed does not change the exit status.

The plan counts tasks and declared steps, retaining unavailable workloads separately from known zero; these are not test counts or a runtime forecast. Text-mode apply reports task starts/completions and measured durations. Both modes retain proof diagnostics, separate assertion/policy facts and final evidence states. A feature-level error remains separate; `evidence_persisted: false` marks observed results that could not be saved. The legacy verified/failed partitions keep their existing accounting, including exclusion of a feature whose verification could not finish saving.

`elapsed_ms` measures attempted proofs, processed features and the apply operation (including planning), not an ETA; skipped tasks get no invented execution duration. `elapsed_ms` is not written to the ledger, and no logs are captured automatically. A record that apply writes keeps the same facts as any other record: the commit and the paths that differed from it, the statement fingerprints and the duration of each proof step (see the [ledger format](json.md#ledger-format-and-compatibility)). Diagnostics may contain sensitive command output. JSON mode emits one JSON envelope with additive fields and no text progress on stdout, including failure paths. Older compatible CLIs may omit these fields; see the [JSON contract](json.md#adoption-adopt---json).

## Running proofs

`walden task complete`, `walden task complete-all`, `walden verify` and `walden adopt --apply` run proof steps. They and `walden evidence status` run the environment probes of `.walden/environment.md`. What follows holds for the five of them.

### A proof that would run inside itself is refused

A proof step can launch Walden: a proof that runs `walden verify` on another feature stands on the proofs of that feature. Walden hands every proof step and every environment probe it starts the variable `WALDEN_PROOF_CHAIN`, a JSON list of the proofs and probes running at that moment, outermost first, its own last. An entry holds `root`, `feature` and `task` for a proof, or `root` and `probe` for a probe. Walden sets the variable for what it starts: do not set it by hand.

A command reads the chain it starts from before it runs anything, and it is refused in four cases:

- It would run the proof of a task that is in the chain: `walden task complete` and `walden verify --task` on that task; `walden verify` without `--task`, `walden task complete-all` and `walden adopt --apply` on the feature of that task. `walden verify` and `walden adopt --apply` without a feature name address every feature of the root: they are refused under the proof of any task of that root. A step that verifies the feature of its own task is such a command, and so is the third command of a cycle through two features. The answer is the same whatever tasks are completed or verified.
- It runs environment probes, and a probe of the same repository is in the chain.
- The chain holds eight entries, the most Walden nests.
- The variable holds a text that is not a chain.

A refused command starts no process and writes no file. Its error names the task or the probe that is running, or the limit, and then the chain; when the variable holds no chain, the error names the variable and quotes its value. The error is printed on standard error, or with `--json` it is the summary of a result with `ok: false`, and the exit status is `1`. The step that launched the command fails as on any unexpected exit code, and its failure shows the refusal. For a task the remedy is a revision of the plan: remove the step, or narrow it to `walden verify <feature> --task <another task>`. For a probe it is to remove the Walden command from the probe in `.walden/environment.md`.

Nothing else is refused. A proof can verify another feature, another task of its own feature with `--task`, or a repository in another directory whose features and tasks have the same names. `walden evidence status` runs no proof: under a proof it answers as outside. The commands that run neither proofs nor probes, among them `walden status`, `walden validate`, `walden release check`, `walden trace` and `walden adopt` without `--apply`, never read the chain.

The chain travels in the environment. A step that clears its environment before it launches Walden, as `env -i`, `sudo` or a container do, hides it: a recursion through such a step is not seen, and only a limit on the processes of the container or of the host bounds it.

### How a step is stopped

Walden stops a step or a probe at its timeout, and when `SIGINT`, `SIGTERM` or `SIGHUP` reaches Walden while it runs proofs or probes. A stop has two stages: `SIGTERM` to the process group of the step, then `SIGKILL` to that group if something in it is still running after a grace period of four seconds. A Walden command that the step started receives the `SIGTERM`, stops its own step in the same way and then ends. Its grace period is half a second shorter for each command above it, so that it is done before the command above kills it. A stop holds its command for at most ten seconds.

At a timeout the step fails, naming the timeout, and the command treats that failure as any other: `walden verify` goes on to its next proof, and `walden task complete-all` ends at the task that failed. A stop signal is not a failure: no further step or probe starts, the proof that was running is recorded neither as passed nor as failed, and Walden prints no result and ends by the signal, so a shell reports `130`, `143` or `129`. An interrupted `walden verify` leaves the ledger as it was before the run; without a feature name that is the ledger of the feature it was interrupted in, and the features it had finished are saved. An interrupted `walden task complete-all` keeps the tasks it had completed, and an interrupted `walden adopt --apply` the features it had saved. A Walden started with `SIGHUP` or `SIGINT` ignored, as under `nohup` or as a background job of a script, keeps ignoring that signal; `SIGTERM` ends Walden even when it was started with it ignored.

Some things stay outside a stop:

- A process that left the process group of its step: a daemon with a session of its own, a container, a shell job under `set -m`.
- The proof of a Walden that is killed outright, by `SIGKILL` or by the memory killer of the kernel, and the proof of a nested Walden of v0.16.1 or earlier: it keeps running.
- The step of a nested Walden that cannot see the chain, behind a step that cleared its environment: that Walden takes the grace period of an outermost command, and the command above can kill it before it has killed a process that ignores `SIGTERM`.
- `SIGQUIT`: it ends Walden at once and leaves the proof running.
- Windows, where Walden controls no process.

In a container whose process 1 collects no orphans, a stop can leave zombies: a process of the step that outlived its parent runs nothing more, but it keeps its entry in the process table, and counts against a limit on processes, until the container ends. Run such a container with an init as process 1, such as `tini` or the `--init` flag of the container runtime.

## Certification

### `walden release check [<feature>] [--strict] [--allow-pending --reason <text>] [--json]`

One deterministic verdict per feature — `chain`, `validation`, `decisions`, `evidence` criteria — plus the repository-level clean-worktree check. Executes no proofs, writes nothing. Exit `0` iff no blocker.

- Pending leaf tasks **block by default**; `--allow-pending --reason "<text>"` waives them for this verdict, recording reason and task identifiers in the result (completion class `with-waivers`). `--allow-pending` without a non-empty reason, or `--reason` alone, is refused.
- `--strict` binds the exact consumed spec/evidence bytes and presence to one existing commit, even for ignored inputs. An unqualified request also checks the committed feature inventory. Missing, different, unreadable or symlinked inputs block; ignored scratch outside the input set does not.
- Uncommitted changes outside `.walden/` always block, with no bypass. No usable git fails closed. Dirty `.walden/` warns by default (a refreshed ledger legitimately precedes its own commit) and blocks under `--strict`.
- The verdict carries `completion`, `certified_commit`, explicit feature/portfolio scope and guarantee, and committed-input binding status. A named-feature pass is not a repository-wide certificate. Non-strict mode does not claim local metadata is committed; pending waivers never waive unattested evidence or strict input defects.
- A `delivered` task satisfies the `evidence` criterion without being proven again. The verdict lists it with the commit it was attested on, never as `verified`, and a releasable verdict states the number of delivered tasks in its summary. For each feature the verdict also lists the statements that only delivery proofs cover: once those tasks are delivered, nothing proves these statements again. A pending delivery task blocks and is waived as any pending task.
- A `superseded` task (every defined statement it names or covers has an effective incoming `supersedes` or `retires` link from newer approved, fresh specifications) satisfies the `evidence` criterion without blocking or counting as pending, whether completed or unchecked. A releasable verdict states the number of superseded tasks not proven again in its summary, and `--strict` binds the judged `requirements.md` files against `HEAD`, including indirect and rejected declarers. A named verdict does not certify their plans. A hidden committed declaration can block binding. Without support the warning identifies the obligation and ordinary evidence decides the verdict.
- A due contract consolidation adds a note to `release.repository_warnings`; it never blocks and never changes the verdict, blockers, completion class or exit code.

## Consolidation

See [Contract Consolidation](../consolidation.md) for the cycle; `walden consolidate --help` prints it too, and each subcommand's help states its preconditions, refusals and next step. `status` also reports the consolidation state and its warnings; `feature init` repeats a due consolidation as a warning. None of this ever blocks a command.

### `walden consolidate report [--json]`

Also plain `walden consolidate`. Read-only report: tracking state, pending contract changes, backlog, threshold (`none`, `suggested`, `due`), view state, the bounded review scope with link reasons and widely cited files, deterministic findings, the comparisons with deduplicated linked statements (each non-pending, non-hub linked feature listed once), effective declared statement links touching the scope (`Statement links:`), and the defined identifiers of the scoped features. Writes nothing, runs no proofs or probes; exit `0` unless the specs directory is unreadable.

The advisory `no independent owner` identifies a refused transfer. Only effective links appear in the scoped list and annotations.

### `walden consolidate start [--json]`

Starts tracking: records every approved, fresh feature as the unconsolidated backlog and scaffolds `.walden/contracts.md` in draft when absent. Refused when tracking already started.

### `walden consolidate open [--json]`

Moves the view to `in-review`. Refused, naming every problem and changing nothing, while the view disagrees with the specifications or, with changes pending, its coherence review lacks a non-empty entry per pending feature citing a linked statement of its comparison.

### `walden consolidate approve [--json]`

Run only after the user's explicit approval. Requires the view in review, no mismatches, a complete coherence review while changes are pending, and approved, fresh requirements for every covered feature. Seals the view and records the checkpoint in `.walden/consolidation.json`; covered features become consolidated. Re-running it on an unchanged approved view repairs a record left behind by an interrupted write.

## Lessons

### `walden lesson log --feature <name> --phase <phase> --trigger <text> --lesson <text> --guardrail <text> [--json]`

Appends a structured lesson to `.walden/lessons.md`: what happened, what was learned, and the guardrail that prevents the repeat.

