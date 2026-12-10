package trace

import (
	"reflect"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
)

func TestTraceStatementLinks(t *testing.T) {
	leaves := []*spec.Task{
		leaf("1.1", []string{"R1.AC1", "R1.AC2", "R1.AC3", "C1"},
			step([]string{"R1.AC1", "R1.AC3", "C1"}, "go", "test", "./..."),
		),
	}

	report := Build(Inputs{
		Feature:     "old-feat",
		Criteria:    []string{"R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4"},
		Constraints: []string{"C1"},
		Leaves:      leaves,
		States:      map[string]string{"1.1": "stale-code"},
		Unnamed:     []string{"R1.AC4"},
		Uncovered:   []string{"R1.AC2"},
		Links: map[string][]StatementLink{
			"R1.AC1": {{Kind: "supersedes", By: "new-feat"}},
			"R1.AC2": {{Kind: "retires", By: "cleanup-feat"}},
			"R1.AC3": {{Kind: "qualifies", By: "ext-feat"}},
			"R1.AC4": {{Kind: "retires", By: "cleanup-feat"}},
			"C1":     {{Kind: "supersedes", By: "new-feat"}},
		},
	})

	byID := map[string]Statement{}
	for _, s := range report.Statements {
		byID[s.ID] = s
	}
	if !reflect.DeepEqual(byID["R1.AC1"].Links, []StatementLink{{Kind: "supersedes", By: "new-feat"}}) {
		t.Fatalf("R1.AC1 links = %+v", byID["R1.AC1"].Links)
	}
	if !reflect.DeepEqual(byID["R1.AC3"].Links, []StatementLink{{Kind: "qualifies", By: "ext-feat"}}) {
		t.Fatalf("R1.AC3 links = %+v", byID["R1.AC3"].Links)
	}

	// Only R1.AC3 (qualified-only) may produce a hole; superseded/retired statements
	// (R1.AC1 not-standing, R1.AC2 uncovered, R1.AC4 unnamed, C1 not-standing) are excluded.
	wantHoles := []Hole{
		{Kind: HoleNotStanding, Statement: "R1.AC3", TaskID: "1.1", Step: 1, State: "stale-code"},
	}
	if !reflect.DeepEqual(report.Holes, wantHoles) {
		t.Fatalf("holes =\n%#v\nwant\n%#v", report.Holes, wantHoles)
	}
}
