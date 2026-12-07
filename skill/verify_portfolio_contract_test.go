package skill

import (
	"strings"
	"testing"
)

// The guide lists the run without a feature name with the occasion it
// serves: a checkpoint on the whole portfolio, not a replay after every
// edit.
func TestGuideListsThePortfolioRun(t *testing.T) {
	guide := string(canonicalGuide(t))

	// One row for the form without a feature name, after the row of the
	// form that names one.
	var rows []string
	for _, line := range strings.Split(guide, "\n") {
		if strings.HasPrefix(line, "| `walden verify` |") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("the command table holds %d row(s) for walden verify without a feature name, want one", len(rows))
	}
	row := rows[0]
	const named = "| `walden verify <feature>` | Re-prove completed tasks whose evidence is no longer verified. |\n"
	if !strings.Contains(guide, named+row+"\n") {
		t.Error("the row does not follow the row of walden verify <feature>")
	}

	requireAuthoringText(t, row,
		"On CLI v0.17.0 or newer",
		"re-prove every feature in one run, on one code identity",
		"for a checkpoint on the whole portfolio, after a merge or before a release",
		"A run that becomes contaminated starts no further proof",
		"Work on one feature keeps to `walden verify <feature>`",
	)
}
