package consolidate

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/spec"
)

func TestParseStatementLinks(t *testing.T) {
	body := `# Requirements Document

## Introduction

Overview.

` + "```markdown\n### Impact On Existing Contracts\n\n| Operation | Existing contract | Proposed effect |\n| --- | --- | --- |\n| Supersede | `fenced-feat#R1.AC1` | example only |\n```\n" + `

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Add | — | New behavior. |
| Preserve | ` + "`old-a#R1.AC1`" + ` | Unchanged. |
| Modify | ` + "`old-a#R1.AC2`" + ` | Unrecognized legacy verb. |
| Qualify | ` + "`old-a#R1.AC3`, `old-b#NFR1`" + ` | Extends both. |
| qualify | ` + "`old-a#R1.AC3`" + ` | Duplicate should be deduplicated. |
| Replace | ` + "`verify-portfolio#C4`" + ` | Replaces C4. |
| Supersede | ` + "`old-b#R2.AC1`" + ` | Supersedes R2.AC1. |
| Retire | ` + "`old-c#C1`" + ` | Retires C1. |

A second table later in the section must be ignored:

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Retire | ` + "`ignored-second#R1.AC1`" + ` | Not part of the first table. |

## Requirements

### R1 Core
`

	got := ParseStatementLinks("new-feat", body)
	want := []StatementLink{
		{Kind: LinkQualifies, Source: "new-feat", TargetFeature: "old-a", TargetID: "R1.AC3"},
		{Kind: LinkQualifies, Source: "new-feat", TargetFeature: "old-b", TargetID: "NFR1"},
		{Kind: LinkSupersedes, Source: "new-feat", TargetFeature: "verify-portfolio", TargetID: "C4"},
		{Kind: LinkSupersedes, Source: "new-feat", TargetFeature: "old-b", TargetID: "R2.AC1"},
		{Kind: LinkRetires, Source: "new-feat", TargetFeature: "old-c", TargetID: "C1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStatementLinks =\n%#v\nwant\n%#v", got, want)
	}

	if none := ParseStatementLinks("empty", "# Requirements Document\n\n## Requirements\n"); len(none) != 0 {
		t.Fatalf("expected no links without Impact table, got %+v", none)
	}
}

