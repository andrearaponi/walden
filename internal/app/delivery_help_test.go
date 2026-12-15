package app

import (
	"bytes"
	"testing"
)

// The whole help of the four commands that say how delivery proofs are
// treated: the text walden v0.14.5 prints for each, with the sentences and
// the flag descriptions the design of proof kinds fixes. The text is stated
// here and not read from the command catalog, so a stray line fails too.
// The help of adopt opens with the two sentences on the approval time a link
// records, which came later: a change to that help changes this text too.

const deliveryVerifyHelp = `Usage:
  walden verify [<feature>] [--all] [--check] [--task <id>] [--json]
      Re-prove completed tasks against the current code and refresh evidence

  Without a feature name every feature under .walden/specs is verified in one run, in name order, on one code identity: --all and --check then apply to every feature, and --task needs a feature name.
  A run without a feature name that becomes contaminated starts no further proof and leaves the rest as it was. It saves each ledger when its feature has finished, so an interrupted run keeps the features it finished.
  A run without a feature name executes a command once: a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout, and is judged by its own expected exit code and output.
  The record names the step that executed. A step that repeats one of its own task, a step of a delivery proof and a step whose execution started Walden on the root execute anyway, and a run with a feature name executes every step.
  A superseded task is skipped with or without --all, and --task refuses it. Every referenced statement must transfer to an independent owner: an approved, fresh declarer that can reach a live criterion without returning to the target feature. Otherwise ordinary proof selection applies.
  --task re-proves one completed leaf task for a repair and leaves every other record as it is.
  Refused, running nothing, with --all, when repeated or empty, or for an id that is not a completed leaf task.
  It proves nothing about the feature: release check still judges every task, so finish with walden verify <feature>.
  A proof that passes while go test ran no test warns and keeps its exit code: assert the test by name with -v and expect_output.
  A delivered task is not proven again, with or without --all, and --task refuses it.
  On a tree without uncommitted changes outside .walden/, a run without --task also proves each completed delivery task that holds neither an attestation nor a pass that awaits adoption, and a pass attests it.
  A recorded pass that awaits adoption, recorded before the plan declared the delivery, is left for walden adopt <feature>; only --task proves its task again.
  Refused, running nothing, when a proof step started the command and the command would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>.
  A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL.
  A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts.

Flags:
  --all              Re-prove every completed task except delivered or superseded tasks and passes that await adoption
  --check            Report without persisting evidence
  --json             Emit machine-readable JSON instead of text
  --task <id>        Re-prove one completed task unless delivered or superseded
`

const deliveryAdoptHelp = `Usage:
  walden adopt [<feature>] [--apply] [--json]
      Plan or apply brownfield adoption: seal recorded approvals, re-prove unrecorded work

  A document approved before fingerprints blocks its feature when the upstream approval time it records differs from the upstream's: nothing in that feature is sealed; run walden reconcile <feature> and approve again.
  The plan warns when a sealed document records an upstream approval time that differs from the upstream's: the upstream was approved again without a change, or a backfill by v0.10.0 to v0.15.2 joined them without a review.
  --apply seals as an attestation the recorded pass of a completed delivery task, without executing its proof, when the pass was recorded before the plan declared the delivery; the plan names each pass it can seal with the commit that holds its tree.
  A pass is left unsealed when its execution provenance is not supported or its proof differs from the approved one in more than the declaration: --apply proves its task again.
  A pass is also left unsealed when no commit among the last 200 reachable from HEAD holds its tree, or when its statements cannot be shown to read as they did: the pass stays, and walden verify <feature> --task <id> proves its task again.
  --apply is refused, running nothing, when a proof step started the command and it would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>.
  A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL.
  A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts.

Flags:
  --apply            Execute the plan: seal absent fingerprints and recorded delivery passes, re-prove evidence
  --json             Emit machine-readable JSON instead of text
`

const deliveryReleaseCheckHelp = `Usage:
  walden release check [<feature>] [--strict] [--allow-pending --reason <text>] [--json]
      Certify the repository (or one feature) as releasable: chain, validation, decisions, evidence, worktree

  A delivered task satisfies the evidence criterion without being proven again: the verdict lists it with the commit it was attested on, and a releasable verdict states the number of delivered tasks in its summary.
  For each feature the verdict lists the statements that only delivery proofs cover.
  A superseded task satisfies the evidence criterion without blocking or being counted as pending: a releasable verdict states the number of superseded tasks in its summary, and --strict binds requirements.md for indirect and rejected declarers too. Without an independent owner reachable without returning to the target feature, ordinary evidence rules apply.

Flags:
  --strict           Also require committed .walden/ state (final certification)
  --allow-pending    Waive pending tasks for this verdict; requires --reason
  --json             Emit machine-readable JSON instead of text
  --reason <text>    The recorded justification for waiving pending tasks
`

func TestDeliveryHelp(t *testing.T) {
	// An empty directory: the help needs no repository and no feature.
	t.Chdir(t.TempDir())

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"verify", []string{"verify"}, deliveryVerifyHelp},
		{"adopt", []string{"adopt"}, deliveryAdoptHelp},
		{"release-check", []string{"release", "check"}, deliveryReleaseCheckHelp},
		{"evidence-status", []string{"evidence", "status"}, evidenceStatusHelp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, flag := range []string{"--help", "-h"} {
				var stdout, stderr bytes.Buffer
				if code := Run(append(append([]string{}, tc.args...), flag), &stdout, &stderr); code != 0 {
					t.Fatalf("%v %s exited %d: %s", tc.args, flag, code, stderr.String())
				}
				if stderr.Len() != 0 {
					t.Errorf("%v %s wrote to stderr: %q", tc.args, flag, stderr.String())
				}
				if got := stdout.String(); got != tc.want {
					t.Errorf("%v %s: the help is not the text the design fixes, %s", tc.args, flag, firstDifference(got, tc.want))
				}
			}
		})
	}
}
