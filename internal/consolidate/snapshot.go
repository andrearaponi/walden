package consolidate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/andrearaponi/walden/internal/spec"
)

// FeatureSnapshot is the consolidation-relevant state of one feature's
// requirements. A load error leaves the feature visible but never approved.
type FeatureSnapshot struct {
	Name                string
	HasRequirements     bool
	Status              string
	ApprovedFingerprint string
	Fresh               bool
	Definitions         Definitions
	Statements          map[string]string
	Citations           Citations
	DeclaredLinks       []StatementLink
	LoadError           string
}

// Approved reports whether the feature has approved, fresh requirements.
func (f FeatureSnapshot) Approved() bool {
	return f.HasRequirements && f.Status == "approved" && f.Fresh
}

// Snapshot is one read-only pass over the portfolio's requirements, sorted
// by feature name.
type Snapshot struct {
	Features []FeatureSnapshot
}

// Feature returns the named feature.
func (s Snapshot) Feature(name string) (FeatureSnapshot, bool) {
	for _, feature := range s.Features {
		if feature.Name == name {
			return feature, true
		}
	}
	return FeatureSnapshot{}, false
}

// snapshotWork is an observation seam for structural regression tests. It does
// not retain facts or influence a judgment; ordinary builds leave it nil.
var snapshotWork func(operation, path string)

func observeSnapshotWork(operation, path string) {
	if snapshotWork != nil {
		snapshotWork(operation, path)
	}
}

// LoadSnapshot reads every feature's requirements without writing anything.
// A repository without specifications yields an empty snapshot.
func LoadSnapshot(root string) (Snapshot, error) {
	return LoadSnapshotWith(root, func(_, path string) ([]byte, error) { return os.ReadFile(path) })
}

// LoadSnapshotWith lets a judgment retain the bytes it used for link resolution.
func LoadSnapshotWith(root string, read func(name, path string) ([]byte, error)) (Snapshot, error) {
	specsDir := filepath.Join(root, ".walden", "specs")
	observeSnapshotWork("scan", specsDir)
	entries, err := os.ReadDir(specsDir)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("read feature specs: %w", err)
	}

	snapshot := Snapshot{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		path := filepath.Join(specsDir, name, "requirements.md")
		observeSnapshotWork("link-read", path)
		text, err := read(name, path)
		snapshot.Features = append(snapshot.Features, ProjectRequirements(name, path, text, err))
	}
	return snapshot, nil
}

// ProjectRequirements applies the same authority rules to working and committed inputs.
func ProjectRequirements(name, path string, text []byte, err error) FeatureSnapshot {
	feature := FeatureSnapshot{Name: name}
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		feature.HasRequirements = true
		feature.LoadError = err.Error()
	default:
		feature.HasRequirements = true
		document, parseErr := spec.ParseDocument(path, text)
		if parseErr != nil {
			feature.LoadError = parseErr.Error()
			break
		}
		feature = projectDocument(name, document)
	}
	return feature
}

// projectDocument also projects a document just persisted by the adoption
// sealer, without reopening it for link resolution.
func projectDocument(name string, document spec.Document) FeatureSnapshot {
	return FeatureSnapshot{
		Name: name, HasRequirements: true, Status: document.Status,
		ApprovedFingerprint: document.ApprovedFingerprint,
		Fresh:               document.Status == "approved" && spec.BodyMatchesFingerprint(document.Path, document.Body, document.ApprovedFingerprint),
		Definitions:         DefinedIdentifiers(document.Body), Statements: StatementTexts(document.Body),
		Citations: ParseCitations(document.Body), DeclaredLinks: ParseStatementLinks(name, document.Body),
	}
}
