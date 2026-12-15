# JSON Contract

Every command accepts `--json` and emits one envelope on success and error paths. Parse fields by name, preserve diagnostics, and gate on the process exit code rather than human summary text.

## The envelope

```json
{
  "schema_version": "v0beta1",
  "command": "release-check",
  "ok": false,
  "result": {"summary": "...", "exit_code": 1}
}
```

- `schema_version`: the machine-output contract, independent of document and evidence formats.
- `command`: the invoked command identifier, such as `verify`, `adopt`, or `release-check`.
- `ok`: mirrors the process exit code; the exit code is the primary gate contract.
- `result`: the command-specific payload. Unknown added fields must not cause a permissive verdict.

## Common result fields

| Field | Type | Meaning |
| --- | --- | --- |
| `summary` | string | Human outcome; display, do not parse. |
| `next_action` | string | Suggested next action retaining the selected feature scope. |
| `blockers` | string[] | Blocking reasons with remedies. |
| `warnings` | string[] | Additional observations; never discard them. Known verify policy violations also produce failed outcomes and a nonzero exit. |
| `exit_code` | int | Process exit code. |
| `created_files`, `updated_files`, `changed_files`, `skipped_files` | string[] | Filesystem effects where applicable. |
| `current_phase` | string | Workflow position. |
| `completed_tasks`, `auto_completed` | string[] | Completion effects. |
| `validated_phases`, `skipped_phases` | string[] | Validation scope. |
| `document_schema_version` | string | Supported document schema (`v1alpha1`, reported by `version`). |

## Evidence: one shape, three surfaces

Task evidence views use a shared ordered entry shape. It appears under `result.evidence` for verify/status, `result.adoption.features[].evidence` for adoption planning and executed apply outcomes, and `result.release.features[].evidence` for certification. On-disk storage remains a map keyed by task ID; consumers should prefer the CLI views.

