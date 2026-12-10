package skill

import (
	"strings"
	"testing"
)

// TestGuideDocumentsStatementLinks pins both additions for declared statement
// links in the shipped guide: authoring the Impact On Existing Contracts table
// under Requirements, and avoiding text-only revisions for already-declared
// links under Consolidation.
func TestGuideDocumentsStatementLinks(t *testing.T) {
	guide := string(canonicalGuide(t))

	reqStart := strings.Index(guide, "\n### Requirements\n")
	designStart := strings.Index(guide, "\n### Design\n")
	if reqStart < 0 || designStart <= reqStart {
		t.Fatal("guide missing Requirements/Design sections")
	}
	reqSection := guide[reqStart:designStart]
	requireAuthoringText(t, reqSection,
		"### Impact On Existing Contracts",
		"Qualify",
		"Supersede",
		"Replace",
		"Retire",
		"`feature#ID`",
		"approved and fresh",
		"without editing the older specification",
	)

	consStart := strings.Index(guide, "\n### Consolidation\n")
	relStart := strings.Index(guide, "\n### Release judgment\n")
	if consStart < 0 || relStart <= consStart {
		t.Fatal("guide missing Consolidation/Release judgment sections")
	}
	consSection := guide[consStart:relStart]
	requireAuthoringText(t, consSection,
		"`Statement links:`",
		"do not propose a text-only revision of the older specification",
		"contradictions",
	)
}
