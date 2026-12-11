package consolidate

import (
	"fmt"
	"sort"
	"strings"

	"github.com/andrearaponi/walden/internal/spec"
)

// Declared statement link kinds and finding kind.
const (
	LinkQualifies        = "qualifies"
	LinkSupersedes       = "supersedes"
	LinkRetires          = "retires"
	FindingStatementLink = "statement-link"
)

// StatementLink is one typed contract link declared in a specification's
// Impact On Existing Contracts table.
type StatementLink struct {
	Kind          string
	Source        string
	TargetFeature string
	TargetID      string
}

// ParseStatementLinks parses Qualify, Supersede/Replace, and Retire rows from
// the first Markdown table under `### Impact On Existing Contracts` outside
// fenced code blocks.
func ParseStatementLinks(sourceFeature, body string) []StatementLink {
	var links []StatementLink
	seen := map[string]bool{}
	inSection, inTable, doneTable := false, false, false

	forEachLine(body, func(line string) {
		if doneTable {
			return
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			if strings.EqualFold(trimmed, "### Impact On Existing Contracts") {
				inSection = true
				return
			}
			if inSection && (strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ")) {
				inSection = false
				if inTable {
					doneTable = true
				}
				return
			}
		}
		if !inSection {
			return
		}
		if !strings.HasPrefix(trimmed, "|") {
			if inTable {
				doneTable = true
			}
			return
		}
		inTable = true
		cols := splitTableRow(trimmed)
		if len(cols) < 2 {
			return
		}
		op := strings.ToLower(strings.TrimSpace(cols[0]))
		if op == "operation" || isSeparatorCell(op) {
			return
		}
		kind := normalizeLinkOperation(op)
		if kind == "" {
			return
		}
		for _, span := range inlineCode.FindAllStringSubmatch(cols[1], -1) {
			match := qualifiedReference.FindStringSubmatch(strings.TrimSpace(span[1]))
			if match == nil {
				continue
			}
			targetFeature, targetID := match[1], match[2]
			key := kind + "\x00" + targetFeature + "\x00" + targetID
			if seen[key] {
				continue
			}
			seen[key] = true
			links = append(links, StatementLink{
				Kind:          kind,
				Source:        sourceFeature,
				TargetFeature: targetFeature,
				TargetID:      targetID,
			})
		}
	})
	return links
}

func splitTableRow(trimmed string) []string {
	inner := strings.TrimPrefix(trimmed, "|")
	inner = strings.TrimSuffix(inner, "|")
	return strings.Split(inner, "|")
}

func isSeparatorCell(cell string) bool {
	if cell == "" {
		return false
	}
	for _, r := range cell {
		if r != '-' && r != ':' && r != ' ' {
			return false
		}
	}
	return strings.Contains(cell, "-")
}

func normalizeLinkOperation(op string) string {
	switch op {
	case "qualify":
		return LinkQualifies
	case "supersede", "replace":
		return LinkSupersedes
	case "retire":
		return LinkRetires
	default:
		return ""
	}
}

