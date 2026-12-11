package evidence

import (
	"reflect"
	"testing"
)

func TestDeriveSuperseded(t *testing.T) {
	links := []ContractLink{{Kind: "supersedes", By: "new-feat"}}
	chain := ChainFingerprints{Requirements: "sha256:req", Design: "sha256:des"}
	ledger := Document{
		SchemaVersion: SchemaVersion,
		Feature:       "old-feat",
		Tasks: map[string]Record{
			"1.1": {
				RequirementsFingerprint: "sha256:old-req",
				DesignFingerprint:       "sha256:old-des",
				CodeIdentity:            "sha256:old-code",
				Result:                  ResultFailed,
			},
			"1.2": {
				RequirementsFingerprint: "sha256:req",
				DesignFingerprint:       "sha256:des",
				CodeIdentity:            "sha256:old-code",
				Result:                  ResultPassed,
				Execution:               &ExecutionFacts{Origin: "verify", Policy: VerifyPolicy, AssertionResult: "passed", Integrity: "pure"},
			},
		},
	}

	tasks := []LeafTask{
		{ID: "1.1", Completed: true, SupersededBy: links},  // recorded failed + stale -> superseded
		{ID: "1.2", Completed: true},                       // not superseded -> stale-code
		{ID: "1.3", Completed: true, SupersededBy: links},  // unrecorded -> superseded
		{ID: "1.4", Completed: false, SupersededBy: links}, // unchecked (pending) -> superseded
	}
	derived := Derive(ledger, chain, "sha256:new-code", true, tasks)
	byID := map[string]TaskEvidence{}
	for _, entry := range derived {
		byID[entry.TaskID] = entry
	}

	for _, id := range []string{"1.1", "1.3", "1.4"} {
		e := byID[id]
		if e.State != StateSuperseded {
			t.Errorf("task %s state = %q, want %q", id, e.State, StateSuperseded)
		}
		if !reflect.DeepEqual(e.SupersededBy, links) {
			t.Errorf("task %s SupersededBy = %+v, want %+v", id, e.SupersededBy, links)
		}
		if len(e.Gaps) != 0 {
			t.Errorf("task %s superseded must have no gaps, got %+v", id, e.Gaps)
		}
		if exp := Explain(ledger.Tasks[id], e, ExplainInput{Feature: "old-feat"}); exp != nil {
			t.Errorf("task %s superseded must have nil explanation, got %+v", id, exp)
		}
	}
	if byID["1.2"].State != StateStaleCode {
		t.Errorf("task 1.2 state = %q, want %q", byID["1.2"].State, StateStaleCode)
	}
}
