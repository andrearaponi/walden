package consolidate

import (
	"regexp"
	"strings"
)

// Statement marks of a comparison.
const (
	MarkAdded      = "added"
	MarkChanged    = "changed"
	MarkUnchanged  = "unchanged"
	MarkUnverified = "unverified"
	MarkRemoved    = "removed"
)

// ComparedStatement is one statement of a pending feature (with its mark) or
// of a linked feature (without one).
type ComparedStatement struct {
	ID   string
	Text string
	Mark string
	// Previous is the recorded text of a changed statement.
	Previous string
}

// LinkedFeature names a feature linked to a pending one, with the scope links
// that connect them. Its current statements live once in Report.LinkedStatements
// unless it is hub-only or itself pending.
type LinkedFeature struct {
	Feature string
	Links   []ScopeLink
	HubOnly bool
}

// Comparison puts a pending feature's statements alongside its linked features.
type Comparison struct {
	Feature    string
	Kind       string
	Statements []ComparedStatement
	Linked     []LinkedFeature
}

// StatementTexts returns, for each definition line, the text that follows the
// identifier: the statement the identifier names. Fenced blocks are ignored.
func StatementTexts(body string) map[string]string {
	texts := map[string]string{}
	forEachLine(body, func(line string) {
		for _, pattern := range []*regexp.Regexp{criterionDefinition, nfrDefinition, constraintDefinition} {
			if location := pattern.FindStringSubmatchIndex(line); location != nil {
				id := line[location[2]:location[3]]
				if _, seen := texts[id]; !seen {
					texts[id] = strings.TrimSpace(line[location[1]:])
				}
				return
			}
		}
	})
	return texts
}

// ActiveStatements returns the texts of the feature's active statements.
func (f FeatureSnapshot) ActiveStatements() map[string]string {
	statements := map[string]string{}
	for _, id := range f.Definitions.Active() {
		statements[id] = f.Statements[id]
	}
	return statements
}

// Comparisons builds the comparison material of every pending change together
// with the deduplicated map of non-pending, non-hub linked feature statements.
func Comparisons(snapshot Snapshot, record *Record, state State, scope []ScopeEntry) ([]Comparison, map[string][]ComparedStatement) {
	hubs := map[string]bool{}
	for _, hub := range hubFiles(snapshot) {
		hubs[hub.Path] = true
	}
	pendingSet := map[string]bool{}
	for _, change := range state.Pending {
		pendingSet[change.Feature] = true
	}
	comparisons := []Comparison{}
	linkedStatements := map[string][]ComparedStatement{}
	for _, change := range state.Pending {
		comparison := Comparison{Feature: change.Feature, Kind: change.Kind, Statements: []ComparedStatement{}}
		recorded, hasRecord := RecordFeature{}, false
		if record != nil {
			recorded, hasRecord = record.Features[change.Feature]
		}
		feature, exists := snapshot.Feature(change.Feature)
		if exists {
			for _, id := range feature.Definitions.Active() {
				mark, was := MarkAdded, ""
				if hasRecord && containsString(recorded.ActiveIDs, id) {
					previous, known := recorded.Statements[id]
					switch {
					case !known:
						mark = MarkUnverified
					case previous == feature.Statements[id]:
						mark = MarkUnchanged
					default:
						mark, was = MarkChanged, previous
					}
				}
				comparison.Statements = append(comparison.Statements, ComparedStatement{ID: id, Text: feature.Statements[id], Mark: mark, Previous: was})
			}
		}
		if hasRecord {
			for _, id := range recorded.ActiveIDs {
				if !exists || !feature.Definitions.Contains(id) {
					comparison.Statements = append(comparison.Statements, ComparedStatement{ID: id, Text: recorded.Statements[id], Mark: MarkRemoved})
				}
			}
		}
		for _, entry := range scope {
			if entry.Feature == change.Feature {
				continue
			}
			links := []ScopeLink{}
			hubOnly := true
			for _, link := range entry.Links {
				if link.Feature != change.Feature {
					continue
				}
				links = append(links, link)
				if link.Kind != LinkSharedFile || !hubs[link.Path] {
					hubOnly = false
				}
			}
			if len(links) == 0 {
				continue
			}
			comparison.Linked = append(comparison.Linked, LinkedFeature{Feature: entry.Feature, Links: links, HubOnly: hubOnly})
			if !hubOnly && !pendingSet[entry.Feature] {
				if _, seen := linkedStatements[entry.Feature]; !seen {
					if other, ok := snapshot.Feature(entry.Feature); ok {
						stmts := []ComparedStatement{}
						for _, id := range other.Definitions.Active() {
							stmts = append(stmts, ComparedStatement{ID: id, Text: other.Statements[id]})
						}
						if len(stmts) > 0 {
							linkedStatements[entry.Feature] = stmts
						}
					}
				}
			}
		}
		comparisons = append(comparisons, comparison)
	}
	if len(linkedStatements) == 0 {
		linkedStatements = nil
	}
	return comparisons, linkedStatements
}