// EffectiveStatementLinks derives the effective, deduplicated, sorted statement
// links declared by approved, fresh specifications, along with advisory
// deterministic findings for self-links and reciprocal supersedes conflicts.
func EffectiveStatementLinks(snapshot Snapshot) ([]StatementLink, []Finding) {
	var links []StatementLink
	var findings []Finding
	seen := map[StatementLink]bool{}

	for _, feature := range snapshot.Features {
		if !feature.Approved() {
			continue
		}
		for _, link := range feature.DeclaredLinks {
			if link.TargetFeature == link.Source {
				subject := link.TargetFeature + "#" + link.TargetID
				findings = append(findings, Finding{
					Kind:    FindingStatementLink,
					Feature: link.Source,
					Subject: subject,
					Message: fmt.Sprintf("%s declares %s targeting itself (%s); self-links have no effect", link.Source, link.Kind, subject),
				})
				continue
			}
			target, ok := snapshot.Feature(link.TargetFeature)
			if !ok || !target.HasRequirements || target.LoadError != "" || !target.Definitions.Contains(link.TargetID) {
				continue
			}
			if seen[link] {
				continue
			}
			seen[link] = true
			links = append(links, link)
		}
	}

	sort.Slice(links, func(i, j int) bool {
		a, b := links[i], links[j]
		if a.TargetFeature != b.TargetFeature {
			return a.TargetFeature < b.TargetFeature
		}
		if a.TargetID != b.TargetID {
			return a.TargetID < b.TargetID
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Kind < b.Kind
	})

	// Detect reciprocal supersedes between pairs of approved features.
	type pair struct{ from, to string }
	supersedesByPair := map[pair][]string{}
	for _, link := range links {
		if link.Kind != LinkSupersedes {
			continue
		}
		p := pair{from: link.Source, to: link.TargetFeature}
		supersedesByPair[p] = append(supersedesByPair[p], link.TargetFeature+"#"+link.TargetID)
	}
	reportedCycles := map[pair]bool{}
	for p, forward := range supersedesByPair {
		rev := pair{from: p.to, to: p.from}
		backward, ok := supersedesByPair[rev]
		if !ok {
			continue
		}
		canon := p
		aTargets, bTargets := forward, backward
		if canon.from > canon.to {
			canon = rev
			aTargets, bTargets = backward, forward
		}
		if reportedCycles[canon] {
			continue
		}
		reportedCycles[canon] = true
		findings = append(findings, Finding{
			Kind:    FindingStatementLink,
			Feature: canon.from,
			Subject: canon.from + " <-> " + canon.to,
			Message: fmt.Sprintf("reciprocal supersedes conflict: %s supersedes %s while %s supersedes %s",
				canon.from, strings.Join(aTargets, ", "), canon.to, strings.Join(bTargets, ", ")),
		})
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Feature != findings[j].Feature {
			return findings[i].Feature < findings[j].Feature
		}
		if findings[i].Subject != findings[j].Subject {
			return findings[i].Subject < findings[j].Subject
		}
		return findings[i].Message < findings[j].Message
	})

	return links, findings
}

// IncomingStatementLinks returns effective statement links targeting feature,
// grouped by target statement ID and sorted by (Source, Kind).
func IncomingStatementLinks(snapshot Snapshot, feature string) map[string][]StatementLink {
	all, _ := EffectiveStatementLinks(snapshot)
	incoming := map[string][]StatementLink{}
	for _, link := range all {
		if link.TargetFeature != feature {
			continue
		}
		incoming[link.TargetID] = append(incoming[link.TargetID], link)
	}
	if len(incoming) == 0 {
		return nil
	}
	return incoming
}

// LinkPastTense renders a link kind in readable passive form.
func LinkPastTense(kind string) string {
	switch kind {
	case LinkQualifies:
		return "qualified"
	case LinkSupersedes:
		return "superseded"
	case LinkRetires:
		return "retired"
	default:
		return kind
	}
}

// SupersededTaskLinks returns, for each leaf task whose referenced defined
// statements (at least one, from Requirements and proof step Covers) ALL have
// an effective incoming supersedes or retires link from another approved, fresh
// specification, the deduplicated declaring links sorted by (Source, Kind).
func SupersededTaskLinks(snapshot Snapshot, feature spec.Feature, tasks []*spec.Task) map[string][]StatementLink {
	incoming := IncomingStatementLinks(snapshot, feature.Name)
	if len(incoming) == 0 {
		return nil
	}
	definedSet := map[string]bool{}
	for _, id := range DefinedIdentifiers(feature.Requirements.Body).Active() {
		definedSet[id] = true
	}
	if len(definedSet) == 0 {
		return nil
	}

	result := map[string][]StatementLink{}
	for _, task := range tasks {
		referenced := map[string]bool{}
		for _, id := range task.Requirements {
			if definedSet[id] {
				referenced[id] = true
			}
		}
		for _, step := range task.Proof.Steps {
			for _, id := range step.Covers {
				if definedSet[id] {
					referenced[id] = true
				}
			}
		}
		if len(referenced) == 0 {
			continue
		}
		allSuperseded := true
		type key struct{ source, kind string }
		seen := map[key]bool{}
		var links []StatementLink
		for id := range referenced {
			found := false
			for _, link := range incoming[id] {
				if link.Kind != LinkSupersedes && link.Kind != LinkRetires {
					continue
				}
				found = true
				k := key{source: link.Source, kind: link.Kind}
				if !seen[k] {
					seen[k] = true
					links = append(links, link)
				}
			}
			if !found {
				allSuperseded = false
				break
			}
		}
		if !allSuperseded || len(links) == 0 {
			continue
		}
		sort.Slice(links, func(i, j int) bool {
			if links[i].Source != links[j].Source {
				return links[i].Source < links[j].Source
			}
			if links[i].Kind != links[j].Kind {
				return links[i].Kind < links[j].Kind
			}
			return links[i].TargetID < links[j].TargetID
		})
		result[task.ID] = links
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