func TestEffectiveStatementLinks(t *testing.T) {
	base := withStatements(approvedFeature("base", fp("base-1")), map[string]string{
		"R1.AC1": "Base one.",
		"R1.AC2": "Base two.",
		"C1":     "Base constraint.",
	})

	// Approved and fresh declaring feature with Qualify, Supersede, Retire, a self-link, and a missing target.
	declarer := withStatements(approvedFeature("declarer", fp("dec-1")), map[string]string{"R1.AC1": "Declarer."})
	declarer.DeclaredLinks = []StatementLink{
		{Kind: LinkQualifies, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC2"},
		{Kind: LinkSupersedes, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC1"},
		{Kind: LinkRetires, Source: "declarer", TargetFeature: "base", TargetID: "C1"},
		{Kind: LinkSupersedes, Source: "declarer", TargetFeature: "declarer", TargetID: "R1.AC1"},
		{Kind: LinkRetires, Source: "declarer", TargetFeature: "base", TargetID: "R9.AC9"},
		{Kind: LinkSupersedes, Source: "declarer", TargetFeature: "missing-feat", TargetID: "R1.AC1"},
	}

	// Draft and stale features must be completely ignored.
	draft := withStatements(FeatureSnapshot{Name: "draft-feat", HasRequirements: true, Status: "draft", Fresh: false}, map[string]string{"R1.AC1": "Draft."})
	draft.DeclaredLinks = []StatementLink{
		{Kind: LinkSupersedes, Source: "draft-feat", TargetFeature: "base", TargetID: "R1.AC2"},
	}
	stale := withStatements(FeatureSnapshot{Name: "stale-feat", HasRequirements: true, Status: "approved", Fresh: false}, map[string]string{"R1.AC1": "Stale."})
	stale.DeclaredLinks = []StatementLink{
		{Kind: LinkRetires, Source: "stale-feat", TargetFeature: "base", TargetID: "R1.AC2"},
	}

	// Reciprocal supersedes cycle between cycle-a and cycle-b.
	cycleA := withStatements(approvedFeature("cycle-a", fp("ca-1")), map[string]string{"R1.AC1": "Cycle A."})
	cycleA.DeclaredLinks = []StatementLink{{Kind: LinkSupersedes, Source: "cycle-a", TargetFeature: "cycle-b", TargetID: "R1.AC1"}}
	cycleB := withStatements(approvedFeature("cycle-b", fp("cb-1")), map[string]string{"R1.AC1": "Cycle B."})
	cycleB.DeclaredLinks = []StatementLink{{Kind: LinkSupersedes, Source: "cycle-b", TargetFeature: "cycle-a", TargetID: "R1.AC1"}}

	snapshot := Snapshot{Features: sortedFeatures([]FeatureSnapshot{base, declarer, draft, stale, cycleA, cycleB})}
	links, findings := EffectiveStatementLinks(snapshot)

	wantLinks := []StatementLink{
		{Kind: LinkRetires, Source: "declarer", TargetFeature: "base", TargetID: "C1"},
		{Kind: LinkSupersedes, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC1"},
		{Kind: LinkQualifies, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC2"},
		{Kind: LinkSupersedes, Source: "cycle-b", TargetFeature: "cycle-a", TargetID: "R1.AC1"},
		{Kind: LinkSupersedes, Source: "cycle-a", TargetFeature: "cycle-b", TargetID: "R1.AC1"},
	}
	_, raw, _ := indexDeclarations(snapshot)
	if !reflect.DeepEqual(raw, wantLinks) {
		t.Fatalf("declarations %v want %v", raw, wantLinks)
	}
	wantLinks = wantLinks[:3]
	if !reflect.DeepEqual(links, wantLinks) {
		t.Fatalf("EffectiveStatementLinks =\n%#v\nwant\n%#v", links, wantLinks)
	}

	// Findings must report the self-link and the reciprocal supersedes cycle.
	var sawSelf, sawCycle bool
	refused := 0
	for _, f := range findings {
		if f.Kind != FindingStatementLink {
			t.Errorf("unexpected finding kind %q: %+v", f.Kind, f)
		}
		if f.Feature == "declarer" && f.Subject == "declarer#R1.AC1" && strings.Contains(f.Message, "itself") {
			sawSelf = true
		}
		if strings.Contains(f.Message, "no independent owner") {
			refused++
		}
		if strings.Contains(f.Message, "reciprocal") && strings.Contains(f.Message, "cycle-a") && strings.Contains(f.Message, "cycle-b") && strings.Contains(f.Message, "supersedes") {
			sawCycle = true
		}
	}
	if refused != 2 {
		t.Errorf("refused %d want 2", refused)
	}
	if !sawSelf {
		t.Errorf("missing self-link finding in %+v", findings)
	}
	if !sawCycle {
		t.Errorf("missing reciprocal supersedes cycle finding in %+v", findings)
	}

	// IncomingStatementLinks returns only links targeting "base", grouped by ID.
	incoming := IncomingStatementLinks(snapshot, "base")
	wantIncoming := map[string][]StatementLink{
		"C1":     {{Kind: LinkRetires, Source: "declarer", TargetFeature: "base", TargetID: "C1"}},
		"R1.AC1": {{Kind: LinkSupersedes, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC1"}},
		"R1.AC2": {{Kind: LinkQualifies, Source: "declarer", TargetFeature: "base", TargetID: "R1.AC2"}},
	}
	if !reflect.DeepEqual(incoming, wantIncoming) {
		t.Fatalf("IncomingStatementLinks(base) =\n%#v\nwant\n%#v", incoming, wantIncoming)
	}
}

func TestSupersededTaskLinks(t *testing.T) {
	reqBody := "# Requirements Document\n\n## Requirements\n\n### R1 Core\n\n" +
		"1. `R1.AC1` Base one.\n   - Acceptance check: one.\n" +
		"2. `R1.AC2` Base two.\n   - Acceptance check: two.\n" +
		"3. `R1.AC3` Base three.\n   - Acceptance check: three.\n\n" +
		"## Constraints And Dependencies\n\n- `C1` Base constraint.\n"
	oldFeat := withStatements(approvedFeature("old", fp("old-1")), map[string]string{
		"R1.AC1": "Base one.", "R1.AC2": "Base two.", "R1.AC3": "Base three.", "C1": "Base constraint.",
	})
	succ := withStatements(approvedFeature("succ", fp("succ-1")), map[string]string{"R1.AC1": "Succ."})
	succ.DeclaredLinks = []StatementLink{
		{Kind: LinkSupersedes, Source: "succ", TargetFeature: "old", TargetID: "R1.AC1"},
		{Kind: LinkQualifies, Source: "succ", TargetFeature: "old", TargetID: "R1.AC3"},
	}
	retirer := withStatements(approvedFeature("retirer", fp("ret-1")), map[string]string{"R1.AC1": "Ret."})
	retirer.DeclaredLinks = []StatementLink{
		{Kind: LinkRetires, Source: "retirer", TargetFeature: "old", TargetID: "C1"},
	}
	// Draft declaring Supersede on R1.AC2 must be ignored.
	draft := withStatements(FeatureSnapshot{Name: "draft-s", HasRequirements: true, Status: "draft", Fresh: false}, map[string]string{"R1.AC1": "Draft."})
	draft.DeclaredLinks = []StatementLink{
		{Kind: LinkSupersedes, Source: "draft-s", TargetFeature: "old", TargetID: "R1.AC2"},
	}
	snapshot := Snapshot{Features: sortedFeatures([]FeatureSnapshot{oldFeat, succ, retirer, draft})}
	feature := spec.Feature{Name: "old", Requirements: spec.Document{Body: reqBody}}

	tasks := []*spec.Task{
		// 1.1: R1.AC1 (superseded by succ) + C1 (retired by retirer) -> superseded!
		{ID: "1.1", Requirements: []string{"R1.AC1"}, Proof: spec.VerificationSpec{Steps: []spec.VerificationStep{{Covers: []string{"C1"}}}}},
		// 1.2: R1.AC1 (superseded) + R1.AC2 (only draft supersede) -> NOT superseded (mixed)
		{ID: "1.2", Requirements: []string{"R1.AC1", "R1.AC2"}},
		// 1.3: R1.AC3 (qualified only) -> NOT superseded
		{ID: "1.3", Requirements: []string{"R1.AC3"}},
		// 1.4: no defined statements (empty / heading only R1) -> NOT superseded (fail-closed)
		{ID: "1.4", Requirements: []string{"R1"}},
	}

	got := SupersededTaskLinks(snapshot, feature, tasks)
	if len(got) != 1 {
		t.Fatalf("SupersededTaskLinks keys = %+v, want only task 1.1", got)
	}
	want11 := []StatementLink{
		{Kind: LinkRetires, Source: "retirer", TargetFeature: "old", TargetID: "C1"},
		{Kind: LinkSupersedes, Source: "succ", TargetFeature: "old", TargetID: "R1.AC1"},
	}
	if !reflect.DeepEqual(got["1.1"], want11) {
		t.Fatalf("got[1.1] =\n%#v\nwant\n%#v", got["1.1"], want11)
	}
}
