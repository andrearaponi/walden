package skill

import (
	"strings"
	"testing"
)

func TestSupersessionIntegrityGuide(t *testing.T) {
	guide := string(canonicalGuide(t))
	section := func(heading string) string {
		_, tail, found := strings.Cut(guide, "\n"+heading+"\n")
		if !found {
			t.Fatal(heading)
		}
		body, _, _ := strings.Cut(tail, "\n##")
		return body
	}
	requireAuthoringText(t, section("### Requirements"), "installed CLI", "independent owner", "approval alone", "without returning to the target feature", "even for `Retire`")
	requireAuthoringText(t, section("## Execute And Recover"), "no independent owner", "walden consolidate", "resolve intent", "ordinary proof rules", "do not erase obligations", "indirect and rejected")
}
