package consolidate

import (
	"fmt"
	"maps"
	"slices"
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

// LinkIndex holds the candidates and original live anchors for a judgment.
// Adoption may update saved requirements between judgments, never promote an
// obligation restored by a refusal into an anchor within one judgment.
type LinkIndex struct {
	definitions map[string]Definitions
	incoming    map[string][]StatementLink
	candidates  map[Reference][]StatementLink
	anchors     map[string]bool
	targets     map[string][]string
	features    map[string]FeatureSnapshot
	bySource    map[string][]StatementLink
	dependents  map[string]map[string]bool
}

// LinkResolution separates effective annotations from refused transfers.
type LinkResolution struct {
	Incoming, Rejected map[string][]StatementLink
	definitions        Definitions
}

// NewLinkIndex builds the lookup tables for single-target judgments.
func NewLinkIndex(snapshot Snapshot) *LinkIndex {
	idx, _, _ := indexDeclarations(snapshot)
	return idx
}

func indexDeclarations(snapshot Snapshot) (*LinkIndex, []StatementLink, []Finding) {
	observeSnapshotWork("index-build", "")
	features := make(map[string]FeatureSnapshot, len(snapshot.Features))
	idx := &LinkIndex{
		definitions: map[string]Definitions{},
		incoming:    map[string][]StatementLink{},
		candidates:  map[Reference][]StatementLink{},
		targets:     map[string][]string{},
		anchors:     map[string]bool{},
		features:    features,
		bySource:    map[string][]StatementLink{},
		dependents:  map[string]map[string]bool{},
	}
	for _, f := range snapshot.Features {
		features[f.Name] = f
		idx.definitions[f.Name] = f.Definitions
		idx.addDependencies(f)
	}
	links, findings := declarations(snapshot, features)
	for _, l := range links {
		idx.bySource[l.Source] = append(idx.bySource[l.Source], l)
		name := l.TargetFeature
		idx.incoming[name] = append(idx.incoming[name], l)
		defs := idx.definitions[name]
		if l.Kind == LinkQualifies || slices.Contains(defs.Requirements, l.TargetID) {
			continue
		}
		ref := Reference{Feature: name, ID: l.TargetID}
		idx.candidates[ref] = append(idx.candidates[ref], l)
		if slices.Contains(defs.Criteria, l.TargetID) {
			idx.targets[l.Source] = append(idx.targets[l.Source], name)
		}
	}
	// An obligation restored by a refusal must never become a new anchor.
	for _, f := range snapshot.Features {
		if !f.Approved() || f.LoadError != "" {
			continue
		}
		for _, id := range f.Definitions.Criteria {
			if len(idx.candidates[Reference{Feature: f.Name, ID: id}]) == 0 {
				idx.anchors[f.Name] = true
				break
			}
		}
	}
	return idx, links, findings
}

// Consulted returns the statements whose incoming candidates decide a named
// judgment. Follow even rejected alternatives, but never expand the target.
func (idx *LinkIndex) Consulted(target string, ids []string) (map[Reference]bool, map[string]bool) {
	seen := map[string]bool{target: true}
	refs := map[Reference]bool{}
	queue := []string{target}
	for i := 0; i < len(queue); i++ {
		name := queue[i]
		if name != target {
			ids = idx.definitions[name].Criteria
		}
		for _, id := range ids {
			ref := Reference{Feature: name, ID: id}
			refs[ref] = true
			for _, l := range idx.candidates[ref] {
				if !seen[l.Source] {
					seen[l.Source] = true
					queue = append(queue, l.Source)
				}
			}
		}
	}
	return refs, seen
}

// independentOwners propagates authority from live ACs, never through the
// target. Reversing a marked path gives a witness from source to anchor.
func (idx *LinkIndex) independentOwners(target string) map[string]bool {
	marked := map[string]bool{}
	queue := []string{}
	visit := func(name string) {
		if name != target && !marked[name] {
			marked[name] = true
			queue = append(queue, name)
		}
	}
	for name := range idx.anchors {
		visit(name)
	}
	for i := 0; i < len(queue); i++ {
		for _, name := range idx.targets[queue[i]] {
			visit(name)
		}
	}
	return marked
}

// resolve visits the sorted declarations once. Annotation-only targets
// need no walk. A reporting caller can preserve order without re-sorting.
func (idx *LinkIndex) resolve(target string, emit func(StatementLink, bool)) {
	var marked map[string]bool
	for _, l := range idx.incoming[target] {
		candidate := l.Kind != LinkQualifies && len(idx.candidates[Reference{Feature: target, ID: l.TargetID}]) != 0
		if candidate && marked == nil {
			marked = idx.independentOwners(target)
		}
		emit(l, !candidate || marked[l.Source])
	}
}

// For resolves only declarations targeting the selected feature.
func (idx *LinkIndex) For(target string) LinkResolution {
	r := LinkResolution{definitions: idx.definitions[target]}
	idx.resolve(target, func(l StatementLink, effective bool) {
		group := &r.Incoming
		if !effective {
			group = &r.Rejected
		}
		if *group == nil {
			*group = map[string][]StatementLink{}
		}
		(*group)[l.TargetID] = append((*group)[l.TargetID], l)
	})
	return r
}

// EffectiveStatementLinks retains declaration diagnostics even for refused transfers.
func EffectiveStatementLinks(snapshot Snapshot) ([]StatementLink, []Finding) {
	idx, _, findings := indexDeclarations(snapshot)
	var effective []StatementLink
	for _, target := range slices.Sorted(maps.Keys(idx.incoming)) {
		idx.resolve(target, func(l StatementLink, ok bool) {
			if ok {
				effective = append(effective, l)
				return
			}
			subject := target + "#" + l.TargetID
			findings = append(findings, Finding{
				Kind: FindingStatementLink, Feature: l.Source, Subject: subject,
				Message: fmt.Sprintf("%s declares %s on %s: no independent owner", l.Source, l.Kind, subject),
			})
		})
	}
	sortFindingsBySubject(findings)
	return effective, findings
}

func declarations(snapshot Snapshot, features map[string]FeatureSnapshot) ([]StatementLink, []Finding) {
	var links []StatementLink
	var findings []Finding
	seen := map[StatementLink]bool{}

	for _, feature := range snapshot.Features {
		if !feature.Approved() || feature.LoadError != "" {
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
			target, ok := features[link.TargetFeature]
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
	return links, findings
}

func sortFindingsBySubject(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Feature != findings[j].Feature {
			return findings[i].Feature < findings[j].Feature
		}
		if findings[i].Subject != findings[j].Subject {
			return findings[i].Subject < findings[j].Subject
		}
		return findings[i].Message < findings[j].Message
	})

}

// IncomingStatementLinks returns effective statement links targeting feature,
// grouped by target statement ID and sorted by (Source, Kind).
func IncomingStatementLinks(snapshot Snapshot, feature string) map[string][]StatementLink {
	return NewLinkIndex(snapshot).For(feature).Incoming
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
	credits, _ := NewLinkIndex(snapshot).For(feature.Name).TaskLinks(tasks)
	return credits
}

// TaskLinks credits only whole leaves. The second result includes even
// the ordinary references, for diagnostics and strict input selection.
func (r LinkResolution) TaskLinks(tasks []*spec.Task) (map[string][]StatementLink, []string) {
	all := map[string]bool{}
	definedSet := map[string]bool{}
	for _, id := range r.definitions.Active() {
		definedSet[id] = true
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
		maps.Copy(all, referenced)
		for _, id := range slices.Sorted(maps.Keys(referenced)) {
			found := false
			for _, link := range r.Incoming[id] {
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
		result = nil
	}
	return result, slices.Sorted(maps.Keys(all))
}
