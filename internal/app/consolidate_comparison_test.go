package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/consolidate"
)

type comparisonEnvelope struct {
	Result struct {
		Consolidation *struct {
			Comparisons []struct {
				Feature    string `json:"feature"`
				Kind       string `json:"kind"`
				Statements []struct{ ID, Text, Mark, Previous string }
				Linked     []struct {
					Feature string `json:"feature"`
					HubOnly bool   `json:"hub_only"`
				} `json:"linked"`
			} `json:"comparisons"`
			LinkedStatements map[string][]struct {
				ID   string `json:"id"`
				Text string `json:"text"`
				Mark string `json:"mark"`
			} `json:"linked_statements"`
		} `json:"consolidation"`
	} `json:"result"`
}

func TestConsolidateReportComparisons(t *testing.T) {
	root := startedConsolidationRepo(t)
	record, err := consolidate.LoadRecord(root)
	if err != nil || record.Features["desk-booking"].Statements["R1.AC2"] != "WHEN a day-pass holder books, the system SHALL confirm it." {
		t.Fatalf("start did not record statement texts: %+v, %v", record.Features["desk-booking"], err)
	}

	revised := strings.Replace(consolidationBooking, "WHEN a member books a free desk, the system SHALL confirm it", "WHEN a member books a free desk up to 14 days ahead, the system SHALL confirm it", 1)
	revised = strings.Replace(revised, "2. `R1.AC2` WHEN a day-pass holder books, the system SHALL confirm it.\n   - Acceptance check: a day-pass booking is confirmed.\n", "", 1)
	writeRequirementsDocument(t, root, "desk-booking", "approved", revised)
	stdout, _, code := runCommand(t, []string{"consolidate", "--json"})
	var envelope comparisonEnvelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil || code != 0 || envelope.Result.Consolidation == nil {
		t.Fatalf("report: exit %d, %v\n%s", code, err, stdout)
	}
	var booking *struct {
		Feature    string `json:"feature"`
		Kind       string `json:"kind"`
		Statements []struct{ ID, Text, Mark, Previous string }
		Linked     []struct {
			Feature string `json:"feature"`
			HubOnly bool   `json:"hub_only"`
		} `json:"linked"`
	}
	for i := range envelope.Result.Consolidation.Comparisons {
		if envelope.Result.Consolidation.Comparisons[i].Feature == "desk-booking" {
			booking = &envelope.Result.Consolidation.Comparisons[i]
		}
	}
	if booking == nil || booking.Kind != consolidate.ChangeRevised {
		t.Fatalf("no comparison for desk-booking: %+v", envelope.Result.Consolidation.Comparisons)
	}
	byID := map[string]string{}
	previous := map[string]string{}
	for _, statement := range booking.Statements {
		byID[statement.ID] = statement.Mark + ": " + statement.Text
		previous[statement.ID] = statement.Previous
	}
	if want := "WHEN a member books a free desk, the system SHALL confirm it while `desk-occupancy#R1.AC2` holds."; previous["R1.AC1"] != want ||
		previous["R1.AC2"] != "" || previous["R2.AC1"] != "" {
		t.Fatalf("previous texts = %#v, want only R1.AC1 = %q", previous, want)
	}
	if !strings.HasPrefix(byID["R1.AC1"], consolidate.MarkChanged+": WHEN a member books a free desk up to 14 days ahead") ||
		byID["R1.AC2"] != consolidate.MarkRemoved+": WHEN a day-pass holder books, the system SHALL confirm it." ||
		!strings.HasPrefix(byID["R2.AC1"], consolidate.MarkUnchanged+": ") {
		t.Fatalf("desk-booking statements = %#v", byID)
	}
	linkedFeatures := map[string]bool{}
	for _, entry := range booking.Linked {
		linkedFeatures[entry.Feature] = true
	}
	if !linkedFeatures["desk-occupancy"] || !linkedFeatures["member-invoicing"] {
		t.Fatalf("linked features = %v, want desk-occupancy and member-invoicing", linkedFeatures)
	}
	if got := envelope.Result.Consolidation.LinkedStatements; len(got["desk-occupancy"]) != 3 || len(got["member-invoicing"]) != 1 {
		t.Fatalf("linked_statements = %+v, want desk-occupancy (3) and member-invoicing (1)", got)
	}

	text, _, code := runCommand(t, []string{"consolidate"})
	if code != 0 || !strings.Contains(text, "Comparisons:") || !strings.Contains(text, "[removed] R1.AC2 WHEN a day-pass holder books") ||
		!strings.Contains(text, "was: WHEN a member books a free desk, the system SHALL confirm it while") ||
		!strings.Contains(text, "Linked statements:") ||
		!strings.Contains(text, "desk-occupancy") {
		t.Fatalf("text report:\n%s", text)
	}

	writeViewBody(t, root, "# Current Contracts\n\n## desk-booking\n\nPurpose: Book one desk per holder per day.\nActive: R1.AC1, R2.AC1, NFR1, C1, C2\nReserved: R1.AC2\n"+completeCoherenceSection(t, root))
	if _, code := consolidationJSON(t, "consolidate", "open"); code != 0 {
		t.Fatal("open failed")
	}
	if _, code := consolidationJSON(t, "consolidate", "approve"); code != 0 {
		t.Fatal("approve failed")
	}
	record, _ = consolidate.LoadRecord(root)
	if got := record.Features["desk-booking"].Statements["R1.AC1"]; !strings.Contains(got, "up to 14 days ahead") {
		t.Fatalf("approval did not record the current statement texts: %q", got)
	}
	if _, kept := record.Features["desk-booking"].Statements["R1.AC2"]; kept {
		t.Fatal("approval kept the text of a statement that is no longer active")
	}
}

