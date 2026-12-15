# Changelog

All notable changes to Walden will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). This project uses semantic versioning. The JSON contract uses `v0beta1` until the CLI stabilizes to v1.0.0.

## [Unreleased]

## [0.21.0] - 2026-12-15

### Fixed

- Reuse one requirements snapshot and ownership index per `release check`, `verify`, `adopt` (including nested `--apply` verification), `task status`, and `task complete-all` invocation instead of rereading the portfolio or rebuilding its index per feature. Adoption updates affected link facts only after a requirements seal is saved successfully, preserving proof selection and strict release input binding without a cross-command cache.
- **Breaking (gate criteria contract)** — `walden release check` could certify a closed cycle of replacements or retirements without a single proof. Transfers now require an independent owner reachable without returning to the target feature; ordinary proofs can become due again. Review the declarations in `walden consolidate` or satisfy the restored obligations.
- **Breaking (gate criteria contract)** — A named `--strict` check can now block despite unchanged selected files: it binds indirect and rejected declarers' requirements and detects hidden committed declarations affecting ownership. Align the judged inputs with the commit and check again.

### Added

- [Portfolio benchmarks](docs/benchmarks.md) for 50 to 500 features, with separate checks for portfolio judgment and proof execution.
- A [migration guide for linked statements](docs/reference/json.md#migrating-linked-statements) and a [clean-checkout release rehearsal](docs/ci.md#rehearse-a-named-release-check-on-a-clean-checkout).

## [0.20.0] - 2026-12-11

### Added

- **Declared statement links (`Qualify`, `Supersede`/`Replace`, `Retire`) understood by `walden consolidate` and `walden trace`.** Approved, fresh `requirements.md` files that declare `Qualify`, `Supersede` (or `Replace`), or `Retire` rows in their `### Impact On Existing Contracts` table now produce deterministic statement links (`qualifies`, `supersedes`, `retires`) without touching older specification files and without effective dates. Draft, in-review, and stale specifications have no effect; self-links and reciprocal `supersedes` conflicts are reported as advisory `statement-link` findings. `walden consolidate` surfaces scoped links under `Statement links:` (and additive `result.consolidation.statement_links` in JSON) and annotates matching lines in `Linked statements:`. `walden trace` attaches incoming links to statements (text, first cell of the five-column `--markdown` table, and additive `links` in JSON) and excludes statements with an incoming `supersedes` or `retires` link from trace holes while keeping `qualifies`-only holes unchanged. Features without incoming links stay byte-identical.
- **Breaking (gate criteria contract): `superseded` tasks are skipped by `walden verify` and `walden adopt` and no longer block `walden release check`.** Any leaf task that names or covers at least one defined statement and whose referenced defined statements all carry an effective incoming `supersedes` or `retires` link from newer approved, fresh specifications now derives evidence state `superseded` at read time (with `superseded_by` in JSON, zero ledger schema change, and older spec files untouched). Leaves with no defined statements, mixed leaves, `qualifies`-only leaves, and links from draft or stale specs remain unchanged. `walden verify` (named and portfolio, with or without `--all` or `--check`) skips `superseded` tasks without running proofs or editing ledgers (reporting them in `Superseded:` and additive `superseded` JSON), `--task` refuses them before any probe or proof, and `walden adopt` excludes them from `re-prove` and `--apply`. `walden release check` accepts `superseded` tasks (whether completed or unchecked) without blocking or counting them as pending, states the count in a releasable summary, and under `--strict` binds every declaring specification's `requirements.md` to `HEAD`. `walden evidence status`, `walden task status`, and `walden trace` report `superseded` consistently with zero extra `git` invocations.
- **The guide documents declared statement links and the `superseded` state.** `skill/walden/SKILL.md` now instructs agents in `Requirements` to declare `Qualify`, `Supersede`/`Replace`, and `Retire` links in `### Impact On Existing Contracts` under `## Introduction`, in `Consolidation` not to propose text-only revisions of older specifications for links already declared in `Statement links:`, and in `Execute And Recover` documents the derived `superseded` evidence state. The guide still supports v0.10.4 or newer compatible releases: update the binary and the guide independently.

## [0.19.0] - 2026-12-09

### Added

- **Pull request evidence and criterion trace recipe in `docs/ci.md`.** A copy-pasteable GitHub Actions workflow publishes `walden release check` verdicts and `walden trace --markdown` tables to `$GITHUB_STEP_SUMMARY` and a single updating PR comment, scoped via `git diff` to features touched under `.walden/specs/` or `.walden/evidence/` so it scales cleanly to repositories with hundreds of specifications. Uses only `walden` and `gh`, handles fork PRs safely, falls back to the job summary above 60 KB, and documents both ephemeral-runner verification and the read-only `--strict` committed-ledger variant.

### Changed

- **Breaking (`consolidate --json` under `v0beta1`): linked statements are deduplicated in the consolidation report.** `walden consolidate` previously repeated the full active statements of every linked feature inside each pending feature's comparison block, in both text and JSON. Each pending feature under `Comparisons:` now lists one compact reference line per linked feature, and a single `Linked statements:` section (and `result.consolidation.linked_statements` in `--json`) lists each non-pending, non-hub linked feature once in lexicographical order. Linked features that are themselves pending are not repeated (their active statements already appear in `comparisons[]`), and `comparisons[].linked[]` keeps `{feature, hub_only, links}` without `comparisons[].linked[].statements`. `## Coherence Review` validation (`consolidate open` and `consolidate approve`) accepts the exact same active linked citations as before, across both `linked_statements` and pending features in `comparisons[]`.

## [0.18.0] - 2026-12-08

### Added

- **A run without a feature name executes a repeated command once.** The run executed every proof it selected, so a command that several tasks or features repeat ran once for each of them. It now executes a command once: a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout, and is judged by its own expected exit code and output, so one execution can pass a step and fail another. Four kinds of step execute anyway: a step that repeats one of its own task, a step of a delivery proof, a step whose timeout the execution did not end within, and a step identical to one whose execution started a Walden command on the root of the run. The record of a step that reused an execution names the step that executed in `reused_from` and holds no duration; the ledger keeps its schema version, and an earlier CLI that rewrites it drops the name. In text mode each reuse prints a line and the summary gives their number; with `--json` the result holds `verification.reused_steps`, and each task entry lists the steps that reused an execution in `reused[]`. A run with a feature name executes every step, and so do `walden task complete` and `walden adopt --apply`: their behavior, output and records are unchanged. The tree is still captured before and after every proof. What a step reads outside the tree and outside `.walden/`, such as build outputs, temporary files and services, is not compared: a plan whose proofs depend on it proves its features with runs that name them.

### Fixed

- **The body of a GitHub release holds the notes of its own version.** The release workflow published the whole `RELEASE_NOTES.md` as the body of every release. From v0.17.0 the file is longer than the 125,000 characters GitHub keeps there, and the body of v0.17.0 was cut in the middle of a word. The workflow now publishes the section of `RELEASE_NOTES.md` headed by the tag, and stops before publishing when no section has that heading or the section is longer than the limit.

## [0.17.0] - 2026-12-07

### Added

- **`walden verify` without a feature name verifies every feature in one run.** The command took one feature per run, so proving a portfolio again was a loop of runs. Each run captured the tree it found: a proof of one feature could change what the next was verified against, and nothing that happened between two runs was seen. Without a feature name the run now goes through every feature under `.walden/specs/` in name order, with the selection a named run makes for each when its turn comes, and binds every record it writes to one code identity, captured before the first proof. A run that becomes contaminated, by a proof that changed the tree, by a tree found changed before a proof or by a code identity that could not be captured, starts no further proof: it saves the records of the proofs that ran, lists the tasks and the features it did not run, leaves their records as they were and exits `1`. Each feature ends as `proven`, `failed`, `nothing-to-verify`, `blocked` or `not-run`, under `result.verification` with `--json`, and the run reports its duration, the one of each feature whose proofs ran and the one of each proof. Each ledger is saved when its feature has finished, so an interrupted run keeps the features it finished. `--all` and `--check` apply to every feature, and `--task` needs a feature name. The run executes every proof it selects, so the proofs take the time they took before: what one run saves is the probes and the process starts that the loop repeated for each feature. A run with a feature name is unchanged, apart from the error for more than one name, which now reads `verify takes at most one feature name`.
- **The guide lists the portfolio run.** Its command table names `walden verify` with no feature for CLI v0.17.0 or newer: a checkpoint on the whole portfolio, after a merge or before a release. A run that becomes contaminated starts no further proof, and work on one feature keeps to `walden verify <feature>`. The guide still supports v0.10.4 or newer compatible releases: update the binary and the guide independently.

## [0.16.3] - 2026-12-05

### Fixed

- **0.16.2 is published as 0.16.3.** The tag `v0.16.2` exists, and no release and no binary of it do: its release workflow stopped at a test, before it built anything. In a checkout that stands on a release tag Go stamps a binary built from source with the tag, and Walden reports the stamp as its version. An end-to-end test built the CLI that way and compared what it reported with records that its own process had written as a source build, so on the tag the version showed as a difference. The tests now build the CLI without the stamp of the checkout. Only tests change: 0.16.3 runs the code of 0.16.2, whose entry follows.

## [0.16.2] - 2026-12-05

Tagged and not published: 0.16.3 publishes what follows.

### Changed

- **The shipped example proves each criterion on its own, and the README shows its trace.** The plan of `examples/todo-app-demo` has one proof step for each acceptance criterion, and each step names the criterion it covers: `walden trace todo-app` reads complete once the tasks are done, where it used to list six criteria without a proof. The wrapper `scripts/verify.sh` is gone, and each step runs one test of `tests/test_todo.sh` by name. The guide of the example leads from a clone to that trace, through a typo that breaks one command, and back. Under its opening paragraph the README shows the trace after the typo, and a test fails when the page or the guide shows what `walden trace` does not print.

### Fixed

- **Breaking (proof execution contract): a command that would run a proof already running above it is refused.** A proof step can launch Walden, and nothing told a Walden command that a proof had started it. A plan whose step verifies the feature of its own task passed while that task was being completed, because the nested run did not select a task that was not completed yet. At the first `walden verify` after a change of the code every level selected the task again and started the next: the recursion ended when the host ran out of processes. Such a plan could not be proven again once its code changed. Walden now hands every proof step and every environment probe the chain of the proofs and probes running above it, in the variable `WALDEN_PROOF_CHAIN`, and refuses, before it runs anything, a command that would run a proof of that chain. It also refuses a command that runs probes under a probe of the same repository, one that starts from a chain of eight entries, and one that cannot read the chain. A plan whose step verifies its own feature therefore no longer completes: remove the step, or narrow it with `--task` to another task, through a revision of the plan. A step that clears its environment, as `env -i`, `sudo` or a container do, hides the chain.
- **A timeout and a stop signal stop nested proofs.** Every step runs in a process group of its own, and the only signal a group received was the `SIGKILL` of its timeout. A Walden command started by a step died with that group and left the group of its own step running; `SIGINT`, `SIGTERM` or `SIGHUP` sent to Walden ended Walden and left the step running. A step or a probe is now stopped in two stages, `SIGTERM` to its process group and then `SIGKILL` for what is still running after a grace period, at its timeout and when one of the three signals reaches Walden. A Walden command in the group stops its own step before it ends. A step that ignores `SIGTERM` holds its command for the grace period, four seconds outside a nest, where the kill used to be immediate. After a stop signal no further proof starts, the interrupted proof is recorded neither as passed nor as failed, and Walden ends by the signal, as before. Outside the stop: a process that left the process group of its step, a Walden that is killed outright or belongs to an earlier release, `SIGQUIT`, and Windows.

## [0.16.1] - 2026-11-24

### Fixed

- **Breaking (gate criteria contract): evidence follows the working tree when the Walden root is a subdirectory of its repository.** Git reports the status of a working tree with paths from the top level of the repository, and the capture of the tree looked for those paths under the root. With the root in a subdirectory it found none and passed over them, so the code identity was the one of the commit, whatever the tree held. A change that broke what a proof reads left its task `verified`, and `walden verify` answered that nothing needed verifying. A proof that passed only on uncommitted content was recorded with the identity of the commit, and a delivery proof was attested on such a tree: once the content was discarded, `walden release check` certified a commit on which the proof fails, with and without `--strict`. A proof that changed a file during `walden verify` was not caught. A root in a subdirectory now derives the identity the same files give a root at the top level, uncommitted paths included, and the paths it records and reports are relative to the root. Three verdicts change there. A proof that passed on uncommitted content no longer certifies once that content is gone. An uncommitted path under the root's `.walden/` warns in default mode, where it blocked, and still blocks under `--strict`. Strict certification of the portfolio, `walden release check --strict` without a feature name, can pass, where it could not. A path that git reports and Walden cannot place under the root now makes the code identity unavailable; it used to be passed over without a word. The identity of such a root covers the files under it and no file outside it, so a proof that reads a file elsewhere in the repository is not protected. Nothing changes for a root at the top level, and no recorded evidence goes stale because of the upgrade. Evidence recorded in such a root by an earlier release is not examined again and may rest on uncommitted content: `walden verify <feature> --all` proves the regression tasks again, and a delivered task stays delivered until its proof or its statements change. Authoring there is as it was: `walden feature init` still asks for `.git` in the root. On a tree with uncommitted paths a capture asks git one more read-only question, `git rev-parse --show-prefix`; no command gains a flag and the JSON result and the ledger gain no field.

## [0.16.0] - 2026-11-24

### Added

- **`walden trace <feature>` joins criteria, proofs and evidence in one report.** For each acceptance criterion it shows the leaf tasks that name it, the proof steps whose `covers` lists it and the evidence state of their leaf, as `release check` derives it. Until now the answer took `tasks.md` beside the output of two commands. The report lists three kinds of hole: a criterion that no leaf names, a criterion that no proof step covers, and a proof whose leaf is neither `verified` nor `delivered`. The summary counts each kind, so a missing proof is told from one to run again. Text by default; `--markdown` prints a table to paste into a pull request; `--json` adds the block `result.trace`, with every command whole and the design references of each leaf as the plan writes them. The command is read-only and is not a gate: it exits 0 with holes, writes nothing in the repository and runs no proof and no environment probe, and `walden release check` stays the judge. It shows what the plan declares, not whether a proof proves its statement. No existing command changes, and the JSON result of the others gains no field.
- **The guide lists `walden trace`.** Its command table names the command for CLI v0.16.0 or newer, says that `walden release check` still judges, and points at `--markdown` for a pull request. The guide still supports v0.10.4 or newer compatible releases: update the binary and the guide independently.

## [0.15.3] - 2026-11-23

### Fixed

- **Breaking (adoption contract): `walden adopt` no longer seals a chain whose own record says it is stale.** A design or a plan approved before fingerprints records the approval time of the upstream it was reviewed against. Releases before v0.4.0 called the chain stale when that time differed from the upstream's, as it does after the upstream is revised and approved again. `walden adopt` never read it: it planned such a feature as `backfill`, and `--apply` joined the downstream to the new upstream, so the chain read fresh without a review. A feature with a link that has no fingerprint and whose times differ is now `blocked`, where v0.15.2 planned a `backfill`. Nothing in it is sealed, and the way out is `walden reconcile <feature>` and a new approval. A chain whose times agree is adopted as before. The plan also warns about a link that is already sealed and whose times differ. A backfill by v0.10.0 to v0.15.2 leaves that record on a chain it joined this way; so does an upstream approved again without a change by v0.4.0 to v0.9.0, where nothing is missing. The class does not change, and `status` and `release check` keep reading the chain as fresh; the adoption guide says how to tell the two apart and how to record the review. If you ran `walden adopt --apply` on documents approved before v0.4.0, run `walden adopt` once: it writes nothing and names such links. The JSON result gains no field: the block uses the `class` and the `reason` a blocked feature already has, and the warning is carried by the `warnings` of the result.

## [0.15.2] - 2026-11-23

### Fixed

- **`walden validate` no longer says VALID on an evidence ledger it cannot read.** `validate` judged the three documents of a feature and never opened `.walden/evidence/<feature>.json`. A ledger that a merge left with git's conflict markers is not JSON, and `walden validate <feature> --all` still answered VALID. The generated CI workflow runs only `validate`, so the broken ledger passed the pull request and surfaced at delivery, when `walden release check` blocked. `validate` now fails, for one feature and for the portfolio, when the ledger exists and cannot be read: a file that is not JSON, a schema version the CLI does not support, or a ledger that names another feature. The summary names the file and the cause, and says so when the file holds conflict markers. A missing ledger and the content of a readable one do not change the verdict. `walden review approve` and `walden release check` are unchanged, and the JSON result gains no field. A repository gets the check in CI when the pin of its workflow is refreshed: run `walden repo init` again after upgrading.

## [0.15.1] - 2026-11-23

### Fixed

- **`walden repo init` no longer overwrites files that exist.** Since v0.1.0 a run wrote its template over every bootstrap file that differed from it. A second run replaced a filled `.walden/constitution.md`, the lessons that `walden lesson log` recorded in `.walden/lessons.md`, a customised `.walden/.gitignore` or pull request template, and an adjusted workflow. A first run replaced a pull request template the repository already had. The command exited 0 with no warning, and content that was never committed was lost. A run now creates the files that are missing and keeps the ones that exist. The only change it makes to an existing file is the version in the install step of `.github/workflows/validate-walden.yml`, which it sets to the version of the running CLI: the pin is still refreshed after an upgrade, and the rest of the workflow keeps the adjustments made to it. A workflow that does not install the CLI with `go install` is kept, with a warning. A run no longer restores a template: to regenerate a file, delete it and run the command again. The JSON result keeps its fields, and kept files are listed under `skipped_files`.

## [0.15.0] - 2026-11-11

### Added

- **A plan can declare a delivery proof.** Some proofs describe a delivery, not a behavior: a version string in a document was true when the work shipped and is not expected to hold forever. Judged as a regression, such a proof fails as soon as the delivered text moves on. The metadata line `- Proof: delivery` on a leaf task now says that its proof attests a delivery; a task without the line holds a regression proof, as before. `delivery` is the only value: any other value, and the line on a task with subtasks, fail validation in a draft and in review. The declaration is part of the task-definition fingerprint, so it is a change of the plan that needs the plan's approval, and the CLI never adds or suggests it. `walden validate` warns about the statements that only delivery proofs cover, and `task status`, `task start` and `task complete` name the proof kind of a delivery task.
- **A delivery proof that passes on a committed tree is attested, and its task reads `delivered`.** The record names the commit of that tree. The task stays `delivered` while its definition is the attested one and the statements it names read as they did: later changes to the code do not touch it, and neither does a re-approval of the requirements or of the design that leaves those statements alone. It reads `stale-spec` when one of those statements is reworded or removed, or when its definition changes. `walden verify` never runs the proof of a delivered task, with or without `--all`, names the tasks it kept with their commits, and refuses `--task` on one before any probe or proof runs. On a tree without uncommitted changes it also proves each completed delivery task that holds neither an attestation nor a pass left for adoption, so the first run after the commit attests what `task complete` proved on uncommitted work. `walden evidence status` reports a delivered task with its commit and says, for a delivery task whose pass is no attestation, why it is none and what attests it.
- **`walden adopt --apply` seals a recorded pass as an attestation, without executing the proof.** A pass recorded before the plan declared the delivery is worth keeping: a proof that no longer passes would replace it with a failure. `walden verify` leaves such a pass alone unless `--task` names its task. `walden adopt` names each pass it can seal with the commit that holds the tree the pass ran on, searched among the last 200 commits reachable from `HEAD`, and `--apply` adds the attestation to the record and changes nothing else in it. A pass that cannot be sealed is reported with its reason, `no-provenance`, `proof-changed`, `statements-unknown` or `no-commit`, and with what proves its task again.
- **The reports and `--json` name all of it.** Evidence entries gain `delivery`, `attestation` and `awaits_adoption`, and the state vocabulary gains `delivered`: exhaustive clients must handle it, and it is not `verified`. `verify --json` gains `kept` and `left_for_adoption`, `release check --json` gains `delivery_only` on each feature, `adopt --json` gains `sealable_passes`, `sealed_passes` and `unsealed_passes`, `evidence status --json` gains `explanation.attestation`, and the task of `task status`, `task start` and `task complete` gains `proof`. All of them are additive in `v0beta1` and absent for a feature that declares no delivery proof: such a feature derives the fingerprints, states and verdicts it derived before. The help of `verify`, `adopt`, `release check` and `evidence status` describes the behavior.

### Changed

- **Breaking (gate criteria contract): a delivered task no longer blocks.** `walden release check` accepts a `delivered` task under the `evidence` criterion without its proof being run again, where the same task, judged as a regression, blocked once the delivered text moved on. The verdict never reports it as `verified`: it lists the task as delivered with the commit it was attested on, a releasable verdict states the number of delivered tasks, and each feature lists the statements that only delivery proofs cover. Nothing changes for a plan that declares no delivery proof. The narrowing has limits, which the lifecycle guide states: a delivered task is not proven again, the attested commit is not checked against the history of what is certified, and a pass on a tree with uncommitted changes is no attestation.
- **A ledger that holds an attestation is written as `v1alpha3`.** Any other ledger stays `v1alpha2`, readable by earlier releases, and a ledger whose last attestation is gone goes back to it. An earlier CLI refuses a `v1alpha3` ledger, naming the version, so it cannot prove a delivery again and replace its attestation; it also skips the declaration and judges a delivery task as a regression task. Use this release or a newer one on a repository that declares delivery proofs, and do not delete or downgrade a ledger to satisfy an earlier binary.

## [0.14.5] - 2026-11-10

### Added

- **`walden evidence status` says what changed behind a stale state.** A `stale-code` task names the paths that changed, were added or were removed since its proof ran. A `stale-spec` task names the approval that changed and, when it is the requirements, which of the statements the task names changed or are gone, or that none did. The report also shows what the current code identity is made of, the commit and the uncommitted paths with untracked ones marked, and how long each recorded proof took. `walden evidence status --help` describes all of it. New records keep the facts this needs: the commit and the paths that differed from it, a fingerprint of each statement the task names, and the duration of each step. They are optional fields of the `v1alpha2` ledger and `--json` gains `current_tree`, `explanation` and `recorded_duration_ms`. A record written before lacks the facts and the report says so; re-proving the task records them, and `walden verify <feature> --all` does it for work that is still verified. What makes evidence stale does not change: the code identity still covers the whole tree, and states, exit statuses and release verdicts are the same with and without these facts.

- **`walden-testability`, a companion skill for the design phase.** Once a feature's requirements are approved, it asks of every acceptance criterion what a proof must provoke, where it sees the response from outside, which oracle decides pass or fail without trusting the implementation, which proof kind is cheapest and where it runs in the loop. Each gap comes with the smallest change that closes it: the control the platform's test tooling already gives first, then one seam, a restructuring last; a reference file gives the idioms for Go, TypeScript and JavaScript, Python, Java and C#. On the user's acceptance it writes the testability matrix into a draft design, so that the design's approval seals it; a design in review or approved gets a proposed revision instead, and the skill never approves anything. Install it with `npx skills add andrearaponi/walden --skill walden-testability`. The CLI and the walden guide do not change.

### Fixed

- **`walden update --version` rejects a tag whose numbers carry a sign or a leading zero.** `v+1.2.3`, `v-0.2.3` and `v01.2.3` passed the format check, because the parser took whatever the standard integer conversion takes, and the update then failed later with a download error for a release that cannot exist. Such a tag is now refused at once with the usual error naming `vMAJOR.MINOR.PATCH`. A test checks the parser against the grammar itself, over every tag built from a set of well-formed and malformed parts.
- **A renamed file no longer leaves its old path in the code identity.** After `git mv`, the identity kept the old path, with the content the last commit had there, until the rename was committed. Two things followed. Committing the rename moved the identity although no content had changed, so evidence recorded in between went `stale-code` for no reason. And a file created again at the old path with that same content did not move the identity at all, so evidence stayed `verified` on a tree that had gained a file. The old path now leaves the identity as soon as git reports the rename, in the index or, after `git add -N`, in the working tree; a copy keeps its source. Evidence recorded while a rename was uncommitted reads `stale-code` until `walden verify` runs again, as it already did once the rename was committed. No release verdict changes: `walden release check` never certified a tree with uncommitted changes. In the `git add -N` case it also listed a path that does not exist among the uncommitted ones, and no longer does.

## [0.14.4] - 2026-11-04

### Changed

- **Breaking (approval contract): the review gates refuse unresolved content.** `walden review open` and `walden review approve` refuse a document that still holds an open `[decision: …]` marker or an HTML comment that never closes, before changing anything. The refusal names the document, the body line of each finding and how to clear it: resolve the marker or close the comment, or quote it in a code span. Only the document under review is read, and drafts stay free to hold open checkpoints: `walden validate` and `walden status` do not report them. A document left in review by an earlier release is approved once its findings are gone, with no new `review open`.
- **Breaking (gate criteria contract): a quoted marker no longer blocks.** `walden release check` reads approved documents with the same scan as the review gates. A marker or a comment opener quoted in a code span, in a fenced block or in a proof line of `tasks.md` no longer counts, so a document that explains the marker can be certified. Each finding is a `decisions` blocker of its own, with its body line and remedy. A checkpoint wrapped in backticks no longer blocks anywhere, and a comment opener quoted in a code span no longer hides the text after it, so a marker there now blocks. No JSON field is added.

## [0.14.3] - 2026-11-02

### Added

- **A passing proof that ran no test warns.** `task complete`, `task complete-all`, `verify` and `adopt --apply` add a warning naming the task and the step when every package line of `go test` says `[no tests to run]` or `[no test files]`. A step that declares its empty run stays quiet: the compile-only selector `-run '^$'`, or an `expect_output` naming the marker. The warning changes no exit code, evidence record or release verdict, and it travels in the existing `warnings` array.

### Changed

- **No warning gets lost on the way out.** `task complete-all` reports the warnings of its tasks, also when a later proof fails, including the code identity warning it used to drop. `verify` prints its warnings on stderr when a text run fails.

## [0.14.2] - 2026-11-02

### Added

- **`walden verify <feature> --task <id>` re-proves one completed task.** It runs that task's proof alone, whatever its state, and leaves every other record as it is, so a targeted repair no longer pays for the whole feature. A wrong selection is refused before any environment probe or proof runs: an id that is not a completed leaf task, a repeated or empty `--task`, or `--task` together with `--all`. The JSON result reports `task` as `scope.kind` and the id in `scope.tasks`, and the run warns about the completed tasks left unverified. The code identity still covers the whole tree and `release check` still judges every task, so a green selected run is a repair step, not a verified feature. The ledger format does not change.
- **The guide lists `--task`.** Its command table names the flag for CLI v0.14.2 or newer. The guide still supports v0.10.4 or newer compatible releases: update the binary and the guide independently.

## [0.14.1] - 2026-11-02

### Changed

- **A failed proof shows what it printed.** An output mismatch and a timeout now end with the tail of the step's combined output, as an exit-code mismatch already did. An exit-code mismatch reads the combined output instead of standard error alone, where a linker warning could hide a failing Go test. The excerpt is limited to the last 4096 bytes and states how many it omits, so a step printing 2 MB no longer produces a 2 MB summary. It stays in the failure text: no JSON field is added and nothing new reaches the ledger.

### Fixed

- **`walden feature init` is proposed only for a missing feature.** `task complete` and `task complete-all` proposed it whenever an error held the words `does not exist` and `feature`, so a failing proof that printed them was told to initialize a feature that already existed.

## [0.14.0] - 2026-10-10

### Added

- **Two EARS wording warnings.** `walden validate` warns on a criterion whose clauses are out of the EARS order — `WHERE`, then `WHILE`, then `WHEN` or `IF` — and on a criterion whose subject is the pronoun `it` or `they`. Both appear in the criterion's `ears_validation` entry of `walden validate --json`; neither fails validation.

### Fixed

- **EARS keywords count where they open a clause.** The classifier read `if`, `where`, `while`, `when` and `during` anywhere before `SHALL`, in any letter case: `WHEN the user asks if the file exists, …` failed for a missing `THEN`, a trigger containing "where" failed as an ambiguous combination, and one containing "while" counted as complex. A keyword now opens a clause at the start of the criterion or after a comma, in any case, or anywhere when written in capitals; elsewhere it is text of its clause.
- **Every combination of EARS clauses is complex.** `WHERE …, WHEN …` and `WHERE …, WHILE …` no longer fail as an ambiguous combination, and a `WHILE` or `WHEN` clause together with an `IF … THEN` clause is complex instead of unwanted; an `IF` clause inside a complex criterion counts as failure handling. Every clause needs text. Criteria counted complex or unwanted by mistake change form, so `ears_distribution` can change for documents that validated before. No criterion valid before becomes invalid, except one with an empty or unclosed clause that the old classifier never checked.
- **A doubled keyword no longer crashes `walden validate`.** A word such as `WHENWHEN` or `IFIF` made the classifier index before the start of the criterion and panic; it is now ordinary text.

## [0.13.1] - 2026-10-09

### Added

- **`install.sh --remove-legacy-skill`.** Removes the guide copies Walden itself placed before v0.11.0 — through `setup.sh` (v0.1.0–v0.4.0) or the binary (v0.5.0–v0.10.5) — which no tool manages any more: copies ending with the version stamp, the Walden block in a Codex `AGENTS.md`, and the legacy `~/.claude/commands/walden.md`. Symbolic links, unstamped copies and copies inside the current repository are kept and reported; the Skills CLI store is never touched. Run it with `curl -fsSL https://raw.githubusercontent.com/andrearaponi/walden/main/install.sh | sh -s -- --remove-legacy-skill`. It ships from `main`, independently of the binary.
- **Shadowing binary warning.** After an install, `install.sh` warns when the `walden` on your PATH is not the one it installed — for example an older `go install` in `~/go/bin` — naming its path and version. The other binary is never touched.

### Fixed

- **Proof steps after an unrecognized line no longer vanish.** The tasks parser ended a `Verification:` block at the first line it did not recognize and read every step and attribute after it as free text: they never ran, while `validate`, `task complete` and `verify` reported success. The usual causes were `covers: []`, coverage in backticks instead of a JSON array, a misspelled or unknown attribute, `expect_exit: zero` and an empty `timeout:`. Every line inside a block is now read or rejected: an unrecognized line, a malformed value or a proof line outside a block fails, naming the task, the line and its text, in draft validation too. `covers: []` is valid and equivalent to omitting `covers`. A plan with such a line stops parsing until the line is fixed. A completed task whose proof gains steps, typically after a `covers: []`, becomes `stale-spec` until `walden verify` runs them, and a step that never ran may fail.
- **`walden-soundings` is not a published skill.** The v0.11.0 changelog entry and release notes named it as a companion skill distributed through the Skills CLI; the repository publishes `walden` and `walden-history` only. Both v0.11.0 texts are corrected in place, and a contract test over the git-tracked skill directories now checks that the documents name only published skills and that every published skill keeps the Agent Skills frontmatter rules, its references inside its directory and no fetch-and-execute instruction.

## [0.13.0] - 2026-10-08

### Added

- **Contract consolidation.** `walden consolidate` keeps a portfolio consistent in small, regular steps instead of an audit after dozens of specifications. A feature whose approved requirements changed since the last consolidation is a pending change; with two pending changes `status`, `feature init` and `release check` suggest a consolidation, with three they report it as due — warnings, never blockers. The read-only report lists the bounded review scope (the pending features and every feature linked to them by a `feature#ID` reference or a shared cited file), deterministic findings (missing cited files, dangling references, reused reserved identifiers) and, for each pending feature, its statements marked added, changed or removed with the recorded text beside them. The reviewing agent records the outcome per pending feature under `## Coherence Review` in the current-contract view `.walden/contracts.md`; the CLI checks that review for presence, coverage and citations, never for correctness, and `consolidate open` and `consolidate approve` refuse while it is incomplete or the view disagrees with the specifications. On an existing portfolio, `consolidate start` records today's approved features as an unconsolidated backlog to consolidate in batches. Every subcommand's `--help` states its preconditions, effects, refusals and next step; `docs/consolidation.md` describes the cycle.

## [0.12.0] - 2026-10-03

### Added

- **Adoption workloads.** `walden adopt` counts selected completed tasks and their declared proof steps, with blocked/unavailable features excluded visibly from assessed totals rather than treated as zero. Shell bodies and test selectors are not expanded.
- **Adoption execution diagnostics.** Apply retains per-task failure reasons, assertion/integrity facts, final evidence assessments and feature-qualified warnings. Results observed before a failed ledger save remain visible with `evidence_persisted: false`, without claiming durable evidence or changing legacy partition accounting.
- **Progress and measured time.** Text-mode apply reports task starts and execution outcomes; both output modes report measured proof, feature and invocation durations. JSON remains one envelope without progress text on stdout. Skipped tasks receive no invented executions or durations.

### Changed

- **Guide and release documentation.** The skill explains the additive adoption fields and their limits. README, CLI/JSON/adoption references, roadmap and site describe the release and the separate Skills CLI distribution channel.

### Compatibility

- Existing flags, classes, proof selection, execution/purity policies and release judgments are unchanged. JSON fields are additive within `v0beta1`; document schema `v1alpha1` and ledger schema `v1alpha2` are unchanged.
- No historical ETA, automatic raw-log capture, timing ledger fields, proof exemptions or legacy-success bypass are introduced. An accepted execution is not necessarily current verified evidence.
- The guide still supports CLI v0.10.4 or newer compatible releases; the new reporting requires v0.12.0. Update the binary and guide independently.

## [0.11.0] - 2026-09-22

### Removed

- **Skill distribution from the binary.** `walden skill install`, `walden skill uninstall`, `walden skill status` and `walden skill show` are gone; `walden skill …` is now an unknown command like any other. The binary no longer embeds `SKILL.md`, knows no agent skill path, and carries no reference to the distribution channel. `internal/skilldist` and the `skills` result field are removed.
- **Skill re-sync from `walden update`.** The updater replaces one file, the executable, and reports only that path in `changed_files`. It no longer snapshots or re-installs skill copies and emits no skill warning, including for a pinned older target.
- **Skill handling from the installers.** `install.sh` no longer prompts for a skill, `--skill <agent>` is rejected with a pointer to the Skills CLI, and `--uninstall` removes only the binary. `setup.sh` follows the same shape. `--no-skill` is still accepted as a no-op for compatibility with older instructions and is no longer advertised.
- **Per-agent install pages.** `skill/walden/install-{claude,codex,copilot,opencode}.md` are replaced by one `skill/walden/install.md`.

### Changed

- **One distribution channel for the guide.** The `walden` skill is installed and updated through the Skills CLI (`npx skills add andrearaponi/walden`, `npx skills update walden`), exactly like the companion skill `walden-history`. The binary comes from GitHub releases. Neither installs, inspects or updates the other. Compatibility stays in one direction: the guide declares its CLI floor (still **v0.10.4**) and checks it through `walden version --json`.
- **Guide text.** The CLI Prerequisite section drops the dual-channel ownership protocol (classifying installed copies by `version` marker, "one manager per copy", "do not use `walden update` for that channel") in favour of one sentence naming the two update paths. The Command Lookup table no longer lists `walden skill show` / `status`. Everything else in the guide is unchanged.
- **Installers point at the Skills CLI.** After a successful install, `install.sh` and `setup.sh` print `npx skills add andrearaponi/walden`. The pointer lives in the scripts, not in the binary.

### Compatibility

- **Updating from ≤ v0.10.5.** The old binary's `walden update` still calls the new binary's `skill install <agent>` to re-sync after the swap. The new binary answers with the unknown-command text and touches nothing, so the update succeeds and any Skills CLI-managed copy is left intact. The old binary then prints one verbose, non-fatal warning that quotes that text and its own "run `walden skill install …` to repair" hint — a dead command name, once. Ignore it; install or update the guide with the Skills CLI.
- **JSON envelope.** Still `v0beta1`. The `skills` field and the `skill-*` command names are removed, not reshaped; every remaining field is unchanged.
- **Documentation.** README, `docs/` and the guide describe one channel. `site/docs/` regenerates from `docs/` on the next Pages run.

## [0.10.5] - 2026-09-20

### Fixed

- **Unreadable is not content drift.** `walden skill status` now reports `unreadable` for non-absence I/O errors, including a junction that Windows refuses to traverse. The warning identifies the agent, scope, requested path and cause, and says comparison was not performed. Unavailable bodies no longer produce a false user/project divergence warning. Readable malformed blocks retain their corruption diagnostic.
- **LF/CRLF skill comparison.** Status compares a normalized in-memory view before extracting shared blocks or trailing version markers. Identical LF/CRLF/mixed-ending guides compare `in-sync`; real content, whitespace, BOM and lone-CR differences remain significant. Installed files and byte-oriented install/uninstall writers are unchanged.

### Compatibility

- JSON envelope `v0beta1`, field names/types, six native slots and report-only exit semantics are unchanged; the state vocabulary gains `unreadable`. The legacy `installed` boolean remains true on read errors and does not establish readability or ownership. No external-store discovery, automatic repair, ownership migration or updater-policy change is included. The embedded guide remains unchanged.

## [0.10.4] - 2026-09-19

### Fixed

- **`go install` builds reported `dev` in skill commands.** `walden version` already resolved the module version from build info, but `skill status` and `skill install` read the raw ldflags variable: a `go install …@v0.10.3` binary said "embedded version dev" and stamped `dev` into installed skills. Both now use `effectiveVersion()`.

### Added

- **Windows release assets.** `walden-<tag>-windows-amd64.exe` and `walden-<tag>-windows-arm64.exe` are built and listed in `checksums.txt`. `install.sh` still supports darwin/linux only; on other systems it now names the Windows paths (`go install …@<tag>` or the `.exe` asset) instead of a bare "Unsupported OS".
- **Honest self-update on Windows.** `walden update` (and `--check`) refuses before any network use on Windows — a running `.exe` cannot replace itself in place — and names the two supported update paths.

### Changed

- **Platform-aware prerequisite pointer.** When the CLI is missing or incompatible, the guide now detects the platform, resolves `go` on PATH, and gives one pointer (`go install …@v0.10.4` wherever `go` resolves; otherwise `https://github.com/andrearaponi/walden` — README installer on macOS/Linux, `.exe` on the releases page for Windows). If the user asks the agent to install anyway, it restates the refusal once and repeats the same single pointer or block instead of offering alternatives. The guide still contains no download-and-execute instruction. Minimum CLI is v0.10.4. The four companion install guides are aligned and now covered by the documentation contract test.

## [0.10.3] - 2026-09-18

### Changed

- **Skill no longer installs the CLI.** The v0.10.2 guide carried a consent-gated, release-pinned `curl … install.sh` bootstrap. A third-party security audit on skills.sh classifies any skill that downloads and executes remote code as HIGH risk regardless of consent or pinning. The guide now declares the v0.10.3 minimum, checks PATH and `$HOME/.local/bin`, reuses a compatible binary, and — when the CLI is missing or incompatible — stops and points to the README/GitHub releases. It refuses to run an installer even on request. The Skills CLI update path (`npx skills update walden`, never `walden update` for that channel) and the mechanical ownership rule are unchanged. The kernel, templates and `install.sh` (including `--no-skill`) are unchanged; the binary is rebuilt so the embedded guide matches.

## [0.10.2] - 2026-09-17

### Added

- **Binary-only installer mode.** `install.sh --no-skill` installs or replaces only the executable, preserving skill files/registration and skipping all skill prompts. It rejects combinations with `--skill` or `--uninstall` before network or installation/removal side effects; native defaults and checksum verification remain unchanged.
- **Skill-first bootstrap.** The canonical guide checks the actual CLI path/version, requests authorization before downloading/installing, uses the matching pinned release and verifies the executable afterward. Skills CLI and native skill ownership/update paths are documented separately; unavailable releases and failed checks do not trigger incompatible fallback or automatic manager migration.

### Fixed

- **Complete proof identity.** Task fingerprints bind parsed argv, expected exit/output, timeout declaration and asserted coverage, not display text. Changing an approved assertion invalidates its old evidence without invalidating unrelated siblings or checkbox progress.
- **No revived contaminated passes.** Verify records each proof's actual before/after code observations. A detected mutation or missing required identity contaminates later executions in that invocation, even if source bytes are restored. Assertion outcomes remain distinct from policy failures; valid pure prefixes retain their actual records. Completion keeps its separate generator-capable post-state lane.
- **Committed strict inputs.** Strict certification compares the actual captured spec/evidence inputs and portfolio inventory with one existing commit, independently of ignore rules or clean-status output. Missing, different or unreadable inputs block; ignored scratch outside the consumed set does not.
- **Scope-preserving reports and remedies.** Verification, adoption and release expose their selection and assurance, retain specific gaps, and do not broaden feature-scoped retries or recommend deleting historical ledgers as a universal remedy.
- **Accurate execution reporting in the skill.** A passing named proof does not establish test-first development. Guidance distinguishes original behavioral TDD, tests added afterward, test-driven repairs and mutation testing; it rejects retrospective reconstruction of a TDD history. Final scoped verification follows code/document delivery edits, and staleness explanations follow observed input differences rather than a commit alone.

### Changed

- **Evidence compatibility boundary.** New ledgers write `v1alpha2`; legacy formats remain readable without silent promotion. New records retain fingerprint-scheme and execution-policy facts. The technical state vocabulary adds `unattested`; consumers must not treat unknown assurance as verified. Existing JSON field names/types and envelope `v0beta1` are retained, as are document schema `v1alpha1` and intact approval fingerprints. Older binaries refuse the new ledger format: use a compatible reader, not a destructive downgrade.
- **Classified legacy adoption.** Read-only planning separates recoverable binding, code freshness and missing execution provenance. Local fingerprint-bound plan recovery does not replay proofs or attest historical purity. A binary upgrade does not automatically execute the portfolio; strong assurance still needs facts for the explicitly selected scope.
- **Contract-aware skill.** Guidance distinguishes current, superseded, mixed and unresolved intent before proposing replay, preserves human retirement decisions/history, and schedules aggregate re-verification at declared checkpoints rather than after every edit. Authoring quick wins retain contract-impact routing, acceptance-check sketches and smaller canonical scaffolds.

## [0.10.1] - 2026-07-17

One misbehaving proof now fails alone. This patch remediates the first field feedback on v0.10.0's `verify` — reported by a team running it in production within a week of release, and matching what the largest adoption run had already measured.

### Fixed

- **Run-anchored verify identity.** `walden verify` records bind the code identity captured at the start of the run instead of the tree each proof left behind. Under the purity contract the two are identical for every compliant run; when a proof does mutate the tree (a `go mod tidy` in a proof, a build writing into the repository), it still fails its own task naming the modified paths — but the tasks proven after it no longer inherit a poisoned identity that turns `stale-code` the moment the mutation is reverted. The run-level warning now names the victims too: `proof side effects modified the repository: go.mod; tasks re-proven on the modified tree: 5.2, 5.3, 6.1`. Task completion is untouched — that lane legitimately mutates, and its records keep binding the post-proof tree.
- **One record shape across surfaces.** `verify --json` and `evidence status --json` now populate the same task-evidence union under the same field names: `evidence status` gains `passed` (from the stored result; omitted for tasks without a record), `verify` gains `recorded_identity`, `current_identity`, and `profile`. On a contaminated run the recorded-versus-current divergence is visible directly in verify's output. The three evidence surfaces — the two command views and the on-disk ledger's state map — are now documented in `docs/concepts.md`; consumers should parse the commands, not the file.
- **`adopt --apply` renders its work list.** A failed apply in text mode prints the full per-feature partition before the summary and next action, mirroring `release check`'s failed-verdict convention, instead of swallowing the report behind a two-line error.
- The embedded skill teaches the run-start anchoring contract and the read-only proof variant pattern (`["go", "mod", "tidy", "-diff"]` asserts tidiness without mutating the tree mid-verify).

### Compatibility

- JSON output changes are additive within `schema_version: v0beta1`; the evidence ledger schema stays `v1alpha1` and existing ledgers need no migration — the next `verify` rewrites its records with run-start anchoring through normal use.

## [0.10.0] - 2026-07-16

The plan becomes the contract. This release flips the gate's one unsafe default, gives evidence an execution environment, and opens the adoption lane for every repository that specced before the current contract existed.

### Changed

- **Breaking (release policy — the headline): pending tasks block certification by default.** An approved plan's unexecuted leaf task means unimplemented acceptance criteria in the thing being tagged; the old default certified process consistency, not implementation completeness. `walden release check` now blocks on every pending leaf, with the blocker naming both remedies: execute the task, or waive it explicitly. Repositories with no pending tasks see byte-identical verdicts. The old behavior is expressible — as a recorded decision: `--allow-pending --reason "<text>"` waives pending work for that verdict; the reason and the waived task identifiers ride the verdict itself (additive `waiver` object in JSON, a waived clause in the summary), and the completion class reports `with-waivers` — filling the slot v0.9.2 reserved. `--allow-pending` without a non-empty `--reason` is refused: a waiver is a recorded decision. `--strict` keeps exactly its remaining delta — committed `.walden/` state — and composes with a waiver. The gate still executes no proofs and persists nothing: the verdict is the waiver's durable record.

### Added

- **Execution profiles on evidence (environment binding).** Every evidence record now carries the profile of the machine that produced it: `platform` (OS/arch) and `walden` (recording CLI version) always, plus the trimmed outputs of repository-declared probes from `.walden/environment.md` (`- go: ["go", "version"]` — the proof-step argv format). Probes run once per command run under a 30-second budget; a failing or hung probe degrades to a marker value, never a failed command. Drift is a printed diagnosis instead of forensics: `walden evidence status` shows recorded-versus-current differences, and a failed re-verification appends `environment drift: go: recorded "go1.25.0" → current "go1.24.0"` to the failure detail. Profiles are diagnostic by design — they never change a derived evidence state, so evidence recorded in CI keeps certifying on any machine; records from earlier releases read as legacy, and the ledger schema stays `v1alpha1` (optional additive field).
- **`walden adopt [<feature>] [--apply] [--json]` — the brownfield adoption lane.** The default is a read-only plan classifying every feature: `backfill` (approved documents missing their fingerprints — sealable), `re-prove` (fresh chain, unrecorded completed work), `complete`, or `blocked` (a present fingerprint contradicting the content — human reconcile territory, never written). `--apply` seals recorded approvals by stamping the current body's fingerprint under the approval already on record — the trust assumption is stated in the plan — repairs empty chain links, then re-proves unrecorded work through the verify machinery, producing an honest verified/failed partition with execution profiles on every record. Interrupted or partially failed runs resume by classification; a second apply over a finished adoption is a no-op. Field-sized: a 135-feature portfolio plans in half a second (399 documents to seal, 931 tasks to re-prove, zero blocked).
- The embedded skill learns all three mechanisms: the waiver protocol (never `--allow-pending` without the user's explicit approval), the adoption lane (plan first, present, then apply), and environment probes (declare stable-output toolchain probes; read drift before blaming code).
- **`walden-history` — a repository-shipped companion skill** (`skill/walden-history/SKILL.md`; installs manually, distribution stays single-skill). Sourced feature chronicles with `[sealed]`/`[inferred]` grounding over committed `.walden/` history, product-story and rework-archaeology recipes, and the **retirement ceremony** with the `.walden/RETIRED.md` convention: superseded specifications are deleted — history lives in git — and indexed, so the gate judges only the living portfolio while the narrative keeps its chapters.

### Compatibility

- JSON output changes are additive within `schema_version: v0beta1`; the evidence schema stays `v1alpha1`.
- The single breaking change is the release-policy flip above, shipped alone as this release's headline per the gate-criteria contract discipline. Everything else — including plans-complete repositories' verdicts — is behavior-identical.

## [0.9.2] - 2026-07-16

What a proof may do is now part of the contract: every step is bounded in time, re-verification is guaranteed not to touch the repository it certifies, and the document format learns to declare its own version.

### Added

- **Per-step proof timeouts.** Every proof step runs under an effective timeout: a `timeout:` attribute (positive Go duration string, e.g. `30m`) at the same indentation as `expect_output`, or a 10-minute default when none is declared. Expiry terminates the step's whole process group and reports a proof failure naming the exceeded budget. A declared timeout participates in the task-definition fingerprint — changing it invalidates evidence — while plans that declare none render byte-identically, so no existing fingerprint or ledger moves on upgrade. Invalid values are rejected identically by validate, complete, and verify (one parser, one verdict).
- **Document schema versioning.** Every generated spec document carries `walden_schema_version: v1alpha1`, scaffolded by `feature init` and stamped on every save — stamping-on-save migrates existing repositories through normal use, no migration command needed for this step. Documents without the field load as legacy; a document declaring an unsupported version is refused naming the declared version, the supported one, and the remedy. `walden version` reports the supported document schema (additive `document_schema_version` in JSON).
- **Frontmatter extensions.** `x-` prefixed frontmatter fields survive every CLI mutation verbatim, serialized in lexicographic order after the core keys — integrators can attach durable metadata (tracking links, provenance experiments) without forking the format. Approval fingerprints remain body-only: extensions never invalidate approvals.
- **Release verdict facts.** The certification result gains a kernel-derived `completion` class — `complete` when every planned leaf task is executed, `with-pending` otherwise (`with-waivers` is reserved for the future strict-by-default flip) — and `certified_commit`, the HEAD revision the verdict ran against. Both are additive JSON fields, populated for releasable and blocked outcomes alike; the releasable summary names the short commit.
- The embedded skill teaches the `timeout:` attribute, the re-verification purity contract, and the new verdict facts.

### Changed

- **Breaking (verify contract): re-verification is pure.** A proof that modifies the working tree during `walden verify` — in persisting or `--check` mode — now fails its task with `working tree changed while task N proof ran: modified paths: …` instead of silently binding the mutated tree. The run continues across remaining tasks, records the failure as evidence in persisting mode, and warns at the end when the tree drifted overall. `.walden/` stays exempt as the ledger's own write path. `task complete` is untouched: implementation proofs legitimately mutate (generators, builds), and the recorded identity still binds the tree the proof leaves behind. Author verify-able proofs as read-only assertions and route build outputs outside the repository.
- **Breaking (load contract): unknown frontmatter fields are refused, not silently deleted.** The writer used to drop any field outside its per-document allowlist on the next save; the loader now refuses unknown non-namespaced fields with a rename-to-`x-` or remove remedy. The writer's allowlist doubles as the loader's rejection list, so no silent path remains. A schema-version mismatch is reported first.
- **Breaking (fingerprint contract): checkbox normalization is scoped to `tasks.md`.** Checked task markers are fingerprinted as unchecked only where checkbox state is execution progress; a checkbox edit in approved requirements or design now counts as a content change and stales the approval. Documents without checked markers keep byte-identical fingerprints — only requirements/design documents that actually contain `- [x]` re-fingerprint, and one reconcile plus re-approval migrates them.
- Every proof step is now bounded: a proof that used to hang a command indefinitely fails at its budget instead.

### Fixed

- A proof leaving an orphan process holding the output pipes hung the command until the orphan exited — even without any timeout involved. `Run` now returns within a bounded wait and reports an explicit error.

### Compatibility

- JSON output changes are additive within `schema_version: v0beta1`; the evidence schema stays `v1alpha1`.
- Field-validated on two production-scale portfolios (135 and 26 features) before shipping: portfolio validation and full certification stay under a quarter second, zero loader refusals across ~430 real documents, legacy documents load unchanged.

## [0.9.1] - 2026-07-14

### Added

- **Per-command help everywhere.** Every command and subcommand now answers `--help`/`-h` with its syntax, summary, and flags on stdout (exit 0), resolved before positional validation — `walden validate --help` explains itself instead of failing with `feature spec not found: help`. Group commands (`task --help`, `review --help`, …) list their subcommands. Help output derives from a single command registry, so the top-level usage table and per-command help can never drift apart.
- **Uniform unknown-flag rejection.** Every command rejects undeclared flags with a non-zero exit, an error naming the flag, and a pointer to `--help`; with `--json` the rejection honors the JSON envelope contract. A registry-driven uniformity test makes every current and future command inherit both behaviors by registration alone.
- **Portfolio validation: `walden validate` with no feature name validates every feature** under `.walden/specs/` in sorted order, reporting one verdict per feature and exit 1 if any fails — mirroring `release check [<feature>]`. `--all` applies full-spec scope to every feature. JSON output gains an additive `features` array (`feature`, `valid`, `summary`). An empty repository fails with a pointer to `walden feature init`.

### Changed

- **Breaking (approval contract): review approve now runs full validation before recording approval.** The approve gate previously checked workflow state and freshness only, so a document the validator (or the execution parser, for tasks) rejects could still become approved — the defect then surfaced at execution time, far from its cause. `walden review approve` now refuses invalid documents with `approval refused: <defect>` and exit code 1, leaving the document untouched. Documents that used to slip through must be fixed before re-approval; `walden validate <feature>` reproduces the refusal reason exactly.
- **Breaking (gate criteria contract): `walden release check` fails closed without a code identity.** A repository without usable git previously skipped the worktree criterion and could certify releasable; it now emits a repository-level blocker — certification requires a git-backed code identity, because a verdict must name the exact tree it certified. Non-release commands keep their documented no-git tolerance. (`git_skipped` keeps its meaning in JSON; the verdict changes.)
- **Breaking (gate criteria contract): `--strict` requires committed `.walden/` state.** Dirty `.walden/` paths still warn in the default mode — a freshly refreshed ledger legitimately precedes its own commit — but under `--strict` each one is promoted to a worktree blocker: a plans-complete certification must be reproducible from the commit it judges. The `walden_dirty` JSON partition is unchanged.
- **Breaking (gate criteria contract): unterminated HTML comments block the decisions criterion.** A dangling `<!--` in an approved document used to swallow the rest of the document from the decision-marker scan — hiding any open checkpoint after it. The malformed comment is now itself a blocker naming the document and remedy.

### Fixed

- **Top-level leaf tasks now execute.** The execution parser hardcoded the classic child offsets (metadata at 4 spaces, proof lines at 6/8), so a top-level leaf task written with the natural two-space metadata validated as a draft but failed `task start`/`complete` with `invalid metadata indentation`. Offsets are now relative to task nesting: top-level leaves accept metadata at 2 or 4 spaces, children keep 4; proof lines bind relative to their `Verification:` line. Every document that parsed before still parses.
- Draft validation and the execution parser now share one layout check (`spec.CheckTaskLayout`), so a draft that validates can no longer be structurally rejected at execution time; indentation errors from both name the offsets they expected.
- Draft task validation now derives the same leaf set as the full parser: a top-level task without dotted subtasks is a leaf (subject to the draft metadata checks), instead of being invisible to draft validation and then rejected at review time.

## [0.9.0] - 2026-07-11

Nobody releases a task — you release a repository. v0.8.0 made every execution claim provable; this release folds those truths into the question they exist to answer: *is this releasable, right now?*

### Added

- **`walden release check [<feature>] [--strict] [--json]`** — the aggregate certification gate: one deterministic verdict with one exit code, composing the guarantees the kernel already enforces. Per feature: the approval **chain** approved and fresh, **full-spec validation**, no unresolved **decision markers** in approved documents (HTML comments are stripped first — assumed notes that mention the marker never count), and every completed task's **evidence** derived `verified`. Once per repository: a clean **worktree** outside `.walden/`. All criteria always evaluate — a failed certification is a complete work list, and every blocker names its remedy.
- **The judging half of a produce/judge split.** `release check` executes no proofs and persists nothing — `verify` produces evidence, `release check` judges it. Certification runs in milliseconds and is safe on untrusted checkouts; the CI recipe composes the two: `walden verify <feature>` then `walden release check --json`.
- **The in-flight policy.** Planned-but-unexecuted tasks are informational and never block — the plan is a promise, not a debt; `--strict` promotes them for plans-complete shops. Uncommitted code outside `.walden/` fails closed with **no bypass flag** (what you certify is exactly what you tag), while dirty `.walden/` only warns — a freshly refreshed ledger legitimately precedes its own commit. Repositories without usable git skip the worktree criterion, reported.
- **An additive `release` block** in the JSON envelope: `releasable`, `strict`, per-feature per-criterion results with blockers, pending task ids, and the worktree partition.
- The embedded skill gains a **Release Certification** section: run the gate on releasability questions and before any tag or hand-off, read blockers as a work list, never look for a bypass.

### Compatibility

- All JSON output changes are additive within `schema_version: v0beta1`; evidence schema `v1alpha1` and spec frontmatter are untouched — no existing chain or ledger is affected.
- **The gate's criteria are a public contract from this release.** Once pipelines gate on them, semantic changes to a criterion are breaking changes and will be treated as such in this changelog.
- Exercised end-to-end on three real repositories before shipping (one of them a 26-feature portfolio certified in 260 ms); the battery's one false-positive class — decision markers mentioned in prose comments — is fixed in this release by comment stripping.

## [0.8.0] - 2026-07-11

The release that extends the fingerprint chain past the approved plan and into execution: "done" becomes a provable, re-checkable claim instead of a checkbox that can outlive its own truth.

### Added

- **Execution evidence ledger.** Every `task complete` records durable evidence in `.walden/evidence/<feature>.json` (schema `v1alpha1`): each proof step's argv, exit codes, and output digest, bound to the approved chain fingerprints and to a deterministic **code identity** of the working tree. Evidence is written before the checkbox moves — a completion the ledger cannot remember fails closed. The document is shared repository state, committed and reviewed like the specs it proves; `repo init` now writes a `.walden/.gitignore` for transient staging artifacts.
- **Derived execution states — never stored.** `verified`, `stale-spec`, `stale-code`, `failed`, `unrecorded`, `pending`, recomputed on every read from the record's bindings: requirements/design fingerprints plus a per-task definition fingerprint (editing one task never stales its siblings; checking boxes never stales anything). `reconcile` does not touch evidence — a re-approved chain shows honest `stale-spec` until proofs rerun.
- **`walden verify <feature> [--all] [--check]`.** Re-executes the proofs of completed tasks against the current code and refreshes the ledger (recording the post-proof identity — build and generate proofs change the tree they prove); prunes entries for task ids that left the plan, naming each removal; `--check` reports without writing for CI gates; exits non-zero naming every failing task.
- **`walden evidence status <feature>`** — the derived state per task with recorded and current identities; a report, not a gate (always exit 0). `walden task status` warns when completed tasks are no longer verified.
- **The code identity** is a uniform path→(mode, blob) map: `git ls-tree` seeds committed entries, dirty and untracked paths overlay via batched `git hash-object`, symlinks hash as their target string, file modes participate canonicalized to git's trio, and `.walden/` is excluded at every layer — committing the evidence never invalidates it, untracked→committed transitions are invisible, an executable-bit flip is a code change. Repositories without usable git degrade to a warned, absent identity (two absent identities compare equal).
- **`expect_output` on proof steps** — the step passes only when its combined output contains the declared content, closing the vacuous pass where a test command matching zero tests exits 0.

### Changed

- The embedded skill delegates the evidence half of execution to the CLI: verify and evidence status join the deterministic helpers, evidence warnings are never dismissed, spec drift ends with a verify pass, and proof authoring prefers `expect_output` on test-running steps.
- A code-only bugfix still needs no spec ceremony: evidence goes `stale-code` everywhere (the honest global doubt), and one `verify` either restores `verified` or names the task whose proof broke (the local blame).

### Compatibility

- All JSON output changes are additive within `schema_version: v0beta1`; spec-document fingerprints and frontmatter are untouched — no existing approved chain goes stale.
- Tasks completed by earlier releases report `unrecorded`; one `walden verify <feature> --all` migrates a feature (exercised on a 26-feature portfolio).
- Evidence documents carrying an unknown schema version are refused, corrupt ledgers warn with the recovery path (`rm` + `verify --all`), and concurrent walden processes cannot corrupt the ledger: whole-document atomic writes mean at worst a lost record that surfaces as `unrecorded`. One walden version per repository is recommended while the evidence schema is alpha.

## [0.7.2] - 2026-07-11

### Fixed

- **`repo init` generated an uninstallable CI pin from source builds.** The v0.7.1 pin feature stamped the generating binary's version verbatim into `validate-walden.yml`; clone builds carry git-describe versions (`v0.7.1-2-gabc1234`) that `go install` cannot resolve, so the generated workflow failed its first run with `invalid version: unknown revision`. The pin is now an allowlist of the only installable shape — strict `vMAJOR.MINOR.PATCH` tags; every other version (dev builds, describe suffixes, pseudo-versions) falls back to `@latest`. Release binaries always stamped real tags and were unaffected. If a clone build generated a broken pin, re-run `walden repo init` to refresh it. Found by the first dogfooded project's CI, one day after v0.7.1 shipped.

## [0.7.1] - 2026-07-10

Hardening patch driven by an external technical review of the kernel: the core guarantees stood, the surfaces around them leaked. No change to fingerprint semantics, the document schema, or the workflow model — existing approved chains stay fresh.

### Fixed

- **The JSON contract now survives failure.** Every `--json` command returns the versioned envelope on workflow and input errors — `ok:false`, canonical `command` name, blocking cause in the summary — instead of plain text on stderr with an empty stdout. `review open`/`review approve` and the whole `skill` group were affected; `task` commands already complied. All error rendering now flows through one shared renderer, and a per-command contract-test matrix locks the envelope shape. Unknown commands and subcommands keep plain usage text.
- **Spec document writes are atomic.** Documents are staged in a temp file inside their directory and renamed into place: interruption, full disk, or permission failures can no longer truncate an approved spec. Failed writes leave the previous content untouched.
- **The shipped todo-app demo reported stale** under every release since v0.4.0 (its approvals predate content fingerprints), contradicting its own README on first contact. It is migrated to a fresh fingerprinted chain and now doubles as a compatibility fixture: CI builds the binary and smoke-tests the demo on every change, so future strict migrations break there first.
- **`repo init` pins the generated CI workflow** to the walden version that generated it (`validate-walden.yml` installed `@latest`, so a new Walden release could break user CI without any repository change). Release builds stamp an exact pin, source builds fall back to `@latest`; re-running `repo init` after `walden update` refreshes the pin.

### Changed

- Argument-validation errors on recognized commands (for example `validate` with no feature name) return a precise message — and an envelope under `--json` — instead of the generic usage dump.
- Repository CI gained `go vet`, race-detector, and demo-smoke gates; the real process runner and the embedded template filesystems gained direct test suites; the public roadmap now reflects the v0.7.x line.

## [0.7.0] - 2026-07-10

### Added

- **`walden update` — self-update from GitHub releases.** One explicit command brings the installed binary to a target release and re-syncs installed skills:
  - Resolves the latest release through the `releases/latest` redirect (no GitHub API, no rate limits); `--version <tag>` pins a release for downgrades and rollbacks.
  - Downloads the platform asset and verifies its SHA-256 against the release's `checksums.txt` — fail-closed with no bypass flag: a missing checksums file, a missing entry, or a digest mismatch aborts with staging cleaned up. Releases ≤ v0.4.0 predate checksums and cannot be installed by `walden update`.
  - Swaps the executable atomically (staged in the install directory, which doubles as the writability probe and fails before any download), then smoke-tests the new binary and restores the previous one if it fails to run — no path ends without a working executable. Symlinked installs replace the resolved target.
  - Re-installs every detected skill installation through the new binary, so agents pick up the embedded skill matching the installed release. Re-sync failures degrade to warnings (`walden skill install <agent>` repairs), and targets below v0.5.0 skip re-sync with a warning.
  - `walden update --check` reports the current version, the target version, and availability without writing anything — a report, not a gate: exit 0 either way.
  - New additive `update` block in JSON output (`current_version`, `target_version`, `update_available`, `applied`) within `schema_version: v0beta1` — the envelope is unchanged and existing integrations keep working.
- Networking stays confined to the explicit update command: `net/http` lives only under `internal/selfupdate`, and no other command checks for updates or touches the network.

### Fixed

- `walden version` on `go install` binaries now reports the real module version from Go build info instead of `dev` (release ldflags still win when present). True source builds keep reporting `dev` and refuse `walden update`, with guidance to rebuild from the clone.

## [0.6.0] - 2026-07-09

### Changed

- **Decision Checkpoint Protocol refined in the embedded skill:**
  - Every `[decision:]` checkpoint now arrives with the skill's recommended option and a one-line rationale; when no option is defensibly better, the fork is presented without a fabricated preference.
  - New **Explore before asking** rule: when a decision passes the Bifurcation Test, the skill checks whether the codebase, the constitution, or approved upstream documents already answer the question before interrupting; repository-sourced resolutions are recorded inline as `<!-- assumed: <choice> (source: <file or document>) -->` (additive marker suffix — existing `assumed` markers stay valid).
  - Protocol invariants are untouched: five-checkpoint budget per phase, draft status on unresolved checkpoints, autonomous resolution as the default when in doubt.
- Prompt-only release: no CLI behavior or JSON contract changes (`schema_version: v0beta1` unchanged). Refresh installed skills with `walden skill install <agent>`; `walden skill status` reports stale installs as drifted.

## [0.5.0] - 2026-07-02

### Added

- **The AI skill ships inside the binary.** `skill/walden/SKILL.md` is embedded at build time (`go:embed`), so every distribution channel delivers the skill at the version matching the CLI. New `walden skill` command group:
  - `walden skill install <agent>|--all [--project]` — places the skill for `claude`, `codex`, `copilot`, or `opencode`. User scope by default; explicit `--project` for claude (`.claude/skills/`, committable to share with the team) and codex (`AGENTS.md` in the working directory). Writes are atomic (temp + rename); the Codex marker block stays byte-compatible with historical `setup.sh` installs.
  - `walden skill uninstall <agent>|--all [--project]` — symmetric, idempotent removal; Codex block extraction preserves all unrelated `AGENTS.md` content.
  - `walden skill status` — classifies every agent×scope slot as `in-sync`/`drifted` against the embedded copy, reports which binary version installed it, and flags diverging user/project installations.
  - `walden skill show` — prints the embedded SKILL.md verbatim: the escape hatch for agents Walden does not model yet.
- Installed skills carry a version stamp (`<!-- walden-skill-version: ... -->`) recording the installing binary; drift comparison normalizes it, so the stamp itself never reads as drift. Legacy stamp-less installs are classified without error.
- **One-liner installer consuming release binaries.** `curl -fsSL https://raw.githubusercontent.com/andrearaponi/walden/main/install.sh | sh` — detects the platform (darwin/linux × amd64/arm64), resolves the latest release through the `releases/latest` redirect (no GitHub API, no rate limits), downloads the prebuilt binary into a temporary workspace, verifies its SHA-256 against the release's `checksums.txt` (fail-closed; `--no-verify` escape hatch for releases ≤ v0.4.0 that predate checksums), installs atomically to `~/.local/bin`, and hands skill placement to `walden skill install`. Flags: `--skill <agent|all>`, `--version <tag>`, `--no-verify`, `--uninstall`.
- The release pipeline publishes `checksums.txt` with SHA-256 digests of every binary asset.
- `skills` and `content` fields on command results (additive within `schema_version: v0beta1` — the envelope is unchanged and existing integrations keep working).

### Changed

- `setup.sh` delegates every skill install/uninstall/verify operation to the binary (`walden skill ...`); the interactive agent prompt remains in the script. Shell placement logic is gone.
- Reinstalling the Codex skill now replaces the existing marker block in place (previously `setup.sh` skipped when a block was present) — refreshing the skill on binary upgrade is the point of the embed.
- README leads with the one-liner install; per-agent guides document `walden skill install` in place of manual copy steps.
- Installing the claude skill at user scope removes the legacy `~/.claude/commands/walden.md` command file when present (parity with `setup.sh`, now enforced by the binary).

## [0.4.0] - 2026-07-02

### Added

- **Freshness hardening: content fingerprints.** `walden review approve` now records a SHA-256 fingerprint of the approved document body (`approved_fingerprint`) and binds downstream approvals to the upstream's fingerprint (`source_requirements_fingerprint`, `source_design_fingerprint`). Staleness verdicts are decided by fingerprint comparison alone — editing an approved document without re-approval, a missing fingerprint, or a malformed fingerprint all fail closed and block execution with a named cause. Timestamps remain in frontmatter as human-readable context.
- `stale_causes` and `approved_fingerprint` fields on document entries in `status`/`validate` JSON output (additive within `schema_version: v0beta1` — the envelope is unchanged and existing integrations keep working).
- Fingerprint normalization treats task checkbox state as execution progress, not content: completing tasks does not stale the approved plan.

### Changed

- **BREAKING (strict migration):** documents approved by pre-fingerprint versions report stale with cause `approval fingerprint missing`, and execution on them is blocked until migrated. Run `walden reconcile <feature>` once (documents reset to `draft`; task checkboxes are preserved) and re-approve each phase. This is deliberate: a grace mode that trusted fingerprint-less approvals would silently keep the old falsifiable behavior.
- **BREAKING:** `walden task complete-all` on a gate-blocked feature now exits non-zero with the blocker (previously reported "no runnable tasks" with exit 0). CI scripts relying on the old exit code must be updated.
- `walden reconcile` now resets a modified-after-approval document to `draft` (previously `in-review`): changed content is unreviewed content.
- Content-identical re-approval of an upstream document no longer marks downstream documents stale (previously any re-approval staled the chain via timestamps).

### Fixed

- `setup.sh` dev builds now report the full `git describe` version (e.g. `v0.3.0-2-g153f439`) instead of the bare latest tag, so binaries built from a branch are identifiable.

## [0.3.0] - 2026-06-26

### Changed

- JSON output contract advanced from `schema_version: v0alpha1` to `v0beta1` — a maturing-but-not-yet-frozen contract. The envelope shape is unchanged; this signals that integrations can build on it with care, while it may still change before the stable `v1` (which lands at v1.0.0). Match the `v0` prefix rather than the exact string.

## [0.2.0] - 2026-06-25

### Added

- Global `--help`/`-h` flag with an honest, useful usage block: a `Usage:` heading, every command with a one-line description, and the key global flags (`--json`, `--all`, `--phase`).
- OpenCode skill target in `setup.sh` — installs the Walden skill where OpenCode loads it (`~/.config/opencode/skills/`), with an `install-opencode.md` guide.
- GitHub Copilot skill target in `setup.sh`, with an `install-copilot.md` guide.
- Decision Checkpoint Protocol in the spec-drafting skill: it stops at genuine bifurcation points with a `[decision: ...]` marker and records autonomous choices inline as `<!-- assumed: ... -->`, so specs do not silently bake in unreviewed assumptions.

### Changed

- **BREAKING:** Claude Code now installs Walden as a model-invoked Agent Skill at `~/.claude/skills/walden/SKILL.md` instead of a `/walden` slash command. Claude activates the skill by intent; the `/walden` command is removed. `setup.sh` migrates existing installs automatically by deleting the legacy `~/.claude/commands/walden.md` on install and uninstall.
- The CLI usage block is headed `Usage:` instead of the misleading `Planned commands:`, and lists each command with a description plus the key global flags.
- README now leads with a hero image.

### Fixed

- The CI workflow generated by `walden repo init` ran a non-existent `python3 scripts/validate_walden_spec.py` and broke every pull request touching `.walden/**`; it now sets up Go, installs the `walden` CLI, and runs `walden validate <feature> --all --json`.
- The bundled `todo-app-demo` example used the undocumented `argv:` proof keyword; aligned to the canonical `command:` (the parser still accepts both).
- The bootstrapped `lessons.md` header referenced a non-existent `scripts/log_walden_lesson.py`; it now matches the `walden lesson log ...` template, removing the last Python reference from the project.

## [0.1.0] - 2026-04-13

First public release of the Walden OSS core.

### Added

- AC-level coverage enforcement: the validator now verifies that every acceptance criterion (`R*.AC*`) from `requirements.md` is referenced by at least one leaf task.
- Optional `constitution.md` template for project-wide context (tech stack, conventions, key files), bootstrapped by `walden repo init`.
- Skill Phase Router reads `.walden/constitution.md` when present for project-wide context.
- Versioned JSON output envelope with `schema_version: v0alpha1` for all `--json` commands.
- Kubernetes-style structured verification format with `expect_exit` support for negative assertions.
- `walden version [--json]` subcommand reporting build version and schema version.
- Public AI skill bundle at `skill/walden/` with install guides for Claude Code and Codex.
- Documentation pack: `docs/concepts.md`, `docs/workflow.md`, `docs/boundaries.md`, `docs/roadmap.md`.
- Example project at `examples/todo-app-demo/` with shell-safe structured verification.
- `LICENSE` (Apache-2.0), `CONTRIBUTING.md`, `SECURITY.md`.
- GitHub issue templates (bug report, feature request).
- Release workflow for cross-platform binary builds (linux/darwin × amd64/arm64).
- `setup.sh` installer and uninstaller for binary + AI skill.

### Changed

- Task template, skill, and docs now use AC-level IDs (`R1.AC1`) in leaf task `Requirements:` lines instead of parent-only references (`R1`).
- Legacy single-line verification format deprecated — structured `command:` format required for shell-safe execution.
- Project renamed from AndyArch to Walden.

## [v0-alpha.1] - 2026-03-22

### Added

- Core CLI commands: `repo init`, `feature init`, `status`, `validate`, `review open`, `review approve`, `task status`, `task start`, `task complete`, `task complete-all`, `reconcile`, `lesson log`.
- Phase-aware validation with `--all` flag for full-spec strictness.
- Structured argv verification format for shell-safe task proofs.
- `--json` output for machine-readable consumption.
- Embedded repository and spec templates.
- GitHub Actions CI workflow for Go tests.
