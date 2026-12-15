package release

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
)

// ownershipInputs extends a named strict check with just the requirements
// used for ownership, never the declaring features' plans or ledgers.
func (c requirementsCapture) ownershipInputs(ctx context.Context, root, commit string, selected FeatureCertification) []inputSnapshot {
	consulted, seen := c.index.Consulted(selected.Feature, selected.references)
	byPath := map[string]inputSnapshot{}
	for name := range seen {
		if name != selected.Feature {
			in := c.inputs[name]
			byPath[in.Path] = in
		}
	}

	// The working graph is not enough: hiding a committed declaration can
	// invent an anchor. The first missing edge must target a consulted ID.
	const specs = ".walden/specs"
	listing, err := evidence.Git(ctx, gitRunner, root, "ls-tree", "-r", "-z", commit, "--", specs)
	if err != nil || listing.ExitCode != 0 {
		byPath[specs] = inputSnapshot{Path: specs, Err: fmt.Errorf("committed inventory unavailable: %v; %s", err, listing.Stderr)}
	} else if entries, err := evidence.ParseTree(listing.Stdout); err != nil {
		byPath[specs] = inputSnapshot{Path: specs, Err: err}
	} else {
		for _, entry := range entries {
			parts := strings.Split(entry.Path, "/")
			if len(parts) != 4 || parts[0] != ".walden" || parts[1] != "specs" || parts[3] != "requirements.md" || seen[parts[2]] {
				continue
			}
			name := parts[2]
			in, ok := c.inputs[name]
			if !ok {
				in = inputSnapshot{Path: entry.Path, Required: true}
			}
			if entry.Kind != "blob" || entry.Mode != "100644" && entry.Mode != "100755" {
				continue
			}
			if in.Present && sameBlob(in.Data, entry.OID) {
				continue
			}
			blob, err := evidence.Git(ctx, gitRunner, root, "cat-file", "blob", entry.OID)
			if err != nil || blob.ExitCode != 0 {
				in.Err = fmt.Errorf("committed declaration unavailable: %v; %s", err, blob.Stderr)
				byPath[in.Path] = in
				continue
			}
			f := consolidate.ProjectRequirements(name, entry.Path, []byte(blob.Stdout), nil)
			if !f.Approved() {
				continue
			}
			for _, l := range f.DeclaredLinks {
				if l.Source != l.TargetFeature && l.Kind != consolidate.LinkQualifies && consulted[consolidate.Reference{Feature: l.TargetFeature, ID: l.TargetID}] {
					byPath[in.Path] = in
					break
				}
			}
		}
	}
	var inputs []inputSnapshot
	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		inputs = append(inputs, byPath[path])
	}
	return inputs
}

// sameBlob skips rediscovery only. bindInput still compares every judged byte.
func sameBlob(data []byte, oid string) bool {
	raw := append(fmt.Appendf(nil, "blob %d\x00", len(data)), data...)
	switch len(oid) {
	case 40:
		return fmt.Sprintf("%x", sha1.Sum(raw)) == oid
	case 64:
		return fmt.Sprintf("%x", sha256.Sum256(raw)) == oid
	}
	return false
}