func snapshotTreeBytes(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestConsolidateReportDeduplication checks the wire JSON shape with a generic
// map[string]any oracle, the deduplicated text layout, repeated-run determinism,
// omission when empty, and read-only tree preservation.
func TestConsolidateReportDeduplication(t *testing.T) {
	reqBody := func(intro string, lines ...string) string {
		var b strings.Builder
		b.WriteString("# Requirements Document\n\n## Introduction\n\n")
		b.WriteString(intro)
		b.WriteString("\n\n## Requirements\n\n### R1 Core\n\n")
		for _, line := range lines {
			b.WriteString(line)
			b.WriteString("\n")
		}
		return b.String()
	}

	root := t.TempDir()
	t.Chdir(root)
	// Shared hub file cited by 5 features so hub-only links appear.
	writeRequirementsDocument(t, root, "alpha", "approved", reqBody("Alpha cites `docs/hub.md`.", "1. `R1.AC1` WHEN alpha runs, the system SHALL log alpha.\n   - Acceptance check: alpha logged."))
	writeRequirementsDocument(t, root, "beta", "approved", reqBody("Beta cites `docs/hub.md`.", "1. `R1.AC1` WHEN beta runs, the system SHALL log beta.\n   - Acceptance check: beta logged."))
	writeRequirementsDocument(t, root, "shared-z", "approved", reqBody("Shared Z.", "1. `R1.AC1` The system SHALL enforce Z one.\n   - Acceptance check: Z one enforced.", "2. `R1.AC2` The system SHALL enforce Z two.\n   - Acceptance check: Z two enforced."))
	writeRequirementsDocument(t, root, "shared-a", "approved", reqBody("Shared A.", "1. `R1.AC1` The system SHALL enforce A one.\n   - Acceptance check: A one enforced."))
	for _, name := range []string{"hub1", "hub2", "hub3"} {
		writeRequirementsDocument(t, root, name, "approved", reqBody("Hub citer cites `docs/hub.md`.", "1. `R1.AC1` The system SHALL keep "+name+".\n   - Acceptance check: kept."))
	}
	if _, code := consolidationJSON(t, "consolidate", "start"); code != 0 {
		t.Fatal("start failed")
	}

	// Revise both alpha and beta so both are pending, linked to each other, both linked to shared-z and shared-a, and hub-linked to hub1..hub3.
	writeRequirementsDocument(t, root, "alpha", "approved", reqBody("Alpha revised; see `beta#R1.AC1`, `shared-z#R1.AC1`, `shared-a#R1.AC1`, `docs/hub.md`.", "1. `R1.AC1` WHEN alpha runs, the system SHALL log alpha v2.\n   - Acceptance check: alpha v2 logged."))
	writeRequirementsDocument(t, root, "beta", "approved", reqBody("Beta revised; see `alpha#R1.AC1`, `shared-z#R1.AC2`, `shared-a#R1.AC1`, `docs/hub.md`.", "1. `R1.AC1` WHEN beta runs, the system SHALL log beta v2.\n   - Acceptance check: beta v2 logged."))

	before := snapshotTreeBytes(t, root)
	jsonOut1, stderr1, code1 := runCommand(t, []string{"consolidate", "--json"})
	jsonOut2, _, code2 := runCommand(t, []string{"consolidate", "--json"})
	textOut1, _, code3 := runCommand(t, []string{"consolidate"})
	textOut2, _, code4 := runCommand(t, []string{"consolidate"})
	after := snapshotTreeBytes(t, root)

	if code1 != 0 || code2 != 0 || code3 != 0 || code4 != 0 {
		t.Fatalf("consolidate exit codes = %d,%d,%d,%d (stderr=%s)", code1, code2, code3, code4, stderr1)
	}
	// R3.AC3: read-only, tree byte-identical.
	if !reflect.DeepEqual(before, after) {
		t.Fatal("consolidate modified files in the repository tree")
	}
	// NFR1: byte-identical across repeated runs.
	if jsonOut1 != jsonOut2 {
		t.Fatal("consolidate --json is not byte-identical across repeated runs")
	}
	if textOut1 != textOut2 {
		t.Fatal("consolidate text output is not byte-identical across repeated runs")
	}

	// Generic JSON oracle (blind to Go struct tags).
	var raw map[string]any
	if err := json.Unmarshal([]byte(jsonOut1), &raw); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, jsonOut1)
	}
	if raw["schema_version"] != "v0beta1" {
		t.Fatalf("schema_version = %v, want v0beta1", raw["schema_version"])
	}
	cons := raw["result"].(map[string]any)["consolidation"].(map[string]any)
	lsRaw, hasLS := cons["linked_statements"].(map[string]any)
	if !hasLS {
		t.Fatalf("linked_statements missing in JSON:\n%s", jsonOut1)
	}
	// R1.AC1, R1.AC2, R1.AC3: only non-pending, non-hub features appear (shared-a, shared-z).
	if len(lsRaw) != 2 {
		t.Fatalf("linked_statements keys = %v, want only shared-a and shared-z", lsRaw)
	}
	for _, excluded := range []string{"alpha", "beta", "hub1", "hub2", "hub3"} {
		if _, present := lsRaw[excluded]; present {
			t.Fatalf("%s must not appear in linked_statements", excluded)
		}
	}
	zList := lsRaw["shared-z"].([]any)
	if len(zList) != 2 || zList[0].(map[string]any)["id"] != "R1.AC1" || zList[1].(map[string]any)["id"] != "R1.AC2" {
		t.Fatalf("linked_statements[shared-z] = %+v, want R1.AC1 then R1.AC2", zList)
	}

	// R1.AC4: comparisons[].linked[] has feature/links/(hub_only) and NO statements key.
	comps := cons["comparisons"].([]any)
	if len(comps) != 2 {
		t.Fatalf("comparisons count = %d, want 2", len(comps))
	}
	for _, c := range comps {
		comp := c.(map[string]any)
		linked := comp["linked"].([]any)
		if len(linked) == 0 {
			t.Fatalf("comparison %v has no linked entries", comp["feature"])
		}
		for _, l := range linked {
			item := l.(map[string]any)
			if _, hasStmts := item["statements"]; hasStmts {
				t.Fatalf("comparisons[].linked[] still carries statements key on %v: %+v", item["feature"], item)
			}
			if _, hasFeature := item["feature"]; !hasFeature {
				t.Fatalf("comparisons[].linked[] missing feature: %+v", item)
			}
			if _, hasLinks := item["links"]; !hasLinks {
				t.Fatalf("comparisons[].linked[] missing links: %+v", item)
			}
			if item["feature"] == "hub1" && item["hub_only"] != true {
				t.Fatalf("hub1 entry missing hub_only=true: %+v", item)
			}
		}
	}

	// R2.AC1, R2.AC2, R2.AC3, NFR2: text report layout and single occurrence.
	compIdx := strings.Index(textOut1, "Comparisons:\n")
	lsIdx := strings.Index(textOut1, "Linked statements:\n")
	if compIdx < 0 || lsIdx < 0 || lsIdx <= compIdx {
		t.Fatalf("expected Comparisons: followed by Linked statements: in text report:\n%s", textOut1)
	}
	compSection := textOut1[compIdx:lsIdx]
	lsSection := textOut1[lsIdx:]
	if strings.Contains(compSection, "The system SHALL enforce Z one.") || strings.Contains(compSection, "The system SHALL enforce A one.") {
		t.Fatalf("Comparisons: still prints linked statement texts inline:\n%s", compSection)
	}
	for _, wantRef := range []string{
		"  linked beta: pending; statements in Comparisons",
		"  linked alpha: pending; statements in Comparisons",
		"  linked shared-z: statements in Linked statements",
		"  linked shared-a: statements in Linked statements",
		"  linked hub1: only through widely cited files; read its view entry",
	} {
		if !strings.Contains(compSection, wantRef) {
			t.Errorf("Comparisons: missing reference line %q\n%s", wantRef, compSection)
		}
	}
	if strings.Count(textOut1, "The system SHALL enforce Z one.") != 1 || strings.Count(textOut1, "The system SHALL enforce A one.") != 1 {
		t.Fatalf("each distinct linked statement must appear exactly once across the report:\n%s", textOut1)
	}
	// Lexicographical order inside Linked statements: shared-a before shared-z.
	idxA := strings.Index(lsSection, "- shared-a:\n")
	idxZ := strings.Index(lsSection, "- shared-z:\n")
	if idxA < 0 || idxZ < 0 || idxA >= idxZ {
		t.Fatalf("Linked statements: must list shared-a before shared-z:\n%s", lsSection)
	}

	// R1.AC5 & R2.AC4: omitted in both JSON and text when no non-pending non-hub linked feature exists.
	t.Run("omitted when empty", func(t *testing.T) {
		emptyRoot := t.TempDir()
		t.Chdir(emptyRoot)
		writeRequirementsDocument(t, emptyRoot, "p1", "approved", reqBody("P1.", "1. `R1.AC1` The system SHALL do P1.\n   - Acceptance check: P1."))
		writeRequirementsDocument(t, emptyRoot, "p2", "approved", reqBody("P2.", "1. `R1.AC1` The system SHALL do P2.\n   - Acceptance check: P2."))
		if _, code := consolidationJSON(t, "consolidate", "start"); code != 0 {
			t.Fatal("start failed")
		}
		writeRequirementsDocument(t, emptyRoot, "p1", "approved", reqBody("P1 revised; see `p2#R1.AC1`.", "1. `R1.AC1` The system SHALL do P1 v2.\n   - Acceptance check: P1 v2."))
		writeRequirementsDocument(t, emptyRoot, "p2", "approved", reqBody("P2 revised; see `p1#R1.AC1`.", "1. `R1.AC1` The system SHALL do P2 v2.\n   - Acceptance check: P2 v2."))

		jOut, _, jCode := runCommand(t, []string{"consolidate", "--json"})
		tOut, _, tCode := runCommand(t, []string{"consolidate"})
		if jCode != 0 || tCode != 0 {
			t.Fatalf("exit codes = %d, %d", jCode, tCode)
		}
		var env map[string]any
		if err := json.Unmarshal([]byte(jOut), &env); err != nil {
			t.Fatal(err)
		}
		c := env["result"].(map[string]any)["consolidation"].(map[string]any)
		if _, present := c["linked_statements"]; present {
			t.Fatalf("linked_statements must be omitted when empty:\n%s", jOut)
		}
		if strings.Contains(tOut, "Linked statements:") {
			t.Fatalf("Linked statements: heading must be omitted when empty:\n%s", tOut)
		}
	})
}