| Entry field | Type | Meaning |
| --- | --- | --- |
| `task_id` | string | Leaf task identifier. |
| `state` | string | `verified`, `delivered`, `superseded`, `stale-spec`, `stale-code`, `failed`, `unattested`, `unrecorded`, or `pending`. |
| `passed` | bool | Accepted outcome in this verify run, or stored record result in a read view. Omitted when no record exists. **Not a substitute for current state/assurance.** |
| `failure` | string | Current verify failure detail, including assertion/policy distinctions. Proof output in it is limited to the last 4096 bytes of the step's combined output, preceded by the number of bytes omitted. |
| `recorded_identity`, `current_identity` | string | Available code identities; absent observations are not proof of equality. |
| `binding` | object | `state`, optional `source`, `effective_fingerprint`, `plan_fingerprint`, `path`, `commit`, `detail`. |
| `code_freshness` | string | `current`, `stale`, or `unavailable`. |
| `execution` | object | `state`, optional `facts`, and `detail`. |
| `gaps` | array | `{kind, message}` for every unmet condition, not just the one winning state precedence. |
| `profile` | object | Recorded diagnostic execution profile. |
| `profile_drift` | array | `{key, recorded, current}` diagnostic differences when probes were run. |
| `profile_legacy` | bool | Recorded profile is absent; this alone does not establish the record's age or execution policy. |
| `elapsed_ms` | integer | Measured proof-attempt duration in adoption apply and in a `verify` run without a feature name; absent from planning, historical read views and a `verify` run with a feature name. |
| `explanation` | object | `evidence status` only: what changed since the record was written. See [Explanations](#explanations-evidence-status---json). |
| `recorded_duration_ms` | integer | `evidence status` only: how long the recorded execution took, the sum of its steps. Omitted when the record has no step or a step without a measurement: absence is never reported as zero. Not `elapsed_ms`, which times a current attempt. |
| `delivery` | bool | `true` when the plan declares the task's proof as a delivery proof. Omitted for a regression proof. |
| `attestation` | object | Present when `state` is `delivered`: `commit`, the commit whose tree the proof passed on, and `sealed`, `true` when adoption wrote the attestation and `false` when an execution did. |
| `superseded_by` | array | Present when `state` is `superseded`: `{kind, by}` entries (`supersedes` or `retires`) naming the approved, fresh specifications whose supported direct links cover all statements referenced by this leaf, sorted by `(by, kind)`. Omitted otherwise. |
| `awaits_adoption` | bool | `true` when the task holds a pass that awaits adoption: a pass of the approved proof with supported execution provenance, recorded before the plan declared the delivery. `walden verify` leaves it alone unless `--task` names its task, and `walden adopt` says whether it can be sealed. Omitted otherwise. |

Binding states are `current`, `reconstructed-equivalent`, `changed`, `unknown`, or `contradictory`. A reconstructed-equivalent binding establishes the same complete proof contract, not historical purity.

Execution assessment states are `supported`, `legacy-unattested`, `unknown`, or `rejected`. When present, `execution.facts` contains:

- `origin`: `complete` or `verify`;
- `policy`: `completion-post-state/v1` or `verify-purity/v1`;
- `assertion_result`: the observed assertion outcome, distinct from policy acceptance;
- `integrity`: `post-state`, `pure`, `mutated`, `contaminated`, or `identity-unavailable`;
- optional `before_code_identity`, `after_code_identity`, `cause_task`, `changed_paths`.

A contaminated command can have `assertion_result: passed` and still produce `passed: false`, `state: failed`. Restoring files does not revive such a record. A pure earlier proof can retain `passed: true` while its current state becomes `stale-code` after a later mutation.

For recorded completed work, failures/known policy violations take precedence over known spec mismatches, then known code changes, then missing assurance (`unattested`), then `verified`. Pending and absent-record states stand apart. Always retain the independent dimensions: `stale-code` can coexist with legacy-unattested provenance.

### Delivery proofs

A leaf task whose plan declares `- Proof: delivery` holds a delivery proof, and its entry carries `delivery: true` on every surface. See [Delivery proofs](../lifecycle.md#delivery-proofs) for what the declaration means.

A record that holds a readable attestation is judged through it, after `pending` and `failed`. The state is `delivered` while the task's definition is the attested one and the statements the attestation names read as they did, and `stale-spec` otherwise. `binding.source` is then `attestation`, and the gaps are `binding-changed` or `binding-contradictory` for the definition and `attested-statements-changed` for the statements. The code identity and the document fingerprints take no part in that reading: `code_freshness` is still reported, may read `stale` on a delivered entry, and no gap goes with it. A record without a readable attestation is judged as any other record, whatever the plan declares.

`delivered` extends the state vocabulary: exhaustive clients must handle it, and it is not `verified`. It says that the proof passed on the tree of `attestation.commit`, not that it passes now.

Other fields for these tasks:

- `verify --json` adds two fields to `result`: `kept`, `{task_id, commit, sealed}` for each delivered task the run did not prove again, and `left_for_adoption`, the ids of the tasks whose recorded pass awaits adoption, plus `superseded`, `{task_id, links}` for each superseded task the run skipped. Each is omitted when empty. None of these tasks has an entry in `result.evidence`, which lists the tasks the run proved. A run without a feature name gives the lists for each feature, in `result.verification.features[]`.
- `task status --json`, `task start --json` and `task complete --json`: `task.proof` is `delivery` for a task that declares it, and omitted for a task that holds a regression proof.
- `release check --json` adds `delivery_only` to each feature, and `adopt --json` adds `sealable_passes`, `sealed_passes` and `unsealed_passes`: see [Certification](#certification-release-check---json) and [Adoption](#adoption-adopt---json).

### Explanations (`evidence status --json`)

`walden evidence status` also says what changed since a record was written. An explanation sits beside the assessment and never feeds it: states, exit statuses and release verdicts are the same with and without it. No other command carries these fields.

`current_tree`, a field of the result beside `evidence`, describes what the current code identity is made of:

| Field | Type | Meaning |
| --- | --- | --- |
| `commit` | string | The commit `HEAD` names. Omitted in a repository without a commit, where every path is `added`. |
| `paths` | array | `{path, kind, untracked}` for each path outside `.walden/` that differs from that commit. `kind` is `changed`, `added` or `removed`; `untracked` is `true` on a path git does not track and omitted otherwise. Omitted when no path differs. Ignored files are not inputs of the identity and are not listed. |

An entry may carry `explanation`, with any of:

| Field | Present when | Content |
| --- | --- | --- |
| `explanation.code` | `code_freshness` is `stale` | `recorded_commit`, and `paths` as `{path, kind}` for every path whose content identity differs between the recorded tree and the current one. Otherwise `unavailable` with a reason code and `detail` with its sentence. |
| `explanation.spec` | an approval changed since the record | `approvals`, any of `requirements`, `design` and `task`. When the requirements changed, `statements` as `{id, kind}` with `kind` `changed` or `removed` for the statements the task named, or `statements_unchanged` set to `true` when none of them changed. Otherwise `unavailable` and `detail`. |
| `explanation.attestation` | the task is a completed delivery task whose recorded pass is no attestation | `unavailable` with a reason code and `detail` with its sentence, which ends with what attests the task: a pass of `walden verify` on a tree without uncommitted changes or, for a pass that awaits adoption, `walden adopt`. |

An explanation is exact or withheld. The reason codes are:

| Reason | Meaning |
| --- | --- |
| `no-commit` | The record keeps no commit: it was written before these facts were kept, in a repository without a commit, or rewritten by a CLI that drops them. |
| `paths-not-kept` | More paths differed from the commit than the recording limit, so the record kept their number alone. |
| `commit-missing` | The recorded commit is not in this repository: rewritten history, a shallow clone, or a commit that was never pushed. |
| `identity-mismatch` | The recorded commit and paths do not rebuild a tree with the recorded code identity. No path is named. |
| `no-statement-fingerprints` | The record keeps no statement fingerprints, or keeps them in a scheme this CLI does not read. |

`explanation.attestation` has reason codes of its own. They are checked in this order, and the first that holds is reported:

| Reason | Meaning |
| --- | --- |
| `no-tree` | The record keeps no commit and no paths, so it does not show whether its tree was committed. |
| `no-commit` | No commit could be read when the proof ran. |
| `uncommitted-paths` | The proof ran on a tree with uncommitted paths; `detail` gives their number. |
| `undeclared-run` | The pass was recorded on a commit by a run that did not read the task's proof as a delivery proof. |

A delivered task carries no `explanation`: that the code and the documents moved on since the delivery is what the state allows. For a task judged through its attestation that reads `stale-spec`, `explanation.spec.statements` compares the statements the attestation holds with the current ones.

Re-proving a task writes a record with the facts available at that moment. Nothing adds them to an existing record: work that is still verified keeps its earlier record until it is re-proven, and `walden verify <feature> --all` re-proves eligible completed tasks, excluding delivered and superseded tasks and passes awaiting adoption.

JSON lists are complete. Text mode applies a display limit of 10 items to each list: the first in order, then the number omitted.

### Ledger format and compatibility

The ledger `.walden/evidence/<feature>.json` now writes schema **`v1alpha2`**, independently of JSON envelope `v0beta1` and document schema `v1alpha1`. It stores step results, approved-chain fingerprints, `task_fingerprint_scheme: walden/task-definition/v2`, code identity, profile, execution facts, `result` and `verified_at`. It stores no derived task state.

A record may also keep four optional groups of facts. The first three explain a stale state later, the fourth says where the result of a step came from, and none of them decides anything: state derivation never reads them. Adoption reads `statements` in one case, to establish that the statements a task names read as they did at a pass it is about to seal.

- `tree`: the `commit` that `HEAD` named when the code identity was captured, with `paths`, a map from each path that differed from that commit to its `mode:blob` entry, or to an empty string when the commit held the path and the working tree did not. Over the recording limit of 100 paths the record keeps `paths_omitted`, their number, instead. No `tree` is written without a commit.
- `statements`: the `scheme`, `walden/statement-block/v1`, and the `fingerprints` of the requirement statements the task names in its `Requirements:` line or in a `covers:` attribute. A fingerprint covers the statement and the lines indented under it, its acceptance check included.
- `duration_ms` on each step: how long that step took.
- `reused_from` on a step: an object with the `feature`, the `task` and the `step`, its position from 1, of the step whose execution the step reused in a run without a feature name. Such a step holds its own command and expected exit code with the exit code and the output digest of that execution, and no `duration_ms`.

These fields are additive within `v1alpha2`, and within `v1alpha3` for a ledger that holds an attestation, and absent on earlier records. An earlier CLI that rewrites a ledger drops them, and the next verification records the first three again. The name of an execution is not recorded again: the record stays a pass on the same tree, and the schema version stays.

A record may hold an `attestation`, and state derivation does read it. It says that the recorded pass of a delivery proof ran on the tree of a commit:

- `commit`: the commit whose tree has the code identity of the record;
- `task_fingerprint`: the task definition it attests;
- `statements`: the `scheme` and the `fingerprints` of the statements the task named, as they read then;
- `sealed`: `true` when adoption wrote the attestation, omitted when an execution did.

A ledger in which at least one record holds an attestation is written as **`v1alpha3`**. Any other ledger is written as `v1alpha2`, as before, and a ledger whose last attestation is gone is written as `v1alpha2` again.

Readers accept older `v1alpha1` or missing-version ledgers. Mixed ledgers preserve untouched legacy records; a new container version does not upgrade their assurance. Read-time recovery can use fingerprint-bound local plan snapshots but cannot infer execution policy from a timestamp, profile or CLI version label. Unsupported/corrupt ledgers fail read operations rather than becoming empty evidence.

Older binaries reject `v1alpha2`, and releases before delivery proofs reject `v1alpha3`, naming the version: a CLI that does not know delivery proofs cannot prove a delivery again and replace its attestation. Retain the ledger and use a compatible reader; do not delete, downgrade or backfill execution facts to satisfy an older binary. The addition of `unattested` extends the documented string vocabulary: exhaustive clients must handle it, and unknown future values must not be treated as verified.

## Scope

Scope is reported at `result.scope` for verify, `result.adoption.scope` for adoption, and `result.release.scope` for certification:

```json
{
  "kind": "feature",
  "features": ["user-auth"],
  "guarantee": "walden/evidence-integrity/v2"
}
```

`kind` is `feature` for a named selection, `portfolio` for an unqualified portfolio request, or `task` for `verify --task`, which adds the selected id in `tasks`, a field every other scope omits. `verify` reports `portfolio` for a run without a feature name, with every feature of the root in `features`. Feature names are sorted. A selected-task pass says nothing about the other tasks, and `warnings` names those not verified. A selected-feature pass is not a repository-wide certificate; the kernel does not silently remove features based on age, guessed obsolescence or missing fingerprints.

## Portfolio verification (`verify --json`)

`walden verify` without a feature name reports its run under `result.verification`. A run with a feature name gains none of these fields: it keeps reporting its tasks in `result.evidence`, `result.kept` and `result.left_for_adoption`, which a run without a feature name leaves out. A run with a feature name reports no `reused`, because it executes every step.

| Field | Type | Meaning |
| --- | --- | --- |
| `verification.elapsed_ms` | integer | Measured duration of the run. |
| `verification.features[]` | list | Every feature of the portfolio, in name order. |
| `…features[].feature` | string | Its name. |
| `…features[].outcome` | string | `proven`, `failed`, `nothing-to-verify`, `blocked` or `not-run`. |
| `…features[].reason` | string | What blocks a blocked feature. Absent otherwise. |
| `…features[].evidence[]` | list | Each task proven again: the entry a named run gives, with `elapsed_ms`. Absent when no proof of the feature ran. |
| `…features[].evidence[].reused[]` | list | The steps of the task that took the result of an earlier execution instead of starting their command: `step`, the position of the step in the proof of its task, and `from`, the `feature`, `task` and `step` that executed. Absent when every step of the task executed. |
| `…features[].skipped` | integer | Tasks skipped as verified. `0` for a feature the run did not select in. |
| `…features[].not_run[]` | list of strings | Selected tasks whose proof was not started. A proof whose steps reused executions counts as started. Absent when every selected proof ran. |
| `…features[].kept[]`, `…features[].left_for_adoption[]` | lists | As `result.kept` and `result.left_for_adoption` of a named run. |
| `…features[].superseded[]` | list | As `result.superseded` of a named run (`{task_id, links}`, omitted when empty). |
| `…features[].evidence_persisted` | boolean | `true` when the ledger was saved, `false` when it could not be. Absent when nothing was to be saved, as with `--check`. |
| `…features[].elapsed_ms` | integer | Measured duration of the feature. Present when a proof of it ran. |
| `verification.reused_steps` | integer | Steps that took the result of an execution made for an earlier task of the run. `0` when every step executed. |
| `verification.contamination` | object | `feature`, `task`, `cause` and `paths` of the first contamination. Absent in a run that stayed pure. |

The outcome of a feature is one of five. `proven`: every proof the run selected in the feature ran and was accepted, and there was at least one. A proof whose steps reused executions counts as a proof that ran. `nothing-to-verify`: the run reached the feature and selected no task in it. `failed`: a proof of the feature ran and was not accepted. `blocked`: the feature could not be verified for a cause that is not the result of a proof, given in `reason`: the error a run with its name gives, or the ledger that could not be saved, with `evidence_persisted: false`. `not-run`: the run ended before it reached the feature, or before it had run every proof it selected in it. Where two apply, the first of `blocked`, `failed` and `not-run` holds. The exit code is `0` when every feature is `proven` or `nothing-to-verify`, and `1` otherwise.

`contamination.cause` is `proof-changed-tree` when the proof of the task changed the tree, `tree-changed-before-proof` when the tree was found changed before the proof of the task, which was not started, and `identity-unavailable` when a code identity that the proof of the task needed could not be captured; the last has no `paths`. A contaminated run starts no further proof: the features it did not finish are `not-run`, the records of the tasks it did not run are as they were, and one warning names the contamination.

`result.warnings` holds each warning of a feature with the name of the feature in front, the removal of orphaned entries included. `result.scope.kind` is `portfolio`. Durations are measured intervals in integer milliseconds, reported for the run, for each feature whose proofs ran and for each proof: a task that was skipped, kept, left or not run has none, and none of the three reaches a ledger, which keeps the step durations of each record as before. JSON mode emits one envelope and no progress line. Example excerpt of a run that a proof of the first feature contaminated (binding, profile and execution fields omitted):

```json
{
  "elapsed_ms": 147,
  "features": [
    {
      "feature": "billing",
      "outcome": "failed",
      "evidence": [
        {"task_id": "1.1", "state": "stale-code", "passed": true, "elapsed_ms": 3},
        {"task_id": "1.2", "state": "failed", "passed": false, "failure": "verification policy: working tree changed while task 1.2 proof ran: modified paths: src.txt", "elapsed_ms": 3}
      ],
      "skipped": 0,
      "not_run": ["1.3"],
      "evidence_persisted": true,
      "elapsed_ms": 147
    },
    {"feature": "checkout", "outcome": "not-run", "skipped": 0},
    {"feature": "search", "outcome": "not-run", "skipped": 0}
  ],
  "reused_steps": 0,
  "contamination": {
    "feature": "billing",
    "task": "1.2",
    "cause": "proof-changed-tree",
    "paths": ["src.txt"]
  }
}
```

The first task was accepted and reads `stale-code`: its record holds for the tree the run started from, which the second proof changed.

## Certification (`release check --json`)

- `result.completion`: `complete`, `with-pending`, or `with-waivers`, on successful and blocked verdicts alike.
- `result.certified_commit`: the captured commit, where available. In non-strict mode it is **not** a claim that local spec/evidence metadata is committed.
- `result.release`: `releasable`, `strict`, `scope`, `features`, and `worktree`.
- `release.features[].criteria[]`: the existing `chain`, `validation`, `decisions`, and `evidence` names, with `passed` and optional `blockers`.
- `release.features[].pending`: pending task IDs; `evidence` carries the shared assessment entries.
- `release.features[].delivery_only`: the statements that only delivery proofs cover, in requirements order. Once those tasks are delivered, nothing proves these statements again. Omitted when there is none.
- `release.worktree`: `blockers`, `walden_dirty`, `git_skipped`, plus `input_binding` and optional `inputs`.
- `release.repository_warnings`: optional, additive repository-level notes such as a due contract consolidation. They never change `releasable`, blockers, completion or the exit code.

`input_binding` is `not-requested` in non-strict mode, or `matched`/`blocked` in strict mode. Each `inputs[]` entry names `path`, `state`, and optional `detail`. States include `matched`, `matched-absent`, `missing`, `different`, `unreadable`, `unavailable`, and `unsupported-kind`.

Strict binding compares the exact consumed spec/evidence snapshot with one commit, independently of clean-status or ignore rules. An unqualified request also compares the feature inventory. Equal ledger absence is legitimate for a wholly pending waived plan, not completed work. Other worktree blockers can reject a verdict even when selected inputs match.

`result.waiver`, when applicable, contains `{reason, tasks}` with feature-qualified task IDs. It waives pending scope only, not legacy assurance, known failures, or strict input binding. The archived envelope preserves that decision.

A `delivered` entry satisfies the `evidence` criterion: it adds no blocker and is reported with `state: delivered` and its `attestation`, never as `verified`. A releasable verdict states the number of delivered tasks in `summary`. A pending delivery task blocks and is waived as any pending task.

A `superseded` entry also satisfies the `evidence` criterion without blocking or counting as pending: it is reported with `state: superseded` and `superseded_by`, never as `verified`, a releasable verdict states the number of superseded tasks in `summary`, and `--strict` binds even indirect and rejected declarers' requirements. A hidden committed declaration affecting ownership can block a named check. Without an independent owner reachable without returning to the target feature, the obligation follows ordinary evidence rules. `result.warnings` identifies refused obligations, even on a passing verdict.

The criterion names and producer/judge split remain stable. Hardened identity, purity and committed-input enforcement intentionally reject the former false positives; compatibility must never turn a missing guarantee into a pass.

## Adoption (`adopt --json`)

`result.adoption` contains `apply`, `scope`, and `features`. Feature classes remain `backfill`, `re-prove`, `complete`, and `blocked`:

- plan: `sealable_docs`, `reprove_count`, `sealable_passes`, and per-task `evidence` assessments;
- apply: `sealed_docs`, `verified`, `failed`, `skipped`, `sealed_passes`, plus observed task details;
- both: `unsealed_passes`;
- `reason`: a blocker or feature-level apply error.

Planning executes no proof or environment probe. `complete` means nothing to adopt, not that every planned feature task is complete. Apply executes only its explicit scope and exits `1` for failures, blocked selections or errors, retaining the partition. Technical classes do not decide current business applicability.

A link without a fingerprint whose recorded upstream approval time differs from the upstream's gives its feature the class `blocked`, with the cause in `reason`. A sealed link whose times differ does not change the class: plan and apply name it in `result.warnings`, with the feature in front. See [Sealed links that record another approval](../adoption.md#sealed-links-that-record-another-approval).

`sealable_passes` and `sealed_passes` are `{task_id, commit}`: the recorded pass of a completed delivery task, written before the plan declared the delivery, with the commit that holds the tree the pass ran on. The plan lists what apply can seal as an attestation; apply lists what it sealed, without executing the proof. `unsealed_passes` are `{task_id, reason, detail}` for the passes left as they were: `reason` is `no-provenance`, `proof-changed`, `statements-unknown` or `no-commit`, and `detail` ends with what proves the task again. The three lists are omitted when empty.

A feature with a pass to seal has class `backfill`. A feature whose only open work is a pass left unsealed for `statements-unknown` or `no-commit` has class `re-prove` with no task to re-prove: apply executes nothing for it, and `walden verify <feature> --task <id>` proves the task again. A task whose pass awaits adoption is counted neither in `reprove_count` nor in the workload, and a pass left unsealed does not change the exit code.

### Workload

`result.adoption.workload` sums available feature workloads. `assessed_tasks` counts completed tasks selected for re-proving; `assessed_steps` counts their declared command steps, not tests or expanded shell processes. A supported legacy proof counts as one step. `unassessed_features` lists blocked features in the selected scope; their unknown work does not silently become zero. Example:

```json
{
  "assessed_tasks": 2,
  "assessed_steps": 5,
  "unassessed_features": ["blocked-feature"]
}
```

Each `features[].workload` has `available`. Known zero retains explicit `tasks` and `steps`:

```json
{
  "available": true,
  "tasks": 0,
  "steps": 0
}
```

Unavailable work omits both numbers and includes its reason:

```json
{
  "available": false,
  "reason": "tasks assessment unavailable: malformed proof"
}
```

An absent or unapproved task plan contributes zero to the existing adoption selection, not a claim of product completeness. Workloads in apply describe its initial plan. The verifier still selects against the current state when each feature begins; counts are neither a frozen schedule nor execution authorization.

### Executed work and time

The paths below are inside `result.adoption`, except the explicitly named warnings field:

| Field | Meaning |
| --- | --- |
| `elapsed_ms` | Apply-operation elapsed time, including planning; absent on read-only planning. |
| `features[].elapsed_ms` | Time processing that feature, including sealing, verification and saving. |
| `features[].evidence` | Only actual attempted-task outcomes in apply, using the shared evidence shape; historical assessments in plan. |
| `features[].evidence[].elapsed_ms` | Time in the attempted proof steps, including runner wait/timeout cleanup, excluding progress rendering, probes and identity capture. |
| `features[].evidence_persisted` | Present only when the verifier attempted a ledger write: true after success, false after failure. A pruning-only write does not imply a proof execution. |
| `features[].reason` | Feature-level blocker/error, separate from individual `evidence[].failure` diagnoses. |
| `result.warnings` | Feature-qualified warnings: the reports on sealed links whose times differ, then the verifier's, including run-contamination diagnostics. |

Durations are measured monotonic intervals in integer milliseconds, not an ETA or historical estimate. Enclosing intervals are not sums of nested measurements. Measured zero remains present; skipped tasks have no new outcome or duration. No duration, raw-output tail or new diagnostic sidecar is stored in the ledger.

Each outcome retains the verifier's diagnosis and final feature-level assessment. `passed` is an accepted execution, not a substitute for `state`, `execution.facts.assertion_result` or `execution.facts.integrity`. A pure prefix can retain `passed: true` with `state: stale-code`. A later feature can still invalidate earlier code freshness; this is not a new repository-wide release verdict.

The legacy `verified`/`failed` identifier partitions keep their accounting for features whose verification returned normally. If a late save fails, the feature still reports its observed outcomes but they are not added to those partitions. An in-memory accepted result is not durable evidence. Example excerpt (binding/profile fields omitted):

```json
{
  "feature": "sample",
  "class": "re-prove",
  "reason": "persist refreshed evidence: write failed",
  "evidence_persisted": false,
  "evidence": [
    {
      "task_id": "1",
      "state": "verified",
      "passed": true,
      "elapsed_ms": 125
    }
  ]
}
```

An entry failure creates no task result. A fatal planning error after apply begins can carry invocation time without a scope or workload; argument errors before apply begins carry no invented timing. JSON mode emits one final envelope without text progress on stdout. Existing stderr warnings retain their behavior.

All additions remain optional for consumers of older compatible CLIs: missing fields are not zero measurements or proof of success. Diagnostics may contain existing verifier command output; there is no automatic redaction or log capture. Document/evidence formats and assurance semantics are unchanged.

## Consolidation (`consolidate --json`)

`walden consolidate` (and `consolidate start`, `open`, `approve`, with command names `consolidate`, `consolidate-start`, `consolidate-open`, `consolidate-approve`) reports `result.consolidation`. `status --json` carries the same object without the report-only fields; a consolidation problem never changes the status exit code or its other fields.

| Field | Type | Meaning |
| --- | --- | --- |
| `tracking` | string | `not-started`, `tracking`, or `unknown`. |
| `pending` | array | `{feature, kind}` with kind `new`, `revised`, or `removed`. |
| `backlog` | string[] | Features recorded at start and not yet consolidated. |
| `unconsolidated` | int | Approved features while tracking has not started. |
| `threshold` | string | `none`, `suggested` (two pending), or `due` (three or more). |
| `view` | string | `absent`, `draft`, `in-review`, `approved`, or `stale`. |
| `problem`, `remedy` | string | Present when `tracking` is `unknown`. |
| `scope` | array | Report only: `{feature, pending, hub_only, links}`; `links[]` are `{kind, feature, path}` with kind `cited-by`, `cites`, or `shared-file`. |
| `hubs` | array | Report only: `{path, features}` for files cited by at least five features. |
| `findings` | array | Report only: `{kind, feature, id, subject, message}` with kind `missing-file`, `dangling-reference`, `reserved-reuse`, `view-mismatch`, `coherence-review`, or `statement-link`. Advisory, except that `consolidate open` and `consolidate approve` refuse while `view-mismatch` or `coherence-review` findings remain. |
| `identifiers` | object | Report only: defined criterion, NFR and constraint identifiers per scoped feature. |
| `comparisons` | array | Report only: per pending feature `{feature, kind, statements, linked}`. `statements[]` are `{id, text, mark, previous}` with mark `added`, `changed`, `unchanged`, `unverified` (recorded without text) or `removed` (with the recorded text); `previous` carries the recorded text of a `changed` statement and is omitted otherwise. `linked[]` are `{feature, hub_only, links}` without `statements`. |
| `linked_statements` | object | Report only: `{feature: [{id, text}]}` listing each non-pending, non-hub linked feature once with its current active statements in definition order. Linked features that are themselves pending appear only in `comparisons`; hub-only features are omitted. Omitted when empty. |
| `statement_links` | array | Report only: effective declared statement links (refused transfers appear in findings instead) touching the review scope, `{kind, source, target_feature, target_id}` with kind `qualifies`, `supersedes`, or `retires`, sorted by `(target_feature, target_id, source, kind)`. Omitted when empty. |

Warnings about a suggested or due consolidation, a stale view or an unknown state appear in `result.warnings` of `status` and the report; `feature init` adds only the due warning, and `release check` uses `release.repository_warnings`.

### Migrating linked statements

**Breaking change in v0.19.0:** `walden consolidate --json` removed `comparisons[].linked[].statements` under `result.consolidation`. Both layouts report `schema_version: v0beta1`. A v0.18.0 reader can therefore parse a v0.19.0 or v0.20.0 report successfully and silently lose every linked text. The separate `statement_links` field added in v0.20.0 describes declarations, not statement texts.

To read either layout, index `result.consolidation.comparisons` by `feature` once. For each `linked[]` entry, keep its `links` (the reasons for this connection) and use **the entry's `feature`** as the lookup key:

1. If `hub_only: true`, return no texts for this connection. It exists only through files cited by at least five features. Do this even if another comparison links directly to the same feature and its texts appear elsewhere. An absent `hub_only` means false.
2. If the entry has inline `statements` (v0.18.0), read those.
3. If the target is pending, use its own comparison's `statements`. Skip `mark: "removed"`; use `text`, never `previous`. A removed feature has no active texts.
4. Otherwise read `result.consolidation.linked_statements[feature]`. Many comparisons can share this one list. The map is omitted when empty, so its absence does **not** identify the old format. If neither source supplies texts, do not invent any.

These excerpts show the same fields of `result.consolidation` before and after the move. Both `booking` and `hours` link to `rates`. For `booking`'s link to the pending `hours`, the only active text is “The system SHALL open at nine.”

#### v0.18.0

```json
{
  "comparisons": [
    {
      "feature": "booking", "kind": "new",
      "statements": [{"id": "R1.AC1", "text": "The system SHALL reserve seats.", "mark": "added"}],
      "linked": [
        {"feature": "hours", "links": [{"kind": "cited-by", "feature": "booking"}],
         "statements": [{"id": "R1.AC1", "text": "The system SHALL open at nine."}]},
        {"feature": "rates", "links": [{"kind": "cited-by", "feature": "booking"}],
         "statements": [{"id": "R1.AC1", "text": "The system SHALL show prices."}]}
      ]
    },
    {
      "feature": "hours", "kind": "revised",
      "statements": [
        {"id": "R1.AC1", "text": "The system SHALL open at nine.", "mark": "changed", "previous": "The system SHALL open at ten."},
        {"id": "R1.AC2", "text": "The system SHALL close at six.", "mark": "removed"}
      ],
      "linked": [
        {"feature": "booking", "links": [{"kind": "cites", "feature": "hours"}],
         "statements": [{"id": "R1.AC1", "text": "The system SHALL reserve seats."}]},
        {"feature": "rates", "links": [{"kind": "cited-by", "feature": "hours"}],
         "statements": [{"id": "R1.AC1", "text": "The system SHALL show prices."}]}
      ]
    }
  ]
}
```

#### v0.19.0 and v0.20.0

```json
{
  "comparisons": [
    {
      "feature": "booking", "kind": "new",
      "statements": [{"id": "R1.AC1", "text": "The system SHALL reserve seats.", "mark": "added"}],
      "linked": [
        {"feature": "hours", "links": [{"kind": "cited-by", "feature": "booking"}]},
        {"feature": "rates", "links": [{"kind": "cited-by", "feature": "booking"}]}
      ]
    },
    {
      "feature": "hours", "kind": "revised",
      "statements": [
        {"id": "R1.AC1", "text": "The system SHALL open at nine.", "mark": "changed", "previous": "The system SHALL open at ten."},
        {"id": "R1.AC2", "text": "The system SHALL close at six.", "mark": "removed"}
      ],
      "linked": [
        {"feature": "booking", "links": [{"kind": "cites", "feature": "hours"}]},
        {"feature": "rates", "links": [{"kind": "cited-by", "feature": "hours"}]}
      ]
    }
  ],
  "linked_statements": {
    "rates": [{"id": "R1.AC1", "text": "The system SHALL show prices."}]
  }
}
```

## Trace (`trace --json`)

`walden trace <feature> --json` reports `result.trace`: the statements of the feature with the proof steps that cover them, the leaves of its plan and the holes. No other command sets the block. `result.summary` states the number of statements and of holes, the holes by kind.

| Field | Type | Meaning |
| --- | --- | --- |
| `feature` | string | The feature the trace reads. |
| `statements` | array | One entry for each listed statement: every acceptance criterion in the order of the requirements, then the non-functional requirements and the constraints that a leaf names or a step covers. |
| `leaves` | array | Every leaf task of the plan, in plan order. |
| `holes` | array | The holes, by kind: `unnamed`, then `uncovered`, then `not-standing`. |

A statement:

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | string | The identifier of the statement. |
| `kind` | string | `criterion`, `nfr` or `constraint`. |
| `named_by` | string[] | The leaf tasks whose `Requirements` line names the statement; empty when none does. |
| `proofs` | array | The proof steps whose `covers` lists the statement; empty when none does. |
| `links` | array | Optional (omitted when empty): effective incoming statement links (a refusal alone leaves ordinary holes intact) from other approved, fresh specifications, `{kind, by}` with kind `qualifies`, `supersedes`, or `retires`, sorted by `(by, kind)`. |

A proof step:

| Field | Type | Meaning |
| --- | --- | --- |
| `task_id` | string | The leaf task the step belongs to. |
| `step` | int | The position of the step in that leaf, from 1. |
| `command` | string[] | The whole command, as the plan declares it. |
| `delivery` | bool | Present and true when the leaf declares a delivery proof. |
| `state` | string | The evidence state of the leaf, as `release check` derives it. |

A leaf:

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | string | The identifier of the leaf task. |
| `design_refs` | string[] | The references of its `Design` line as the plan writes them. They are not resolved against the design. |
| `delivery` | bool | Present and true when the leaf declares a delivery proof. |
| `state` | string | The evidence state of the leaf. |

A hole:

| Field | Type | Meaning |
| --- | --- | --- |
| `kind` | string | `unnamed`: no leaf names the criterion. `uncovered`: a leaf names it and no proof step covers it. `not-standing`: a step covers the statement on a leaf that is neither `verified` nor `delivered`. |
| `statement` | string | The identifier of the statement. |
| `named_by` | string[] | The leaves that name the statement, present when there are any. |
| `task_id`, `step`, `state` | string, int, string | For `not-standing`: the leaf, the step and the state of the leaf. |

The lists are always arrays. The holes of the first two kinds are the criteria `walden validate` judges: `unnamed` are the ones it fails a plan on, `uncovered` the ones it lists under `coverage.proof_reference_coverage`. A trace judges nothing: holes do not change the exit code.

## Error paths and stability

Errors use the same envelope with `ok: false`, a diagnostic summary and `exit_code: 1`; there is no separate error format. A successful status/plan read is not a certification verdict merely because its process exits zero.

Changes within `v0beta1` must be additive: preserve existing field names and types. The [v0.19.0 move of linked statements](#migrating-linked-statements) was a breaking exception, not a precedent. Future breaking changes require a schema bump and a changelog entry. Treat unknown fields as additions and unknown assurance/state values fail-closed. Human strings are not a parsing contract. At CLI v1.0.0 the output schema will move to `v1` with a documented migration guide.
