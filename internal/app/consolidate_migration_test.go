package app

import (
	"encoding/json"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A reader independent of the producer's types. Both layouts say v0beta1.
type migrationStatement struct {
	ID, Text, Mark, Previous string
}

type migrationReport struct {
	Comparisons []struct {
		Feature, Kind string
		Statements    []migrationStatement
		Linked        []struct {
			Feature    string
			HubOnly    bool `json:"hub_only"`
			Links      []struct{ Kind, Feature, Path string }
			Statements []migrationStatement // v0.18.0 only
		}
	}
	LinkedStatements map[string][]migrationStatement `json:"linked_statements"`
}

// Return active texts by comparison, linked feature and statement ID.
func (r migrationReport) texts(inlineOnly bool) map[string]string {
	pending := map[string][]migrationStatement{}
	for _, c := range r.Comparisons {
		pending[c.Feature] = c.Statements
	}
	out := map[string]string{}
	for _, c := range r.Comparisons {
		for _, l := range c.Linked {
			if l.HubOnly {
				continue
			}
			rows := l.Statements
			if !inlineOnly && rows == nil {
				var ok bool
				if rows, ok = pending[l.Feature]; !ok {
					rows = r.LinkedStatements[l.Feature]
				}
			}
			for _, row := range rows {
				if row.Mark != "removed" {
					out[c.Feature+"->"+l.Feature+"#"+row.ID] = row.Text
				}
			}
		}
	}
	return out
}

func TestConsolidateJSONMigration(t *testing.T) {
	doc := string(mustRead(t, filepath.Join(authoringSourceRoot(t), "docs/reference/json.md")))
	doc = strings.ReplaceAll(doc, "\r\n", "\n")
	migration := adoptDocumentSection(t, doc, "### Migrating linked statements", "\n## ")
	rules, _, _ := strings.Cut(migration, "\n#### ")
	for _, term := range []string{
		"Breaking change in v0.19.0", "hub_only: true", "inline `statements`",
		"target is pending", `mark: "removed"`, "never `previous`",
		"linked_statements[feature]", "share this one list", "omitted when empty",
	} {
		if !strings.Contains(rules, term) {
			t.Errorf("migration rules omit %q", term)
		}
	}
	stability := adoptDocumentSection(t, doc, "## Error paths and stability", "\n## ")
	if !strings.Contains(stability, "breaking exception, not a precedent") {
		t.Error("stability guidance omits the v0.19.0 breaking exception")
	}
	for _, page := range []string{"docs/ci.md", "docs/lifecycle.md"} {
		guide := string(mustRead(t, filepath.Join(authoringSourceRoot(t), page)))
		if !strings.Contains(guide, "(reference/json.md#migrating-linked-statements)") {
			t.Errorf("%s omits the link to the v0.19.0 migration", page)
		}
	}

	example := func(version string) migrationReport {
		t.Helper()
		_, tail, found := strings.Cut(migration, version+"\n\n```json\n")
		body, _, closed := strings.Cut(tail, "\n```")
		if !found || !closed {
			t.Fatalf("missing consolidation JSON example: %s", version)
		}
		var report migrationReport
		// The excerpts must not invent fields. The live reader below
		// still accepts additive fields outside the documented projection.
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&report); err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			t.Fatalf("%s: trailing content after JSON example", version)
		}
		return report
	}
	old := example("#### v0.18.0")
	current := example("#### v0.19.0 and v0.20.0")

	root := t.TempDir()
	t.Chdir(root)
	write := func(name, intro, criteria string) {
		t.Helper()
		writeRequirementsDocument(t, root, name, "approved", "# Requirements Document\n\n## Introduction\n\n"+intro+"\n\n## Requirements\n\n### R1 Core\n\n"+criteria+"\n")
	}
	const rate = "1. `R1.AC1` The system SHALL show prices."
	const hours = "1. `R1.AC1` The system SHALL open at nine."
	write("hours", "Opening times.", "1. `R1.AC1` The system SHALL open at ten.\n2. `R1.AC2` The system SHALL close at six.")
	for _, name := range []string{"rates", "maps", "news", "tours"} {
		write(name, "See `docs/shared.md`.", rate)
	}
	if _, code := consolidationJSON(t, "consolidate", "start"); code != 0 {
		t.Fatal("start failed")
	}
	write("booking", "See `hours#R1.AC1`, `rates#R1.AC1`.", "1. `R1.AC1` The system SHALL reserve seats.")
	write("hours", "See `rates#R1.AC1`.", hours)
	read := func() migrationReport {
		t.Helper()
		stdout, stderr, code := runCommand(t, []string{"consolidate", "--json"})
		var env struct {
			Schema string `json:"schema_version"`
			Result struct{ Consolidation migrationReport }
		}
		if err := json.Unmarshal([]byte(stdout), &env); err != nil || code != 0 || stderr != "" || env.Schema != "v0beta1" {
			t.Fatalf("exit %d, decode %v, stderr %q: %s", code, err, stderr, stdout)
		}
		return env.Result.Consolidation
	}
	live := read()
	if !reflect.DeepEqual(live, current) {
		t.Fatalf("report differs from documented fields:\ngot %+v\nwant %+v", live, current)
	}
	want := map[string]string{
		"booking->hours#R1.AC1": "The system SHALL open at nine.",
		"booking->rates#R1.AC1": "The system SHALL show prices.",
		"hours->booking#R1.AC1": "The system SHALL reserve seats.",
		"hours->rates#R1.AC1":   "The system SHALL show prices.",
	}
	if old.LinkedStatements != nil {
		t.Fatal("v0.18.0 had no linked_statements map")
	}
	if got := old.texts(true); !reflect.DeepEqual(got, want) {
		t.Fatalf("v0.18.0 inline reader: %v, want %v", got, want)
	}
	for name, report := range map[string]migrationReport{"v0.18.0": old, "live": live} {
		if got := report.texts(false); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s migrated reader: %v, want %v", name, got, want)
		}
	}
	// Only the storage of linked texts changed.
	for _, c := range old.Comparisons {
		for i := range c.Linked {
			c.Linked[i].Statements = nil
		}
	}
	if !reflect.DeepEqual(old.Comparisons, current.Comparisons) {
		t.Fatal("comparisons differ between versions beyond inline statements")
	}
	// Negative control: the old reader silently loses every linked text.
	if got := live.texts(true); len(got) != 0 {
		t.Fatalf("inline reader unexpectedly found %v", got)
	}

	// Rates still has a map entry for booking, but hours now links to it
	// only through a file cited by five features.
	write("hours", "See `docs/shared.md`.", hours)
	mixed := read()
	hub := false
	for _, c := range mixed.Comparisons {
		for _, l := range c.Linked {
			if c.Feature == "hours" && l.Feature == "rates" {
				hub = l.HubOnly && len(l.Links) == 1 && l.Links[0].Kind == "shared-file" &&
					l.Links[0].Feature == "hours" && l.Links[0].Path == "docs/shared.md"
			}
		}
	}
	if !hub {
		t.Fatalf("missing hub-only link from hours to rates: %+v", mixed)
	}
	delete(want, "hours->rates#R1.AC1")
	if got := mixed.texts(false); !reflect.DeepEqual(got, want) {
		t.Fatalf("mixed hub and direct links: %v, want %v", got, want)
	}
}
