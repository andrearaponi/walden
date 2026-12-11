package skill

import (
	"strings"
	"testing"
)

// TestGuideDocumentsSupersededState pins the shipped guide's description of
// the derived `superseded` evidence state added in T3b.
func TestGuideDocumentsSupersededState(t *testing.T) {
	guide := string(canonicalGuide(t))

	execStart := strings.Index(guide, "\n## Execute And Recover\n")
	if execStart < 0 {
		t.Fatal("guide missing Execute And Recover section")
	}
	section := guide[execStart:]
	requireAuthoringText(t, section,
		"`superseded`",
		"`verified`, `delivered`, `stale-spec`, `stale-code`, `failed`, `unattested`, `unrecorded`, `pending`, and `superseded`",
		"supersedes",
		"retires",
		"`release check`",
	)
}
