// Package adopt owns the brownfield adoption lane: classify a repository's
// features against the current contract, seal recorded approvals whose
// fingerprints predate the fingerprint era, and re-prove unrecorded work
// through the verify machinery. It composes the kernel's existing guarantees
// and invents no evidence semantics of its own.
package adopt

import (
	"context"
	"fmt"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

// gitRunner executes the lane's read-only git plumbing (code identity for
// evidence derivation). A seam, like the gate's, so tests script outcomes.
var gitRunner shell.Runner = shell.NewExecRunner()

// Adoption classes: exactly one per feature.
const (
	// ClassBackfill: approved documents miss their fingerprints — sealable.
	ClassBackfill = "backfill"
	// ClassReprove: the chain is sealed and fresh, completed work lacks
	// verified evidence.
	ClassReprove = "re-prove"
	// ClassComplete: nothing to adopt.
	ClassComplete = "complete"
	// ClassBlocked: a present fingerprint contradicts reality, or a link
	// without one records another approval of its upstream — human
	// territory, never written by the lane.
	ClassBlocked = "blocked"
)

// FeaturePlan is one feature's classification and work counts.
type FeaturePlan struct {
	Name         string
	Class        string
	SealableDocs []string
	ReproveCount int
	BlockReason  string
	Evidence     []evidence.TaskEvidence
	Workload     Workload
	// SealablePasses are the recorded passes of delivery tasks that apply
	// seals as attestations, without executing their proofs.
	SealablePasses []PassToSeal
	// UnsealedPasses are those it cannot seal, each with its reason.
	UnsealedPasses []UnsealedPass
	// Warnings name what the plan saw and does not act on: a sealed link
	// whose recorded upstream approval time differs from the upstream's.
	Warnings []string
}

// Workload describes declared proof steps, not tests or expanded commands.
// Unavailable work is not a known zero; Reason carries the existing blocker.
type Workload struct {
	Available bool
	Tasks     int
	Steps     int
	Reason    string
}

// WorkloadSummary sums only assessed features in the requested scope.
type WorkloadSummary struct {
	AssessedTasks      int
	AssessedSteps      int
	UnassessedFeatures []string
}

// Totals aggregates the portfolio.
type Totals struct {
	Backfill     int
	Reprove      int
	Complete     int
	Blocked      int
	SealableDocs int
	ReproveTasks int
	// SealablePasses and UnsealedPasses count the recorded passes of
	// delivery tasks in the scope.
	SealablePasses int
	UnsealedPasses int
}

// PlanReport is the read-only adoption plan.
type PlanReport struct {
	// links belongs to this plan/application invocation and is never serialized.
	links    *consolidate.LinkIndex
	Scope    evidence.Scope
	Features []FeaturePlan
	Totals   Totals
	Workload WorkloadSummary
}

// Plan classifies every feature (or one, when named) and counts the work.
// Strictly read-only: the plan is the reviewable decision.
func Plan(ctx context.Context, root, featureName string) (PlanReport, error) {
	return planWith(ctx, root, featureName, evidence.NewTreeSearch(gitRunner, root, evidence.SealSearchLimit))
}

// planWith plans with a search the caller owns. Apply passes the one it then
// seals with, so the history is listed once for the plan and the sealing.
func planWith(ctx context.Context, root, featureName string, search *evidence.TreeSearch) (PlanReport, error) {
	names, err := adoptionTargets(root, featureName)
	if err != nil {
		return PlanReport{}, err
	}

	// One identity and one requirements snapshot for the whole run.
	identity, identityOK := evidence.Identity(ctx, gitRunner, root)
	snapshot, _ := consolidate.LoadSnapshot(root)
	links := consolidate.NewLinkIndex(snapshot)

	report := PlanReport{
		links:    links,
		Scope:    evidence.NewScope(featureName != "", names...),
		Workload: WorkloadSummary{UnassessedFeatures: []string{}},
	}
	// One search over the history serves every feature of the run: it is
	// asked only for a recorded pass that can otherwise be sealed.
	for _, name := range names {
		plan := classify(ctx, root, name, identity, identityOK, search, links)
		if plan.Workload.Available {
			report.Workload.AssessedTasks += plan.Workload.Tasks
			report.Workload.AssessedSteps += plan.Workload.Steps
		} else {
			plan.Workload.Reason = plan.BlockReason
			report.Workload.UnassessedFeatures = append(report.Workload.UnassessedFeatures, name)
		}
		report.Features = append(report.Features, plan)
		switch plan.Class {
		case ClassBackfill:
			report.Totals.Backfill++
		case ClassReprove:
			report.Totals.Reprove++
		case ClassComplete:
			report.Totals.Complete++
		case ClassBlocked:
			report.Totals.Blocked++
		}
		report.Totals.SealableDocs += len(plan.SealableDocs)
		report.Totals.ReproveTasks += plan.ReproveCount
		report.Totals.SealablePasses += len(plan.SealablePasses)
		report.Totals.UnsealedPasses += len(plan.UnsealedPasses)
	}
	return report, nil
}

func adoptionTargets(root, featureName string) ([]string, error) {
	if featureName != "" {
		normalized, err := spec.NormalizeFeatureName(featureName)
		if err != nil {
			return nil, err
		}
		return []string{normalized}, nil
	}
	features, err := spec.ListFeatures(root)
	if err != nil {
		return nil, err
	}
	if len(features) == 0 {
		return nil, fmt.Errorf("no features under .walden/specs to adopt")
	}
	return features, nil
}

// classify applies the lane's honesty rule: an absent fingerprint is
// sealable; a present fingerprint that contradicts reality is blocked, and
// so is a link without a fingerprint whose own record says the downstream
// followed another approval of its upstream.
func classify(ctx context.Context, root, name string, identity string, identityOK bool, search *evidence.TreeSearch, links *consolidate.LinkIndex) FeaturePlan {
	plan := FeaturePlan{Name: name, Class: ClassComplete}

	feature, err := spec.LoadFeature(root, name)
	if err != nil {
		plan.Class = ClassBlocked
		plan.BlockReason = err.Error()
		return plan
	}

	assessed, err := assessEvidence(ctx, root, feature, identity, identityOK, links)
	if err != nil {
		plan.Class, plan.BlockReason = ClassBlocked, err.Error()
		return plan
	}
	plan.Evidence = assessed.entries
	documents := []struct {
		label    string
		document spec.Document
	}{
		{"requirements.md", feature.Requirements},
		{"design.md", feature.Design},
		{"tasks.md", feature.Tasks},
	}
	for _, entry := range documents {
		doc := entry.document
		if !doc.Exists || doc.Status != "approved" {
			continue
		}
		if doc.ApprovedFingerprint == "" {
			plan.SealableDocs = append(plan.SealableDocs, entry.label)
			continue
		}
		if !spec.BodyMatchesFingerprint(doc.Path, doc.Body, doc.ApprovedFingerprint) {
			plan.Class = ClassBlocked
			plan.BlockReason = fmt.Sprintf("%s is stale: its approved fingerprint no longer matches the content — run walden reconcile %s and re-approve", entry.label, name)
			return plan
		}
	}

	// Chain contradictions: both sides sealed, link disagrees. An empty link
	// is not one of them: the next check decides whether it is repairable.
	if reason := chainContradiction(feature); reason != "" {
		plan.Class = ClassBlocked
		plan.BlockReason = reason
		return plan
	}

	// An empty link is repairable only when its times agree. One whose
	// times disagree blocks the feature, and nothing in it is sealed.
	if reason := legacyLinkDisagreement(feature); reason != "" {
		plan.Class = ClassBlocked
		plan.BlockReason = reason
		plan.SealableDocs = nil
		return plan
	}

	// A sealed link whose times disagree does not change the class: the
	// plan reports it, and a person finds which history left it and gives
	// the review where one is missing.
	plan.Warnings = sealedLinkWarnings(feature)

	// The recorded passes of delivery tasks are assessed only here, on a
	// feature whose chain is sound: a blocked feature is never sealed.
	passes := assessPasses(ctx, name, assessed, search)
	plan.SealablePasses, plan.UnsealedPasses = passes.sealable, passes.unsealed

	// The count and the workload are what apply executes. A delivered task
	// is not proven again, and neither is a task whose pass awaits adoption:
	// apply seals that pass or leaves it as recorded.
	for _, entry := range plan.Evidence {
		switch {
		case entry.State == evidence.StateVerified, entry.State == evidence.StatePending, entry.State == evidence.StateDelivered, entry.State == evidence.StateSuperseded:
		case entry.AwaitsAdoption:
		default:
			plan.ReproveCount++
			plan.Workload.Steps += assessed.stepCounts[entry.TaskID]
		}
	}
	plan.Workload.Available = true
	plan.Workload.Tasks = plan.ReproveCount
	switch {
	case len(plan.SealableDocs) > 0 || len(plan.SealablePasses) > 0:
		plan.Class = ClassBackfill
	case plan.ReproveCount > 0 || len(plan.UnsealedPasses) > 0:
		// A feature whose only open work is a pass left unsealed is not
		// complete: its task must be proven again, by a run that names it.
		plan.Class = ClassReprove
	}
	return plan
}

func chainContradiction(feature spec.Feature) string {
	design, requirements := feature.Design, feature.Requirements
	if design.Status == "approved" && requirements.Status == "approved" &&
		design.SourceRequirementsFingerprint != "" && requirements.ApprovedFingerprint != "" &&
		design.SourceRequirementsFingerprint != requirements.ApprovedFingerprint {
		return fmt.Sprintf("design.md records a source requirements fingerprint that contradicts the sealed requirements.md — run walden reconcile %s", feature.Name)
	}
	tasks := feature.Tasks
	if tasks.Status == "approved" && design.Status == "approved" &&
		tasks.SourceDesignFingerprint != "" && design.ApprovedFingerprint != "" &&
		tasks.SourceDesignFingerprint != design.ApprovedFingerprint {
		return fmt.Sprintf("tasks.md records a source design fingerprint that contradicts the sealed design.md — run walden reconcile %s", feature.Name)
	}
	return ""
}

// featureEvidence is what the assessment of one feature read: the derived
// entries, the declared steps of each leaf, and the inputs the entries were
// derived from, which the assessment of the recorded passes reads too.
type featureEvidence struct {
	entries    []evidence.TaskEvidence
	stepCounts map[string]int
	ledger     evidence.Document
	current    evidence.ChainFingerprints
	leafs      []evidence.LeafTask
}

// assessEvidence never executes a profile probe or proof. Invalid approved
// plans and unreadable ledgers are assessment blockers, not zero-work success.
func assessEvidence(ctx context.Context, root string, feature spec.Feature, identity string, identityOK bool, links *consolidate.LinkIndex) (featureEvidence, error) {
	if !feature.Tasks.Exists || feature.Tasks.Status != "approved" {
		return featureEvidence{}, nil
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return featureEvidence{}, fmt.Errorf("tasks assessment unavailable: %w", err)
	}
	ledger, err := evidence.Load(root, feature.Name)
	if err != nil {
		return featureEvidence{}, err
	}
	current, leafs := evidence.FeatureInputs(feature, tree)
	if byTask, _ := links.For(feature.Name).TaskLinks(tree.LeafTasks()); len(byTask) > 0 {
		for i := range leafs {
			for _, link := range byTask[leafs[i].ID] {
				leafs[i].SupersededBy = append(leafs[i].SupersededBy, evidence.ContractLink{Kind: link.Kind, By: link.Source})
			}
		}
	}
	evidence.ResolvePlans(ctx, gitRunner, root, feature, ledger, &current, "")
	stepCounts := make(map[string]int, len(leafs))
	for _, leaf := range leafs {
		proof := leaf.Definition.Proof
		stepCounts[leaf.ID] = len(proof.Steps)
		if proof.LegacyCommand != "" {
			stepCounts[leaf.ID] = 1
		}
	}
	return featureEvidence{
		entries:    evidence.Derive(ledger, current, identity, identityOK, leafs),
		stepCounts: stepCounts, ledger: ledger, current: current, leafs: leafs,
	}, nil
}
