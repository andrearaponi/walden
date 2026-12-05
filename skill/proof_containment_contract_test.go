package skill

import (
	"strings"
	"testing"
)

// TestGuideForbidsAProofInsideItself keeps the rule where a plan author reads
// it: under Proof Authoring, in the list to go through before a task plan is
// presented. It is a rule for authors: it names no version and asks for no
// command of a later CLI, so the guide keeps supporting the CLIs it supports.
// It checks text only and claims no agent compliance.
func TestGuideForbidsAProofInsideItself(t *testing.T) {
	guide := string(canonicalGuide(t))
	section := guideSection(t, guide, "\n## Proof Authoring\n", "\n## Execute And Recover\n")

	var rules []string
	for _, line := range strings.Split(section, "\n") {
		if strings.Contains(line, "**No proof inside itself:**") {
			rules = append(rules, line)
		}
	}
	if len(rules) != 1 {
		t.Fatalf("under Proof Authoring the guide states the rule %d times, want once", len(rules))
	}
	rule := rules[0]

	// The seventh rule of the list, after the sixth.
	if !strings.HasPrefix(rule, "7. **No proof inside itself:** ") {
		t.Errorf("the rule is not the seventh of the list: %s", rule)
	}
	if !strings.Contains(section, "Do not disguise environment failures by weakening the approved proof.\n"+rule+"\n") {
		t.Error("the rule does not follow the sixth rule of the list")
	}

	requireAuthoringText(t, rule,
		"a step never launches, on the feature of its own task, a Walden command that runs proofs",
		"(`walden verify`, `walden task complete`, `walden task complete-all`, `walden adopt --apply`)",
		"unless `--task` names another task",
		"Such a step runs its own proof again from inside it",
		"where `walden verify --help` says when the command is refused, the CLI refuses the step",
		"an earlier CLI recurses without end once the task is proven again",
	)

	// No version and no command of a later CLI: what the rule asks holds
	// for every CLI the guide supports.
	for _, forbidden := range []string{"v0.", "On CLI", "or newer", "WALDEN_PROOF_CHAIN"} {
		if strings.Contains(rule, forbidden) {
			t.Errorf("the rule says %q", forbidden)
		}
	}
	requireAuthoringText(t, guide, "Requires Walden CLI **v0.10.4 or a newer compatible release**")
}
