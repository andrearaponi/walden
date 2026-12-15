package consolidate

import (
	"slices"
	"sort"

	"github.com/andrearaponi/walden/internal/spec"
)

func (idx *LinkIndex) addDependencies(feature FeatureSnapshot) {
	for _, link := range feature.DeclaredLinks {
		if idx.dependents[link.TargetFeature] == nil {
			idx.dependents[link.TargetFeature] = map[string]bool{}
		}
		idx.dependents[link.TargetFeature][feature.Name] = true
	}
}

// UpdateRequirements reflects only a successful requirements save by the
// invocation's sealer. Callers must never notify a planned or failed write.
// It replaces the changed source's declarations and sources that reference its
// definitions, then refreshes only the affected anchors. No files or Git are
// read, and no whole-portfolio index is reconstructed. Resolutions are made on
// demand, so later judgments see transitive changes without stale cached paths.
func (idx *LinkIndex) UpdateRequirements(name string, saved spec.Document) {
	observeSnapshotWork("index-update", saved.Path)
	affected := map[string]bool{name: true}
	for source := range idx.dependents[name] {
		affected[source] = true
	}
	old := idx.features[name]
	for _, link := range old.DeclaredLinks {
		delete(idx.dependents[link.TargetFeature], name)
	}
	feature := projectDocument(name, saved)
	idx.features[name] = feature
	idx.definitions[name] = feature.Definitions
	idx.addDependencies(feature)
	for source := range idx.dependents[name] {
		affected[source] = true
	}
	anchors := map[string]bool{name: true}
	for source := range affected {
		for _, link := range idx.bySource[source] {
			target := link.TargetFeature
			anchors[target] = true
			idx.incoming[target] = slices.DeleteFunc(idx.incoming[target], func(l StatementLink) bool { return l.Source == source })
			ref := Reference{Feature: target, ID: link.TargetID}
			idx.candidates[ref] = slices.DeleteFunc(idx.candidates[ref], func(l StatementLink) bool { return l.Source == source })
			if len(idx.candidates[ref]) == 0 {
				delete(idx.candidates, ref)
			}
		}
		delete(idx.targets, source)
		// Declaration validation is shared with initial construction, but limited
		// to this source; target lookups use the existing complete feature table.
		links, _ := declarations(Snapshot{Features: []FeatureSnapshot{idx.features[source]}}, idx.features)
		idx.bySource[source] = links
		for _, link := range links {
			target := link.TargetFeature
			anchors[target] = true
			idx.incoming[target] = append(idx.incoming[target], link)
			defs := idx.definitions[target]
			if link.Kind == LinkQualifies || slices.Contains(defs.Requirements, link.TargetID) {
				continue
			}
			ref := Reference{Feature: target, ID: link.TargetID}
			idx.candidates[ref] = append(idx.candidates[ref], link)
			if slices.Contains(defs.Criteria, link.TargetID) {
				idx.targets[source] = append(idx.targets[source], target)
			}
		}
	}
	for target := range anchors {
		// Match the initial declaration order irrespective of map/update order.
		sort.Slice(idx.incoming[target], func(i, j int) bool {
			a, b := idx.incoming[target][i], idx.incoming[target][j]
			if a.TargetID != b.TargetID {
				return a.TargetID < b.TargetID
			}
			if a.Source != b.Source {
				return a.Source < b.Source
			}
			return a.Kind < b.Kind
		})
		delete(idx.anchors, target)
		f := idx.features[target]
		if !f.Approved() || f.LoadError != "" {
			continue
		}
		for _, id := range f.Definitions.Criteria {
			if len(idx.candidates[Reference{Feature: target, ID: id}]) == 0 {
				idx.anchors[target] = true
				break
			}
		}
	}
}
