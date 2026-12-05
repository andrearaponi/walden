package app

import (
	"bytes"
	"strings"
	"testing"
)

// The sentences the design of proof containment fixes for the help of the
// five commands that run proofs or probes. They are stated here and not read
// from the command catalog.
const (
	helpSelfProofRefused = "Refused, running nothing, when a proof step started the command and the command would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>."
	helpApplyRefused     = "--apply is refused, running nothing, when a proof step started the command and it would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>."
	helpStop             = "A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL."
	helpStopLimits       = "A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts."
	helpProbeRefused     = "Refused, running nothing, when an environment probe of the same repository started the command, which would run the probe again: remove the Walden command from the probe in .walden/environment.md."
)

// The whole help of the two task commands: the text walden v0.16.1 prints
// for each, with the three sentences after the one it has. The help of
// verify, adopt and evidence status is pinned whole in deliveryVerifyHelp,
// deliveryAdoptHelp and evidenceStatusHelp.
const taskCompleteHelp = `Usage:
  walden task complete <feature> <task-id> [--json]
      Run a task's proofs and mark it complete

  A proof that passes while go test ran no test warns and keeps its exit code: assert the test by name with -v and expect_output.
  Refused, running nothing, when a proof step started the command and the command would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>.
  A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL.
  A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts.

Flags:
  --json             Emit machine-readable JSON instead of text
`

const taskCompleteAllHelp = `Usage:
  walden task complete-all <feature> [--json]
      Complete all runnable tasks in order

  A proof that passes while go test ran no test warns and keeps its exit code: assert the test by name with -v and expect_output.
  Refused, running nothing, when a proof step started the command and the command would run the proof of that step's task again: in the plan, remove the step or narrow it to walden verify <feature> --task <another task>.
  A timeout, or SIGINT, SIGTERM or SIGHUP sent to Walden, stops the running step and the proofs of the Walden commands it started: SIGTERM to its process group, then SIGKILL.
  A Walden killed outright leaves its proof running, and a step that clears its environment hides the running proofs from the Walden commands it starts.

Flags:
  --json             Emit machine-readable JSON instead of text
`

func TestContainmentHelp(t *testing.T) {
	// An empty directory: the help needs no repository and no feature.
	t.Chdir(t.TempDir())

	helpOf := func(t *testing.T, path string, flag string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(append(strings.Fields(path), flag), &stdout, &stderr); code != 0 {
			t.Fatalf("%s %s exited %d: %s", path, flag, code, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("%s %s wrote to stderr: %q", path, flag, stderr.String())
		}
		return stdout.String()
	}

	// The sentences each command gains, in the order the design gives them.
	// whole is the whole help, where this file states it.
	gained := []struct {
		path  string
		lines []string
		whole string
	}{
		{"task complete", []string{helpSelfProofRefused, helpStop, helpStopLimits}, taskCompleteHelp},
		{"task complete-all", []string{helpSelfProofRefused, helpStop, helpStopLimits}, taskCompleteAllHelp},
		{"verify", []string{helpSelfProofRefused, helpStop, helpStopLimits}, ""},
		{"adopt", []string{helpApplyRefused, helpStop, helpStopLimits}, ""},
		{"evidence status", []string{helpProbeRefused}, ""},
	}
	every := []string{helpSelfProofRefused, helpApplyRefused, helpStop, helpStopLimits, helpProbeRefused}

	for _, tc := range gained {
		t.Run(tc.path, func(t *testing.T) {
			for _, flag := range []string{"--help", "-h"} {
				help := helpOf(t, tc.path, flag)

				// The sentences are the last of the details, which end where
				// the flags begin.
				details, _, found := strings.Cut(help, "\n\nFlags:\n")
				if !found {
					t.Fatalf("%s %s: the help has no flags after its details:\n%s", tc.path, flag, help)
				}
				if want := "\n  " + strings.Join(tc.lines, "\n  "); !strings.HasSuffix(details, want) {
					t.Errorf("%s %s: the details do not end with the sentences the design fixes:\n%s", tc.path, flag, details)
				}
				// Each once, and none that belongs to another command.
				for _, line := range every {
					want := 0
					for _, own := range tc.lines {
						if own == line {
							want = 1
						}
					}
					if got := strings.Count(help, line); got != want {
						t.Errorf("%s %s: the help holds %d time(s), want %d, the sentence %q", tc.path, flag, got, want, line)
					}
				}
				if tc.whole != "" && help != tc.whole {
					t.Errorf("%s %s: the help is not the text the design fixes, %s", tc.path, flag, firstDifference(help, tc.whole))
				}
			}
		})
	}

	// What each sentence says, in the words of the criteria: a sentence that
	// lost one of them no longer states its criterion.
	for name, tc := range map[string]struct {
		line  string
		terms []string
	}{
		"when a command is refused and what to change": {helpSelfProofRefused, []string{"Refused", "running nothing", "a proof step started the command", "the proof of that step's task again", "remove the step", "narrow it", "--task <another task>"}},
		"the same for adopt, under --apply":            {helpApplyRefused, []string{"--apply is refused", "running nothing", "a proof step started the command", "the proof of that step's task again", "remove the step", "narrow it", "--task <another task>"}},
		"what stops a running proof":                   {helpStop, []string{"A timeout", "SIGINT", "SIGTERM", "SIGHUP", "stops the running step", "the proofs of the Walden commands it started", "SIGTERM to its process group, then SIGKILL"}},
		"what does not":                                {helpStopLimits, []string{"killed outright leaves its proof running", "clears its environment hides the running proofs"}},
		"when evidence status is refused":              {helpProbeRefused, []string{"Refused", "running nothing", "an environment probe of the same repository started the command", "remove the Walden command from the probe", ".walden/environment.md"}},
	} {
		for _, term := range tc.terms {
			if !strings.Contains(tc.line, term) {
				t.Errorf("%s: the sentence does not say %q: %s", name, term, tc.line)
			}
		}
	}

	// No other command runs a proof or a probe: none says it is refused or
	// what stops it.
	t.Run("no other command", func(t *testing.T) {
		gains := map[string]bool{}
		for _, tc := range gained {
			gains[tc.path] = true
		}
		others := 0
		for _, spec := range commandRegistry {
			for _, leaf := range spec.leaves() {
				if gains[leaf.Path] {
					continue
				}
				others++
				help := helpOf(t, leaf.Path, "--help")
				for _, line := range every {
					if strings.Contains(help, line) {
						t.Errorf("%s --help holds a sentence of the five commands: %q", leaf.Path, line)
					}
				}
				for _, term := range []string{"running nothing", "SIGTERM", "SIGKILL", "killed outright"} {
					if strings.Contains(help, term) {
						t.Errorf("%s --help says %q", leaf.Path, term)
					}
				}
			}
		}
		if others < 10 {
			t.Fatalf("only %d other commands were read: the catalog was not walked", others)
		}
	})
}
