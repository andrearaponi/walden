package app

import (
	"bytes"
	"strings"
	"testing"
)

// verifyHelpV0170 is the help that walden v0.17.0 prints for
// `walden verify --help`, taken from that release and not from the command
// catalog. It is the oracle for the lines the reuse of executions must not
// change: the texts that fix the help of today gain the lines of the reuse
// with it, so none of them can be.
const verifyHelpV0170 = `Usage:
  walden verify [<feature>] [--all] [--check] [--task <id>] [--json]
      Re-prove completed tasks against the current code and refresh evidence

  Without a feature name every feature under .walden/specs is verified in one run, in name order, on one code identity: --all and --check then apply to every feature, and --task needs a feature name.
  A run without a feature name that becomes contaminated starts no further proof and leaves the rest as it was. It saves each ledger when its feature has finished, so an interrupted run keeps the features it finished.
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
  --all              Re-prove every completed task, not just stale ones, except delivered tasks and passes that await adoption
  --check            Report without persisting evidence
  --json             Emit machine-readable JSON instead of text
  --task <id>        Re-prove one completed task, whatever its state, unless it is delivered
`

// The two lines of the reuse of executions, as the design fixes them.
const (
	reuseHelpRule      = "  A run without a feature name executes a command once: a later step of another task with the same argv takes the result of that execution when it ended within the step's own timeout, and is judged by its own expected exit code and output.\n"
	reuseHelpExecute   = "  The record names the step that executed. A step that repeats one of its own task, a step of a delivery proof and a step whose execution started Walden on the root execute anyway, and a run with a feature name executes every step.\n"
	supersededHelpLine = "  A superseded task (whose referenced defined statements are all superseded or retired by newer approved, fresh specifications) is skipped with or without --all, and --task refuses it.\n"
)

func TestStepReuseHelp(t *testing.T) {
	// An empty directory: the help needs no repository and no feature.
	t.Chdir(t.TempDir())

	// The help of v0.17.0 with the two lines after the line on the
	// contaminated run, followed by the superseded task line.
	if strings.Count(verifyHelpV0170, portfolioHelpLimits) != 1 {
		t.Fatalf("the recorded help does not hold exactly once the line %q", portfolioHelpLimits)
	}
	want := strings.Replace(verifyHelpV0170, portfolioHelpLimits, portfolioHelpLimits+reuseHelpRule+reuseHelpExecute+supersededHelpLine, 1)
	want = ownershipHelpDelta(want)

	for _, flag := range []string{"--help", "-h"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"verify", flag}, &stdout, &stderr); code != 0 {
			t.Fatalf("verify %s exited %d: %s", flag, code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("verify %s wrote to stderr: %q", flag, stderr.String())
		}
		if got := stdout.String(); got != want {
			t.Errorf("verify %s: the help is not the help of v0.17.0 with the two lines of the reuse, %s", flag, firstDifference(got, want))
		}
	}
}
