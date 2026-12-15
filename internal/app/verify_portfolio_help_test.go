package app

import (
	"bytes"
	"strings"
	"testing"
)

// verifyHelpV0163 is the help that walden v0.16.3 prints for
// `walden verify --help`, taken from that release and not from the command
// catalog. It is the oracle for the lines the run without a feature name
// must not change.
const verifyHelpV0163 = `Usage:
  walden verify <feature> [--all] [--check] [--task <id>] [--json]
      Re-prove completed tasks against the current code and refresh evidence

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

// The two lines of the run without a feature name, as the design fixes them.
const (
	portfolioHelpRun    = "  Without a feature name every feature under .walden/specs is verified in one run, in name order, on one code identity: --all and --check then apply to every feature, and --task needs a feature name.\n"
	portfolioHelpLimits = "  A run without a feature name that becomes contaminated starts no further proof and leaves the rest as it was. It saves each ledger when its feature has finished, so an interrupted run keeps the features it finished.\n"
)

func TestVerifyPortfolioHelp(t *testing.T) {
	// An empty directory: the help needs no repository and no feature.
	t.Chdir(t.TempDir())

	// The help of v0.16.3 with the feature name optional in the syntax and
	// the two lines first among the details, followed by the two lines of
	// the reuse of executions, which came later. Every other line is the
	// one of that release.
	const (
		syntaxBefore = "  walden verify <feature> [--all] [--check] [--task <id>] [--json]\n"
		syntaxAfter  = "  walden verify [<feature>] [--all] [--check] [--task <id>] [--json]\n"
		firstDetail  = "  --task re-proves one completed leaf task for a repair and leaves every other record as it is.\n"
	)
	for _, line := range []string{syntaxBefore, firstDetail} {
		if strings.Count(verifyHelpV0163, line) != 1 {
			t.Fatalf("the recorded help does not hold exactly once the line %q", line)
		}
	}
	want := strings.Replace(verifyHelpV0163, syntaxBefore, syntaxAfter, 1)
	want = strings.Replace(want, firstDetail, portfolioHelpRun+portfolioHelpLimits+reuseHelpRule+reuseHelpExecute+supersededHelpLine+firstDetail, 1)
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
			t.Errorf("verify %s: the help is not the help of v0.16.3 with the feature name optional, the two lines of the run without a name and the two of the reuse, %s", flag, firstDifference(got, want))
		}
	}

	// In the usage of walden the line of verify holds the name in the
	// optional form that the lines of validate, adopt and release check use.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exited %d: %s", code, stderr.String())
	}
	usage := stdout.String()
	const verifyLines = "  verify [<feature>] [--all] [--check] [--task <id>] [--json]\n      Re-prove completed tasks against the current code and refresh evidence\n"
	if strings.Count(usage, verifyLines) != 1 {
		t.Errorf("the usage of walden does not hold exactly once the lines of verify with the feature name optional:\n%s", usage)
	}
	for _, line := range strings.Split(usage, "\n") {
		if strings.HasPrefix(line, "  verify ") && !strings.HasPrefix(line, "  verify [<feature>] ") {
			t.Errorf("the usage of walden holds the line of verify as %q", line)
		}
	}
	for _, other := range []string{"  validate [<feature>] ", "  adopt [<feature>] ", "  release check [<feature>] "} {
		if !strings.Contains(usage, "\n"+other) {
			t.Errorf("the usage of walden does not hold %q, the form the line of verify follows", other)
		}
	}
}
