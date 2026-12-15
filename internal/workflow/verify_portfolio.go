package workflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

// The outcomes of a feature in a portfolio run. Where two apply, the first
// of blocked, failed and not-run holds.
const (
	// OutcomeProven: every proof the run selected in the feature ran and was
	// accepted, and there was at least one.
	OutcomeProven = "proven"
	// OutcomeFailed: a proof of the feature ran and was not accepted.
	OutcomeFailed = "failed"
	// OutcomeNothingToVerify: the run reached the feature and selected no
	// task in it.
	OutcomeNothingToVerify = "nothing-to-verify"
	// OutcomeBlocked: the run could not verify the feature for a cause that
	// is not the result of a proof.
	OutcomeBlocked = "blocked"
	// OutcomeNotRun: the run ended before it reached the feature, or before
	// it had run every proof it selected in it.
	OutcomeNotRun = "not-run"
)

// ErrNoFeatures is the error of a portfolio run in a root without features.
var ErrNoFeatures = errors.New("no feature specs found: run 'walden feature init <feature-name>' to create one")

// PortfolioFeature is what a portfolio run did with one feature.
type PortfolioFeature struct {
	Name    string
	Outcome string
	// Cause says what blocks a blocked feature.
	Cause string
	// Result is what a named run reports for the feature. It is empty for a
	// feature the run did not reach or could not read.
	Result VerifyResult
	// Elapsed is set for a feature whose proofs ran.
	Elapsed *time.Duration
}

// PortfolioResult is the one result of a portfolio run.
type PortfolioResult struct {
	// Features holds every feature of the root, in name order.
	Features []PortfolioFeature
	Checked  bool
	// Contamination is where the run stopped starting proofs, nil for a run
	// that stayed pure.
	Contamination *Contamination
	Elapsed       time.Duration
	// Reused counts the steps that took the result of an execution made for
	// an earlier task of the run, instead of starting their command.
	Reused int
	// ReuseUnavailable says why the run executed every step: it could not
	// make the directory of its note files. It is empty otherwise.
	ReuseUnavailable string
}

// PortfolioTaskStart identifies a proof that is about to start, with the
// position of its feature among the features of the run.
type PortfolioTaskStart struct {
	Feature      string
	FeatureIndex int
	FeatureTotal int
	VerifyTaskStart
}

// PortfolioTaskFinish is the observation of a proof that ended, with the
// position of its feature among the features of the run.
type PortfolioTaskFinish struct {
	Feature      string
	FeatureIndex int
	FeatureTotal int
	VerifyTaskFinish
}

// PortfolioStepReuse is the observation of a step that took the result of an
// earlier execution, with the position of its feature among the features of
// the run.
type PortfolioStepReuse struct {
	Feature      string
	FeatureIndex int
	FeatureTotal int
	VerifyStepReuse
}

// PortfolioOptions configures observation, never selection or policy.
type PortfolioOptions struct {
	TaskStarted  func(PortfolioTaskStart)
	TaskFinished func(PortfolioTaskFinish)
	// StepReused observes a reuse when it happens, between the start and
	// the end of the proof of its task.
	StepReused func(PortfolioStepReuse)
	Now        func() time.Time
}

// VerifyPortfolio proves every feature of the root in one run: in name order,
// each with the selection a named run makes for it when its turn comes, on
// the tree captured before the first proof. A run that becomes contaminated
// starts no further proof. The ledger of a feature is saved when its proofs
// have finished, so a run that is stopped keeps the features it finished.
func VerifyPortfolio(ctx context.Context, root string, all, check bool, runner shell.Runner, options PortfolioOptions) (PortfolioResult, error) {
	if runner == nil {
		return PortfolioResult{}, fmt.Errorf("proof runner is required")
	}
	names, err := spec.ListFeatures(root)
	if err != nil || len(names) == 0 {
		return PortfolioResult{}, ErrNoFeatures
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	started := now()
	result := PortfolioResult{Checked: check}
	observation := &VerifyOptions{Now: now}
	snapshot, _ := consolidate.LoadSnapshot(root)
	run := &verifyRun{ctx: ctx, root: root, check: check, runner: runner, options: observation, contain: true, links: consolidate.NewLinkIndex(snapshot)}
	// The run executes a command once and lends the execution to the
	// identical steps of later tasks. Without the directory of its note
	// files it cannot tell a step that started Walden on its root, so it
	// lends nothing and executes every step, as a named run does.
	if lend, err := newExecutions(root); err != nil {
		result.ReuseUnavailable = err.Error()
	} else {
		defer lend.close()
		run.lend = lend
	}
	for index, name := range names {
		// A stop signal ends the run: no further feature is touched.
		if err := Stopped(ctx); err != nil {
			return result, err
		}
		entry := PortfolioFeature{Name: name, Outcome: OutcomeNotRun, Result: VerifyResult{Feature: name, Checked: check}}
		// A contaminated run has ended: the features after it are not read.
		if run.cause == nil {
			observation.TaskStarted, observation.TaskFinished, observation.StepReused = nil, nil, nil
			if options.StepReused != nil {
				observation.StepReused = func(event VerifyStepReuse) {
					options.StepReused(PortfolioStepReuse{Feature: name, FeatureIndex: index + 1, FeatureTotal: len(names), VerifyStepReuse: event})
				}
			}
			if options.TaskStarted != nil {
				observation.TaskStarted = func(event VerifyTaskStart) {
					options.TaskStarted(PortfolioTaskStart{Feature: name, FeatureIndex: index + 1, FeatureTotal: len(names), VerifyTaskStart: event})
				}
			}
			if options.TaskFinished != nil {
				observation.TaskFinished = func(event VerifyTaskFinish) {
					options.TaskFinished(PortfolioTaskFinish{Feature: name, FeatureIndex: index + 1, FeatureTotal: len(names), VerifyTaskFinish: event})
				}
			}
			featureStarted := now()
			verified, blocked, err := run.feature(name, all)
			// The feature a stop signal arrived in is not reported: its run
			// recorded nothing.
			if stopErr := Stopped(ctx); stopErr != nil {
				return result, stopErr
			}
			if err != nil {
				return result, err
			}
			entry.Result, entry.Cause = verified, blocked
			entry.Outcome = featureOutcome(verified, blocked)
			// The duration of a feature is measured when a proof of it ran.
			if len(verified.Outcomes) > 0 {
				elapsed := now().Sub(featureStarted)
				entry.Elapsed = &elapsed
			}
		}
		result.Features = append(result.Features, entry)
	}
	result.Contamination = run.cause
	result.Elapsed = now().Sub(started)
	if run.lend != nil {
		result.Reused = run.lend.reused
	}
	return result, nil
}

// feature verifies one feature of a portfolio run when its turn comes. It
// reads the feature with the calls of a named run, in their order, and proves
// it with the selection of walden verify. The feature is the unit of refusal:
// the second return is the cause that blocks it, and the run goes on to the
// next. An error ends the run.
func (r *verifyRun) feature(name string, all bool) (VerifyResult, string, error) {
	empty := VerifyResult{Feature: name, Checked: r.check}
	feature, err := spec.LoadFeature(r.root, name)
	if err != nil {
		return empty, err.Error(), nil
	}
	resolution := r.links.For(feature.Name)
	readiness, err := ReadinessWithLinks(feature, resolution)
	if err != nil {
		// The one error of the gate is a plan that cannot be parsed.
		return empty, "tasks.md: " + err.Error(), nil
	}
	if readiness.GateBlocked && len(readiness.Blockers) > 0 {
		// Documents that do not allow execution block the feature only when
		// its plan holds a completed task: a specification that is still
		// being written has nothing to verify, and its ledger is not read.
		completed, err := holdsCompletedLeaf(feature)
		switch {
		case err != nil:
			return empty, "tasks.md: " + err.Error(), nil
		case completed:
			return empty, readiness.Blockers[0], nil
		}
		return empty, "", nil
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return empty, "tasks.md: " + err.Error(), nil
	}
	ledger, err := evidence.Load(r.root, feature.Name)
	if err != nil {
		return empty, err.Error(), nil
	}
	ledger.Feature = feature.Name
	current, leafs := evidence.FeatureInputs(feature, tree)
	applySupersededLinks(resolution, tree, leafs)
	// A malformed probe declaration fails the command, as in a named run: it
	// is no fault of the feature. The capture is kept for the whole run.
	if _, err := runProfile(r.ctx, r.root); err != nil {
		return empty, "", err
	}
	result, err := r.prove(provable{feature: feature, tree: tree, ledger: ledger, current: current, leafs: leafs}, verifySelection{all: all, attest: true})
	if err != nil && Stopped(r.ctx) == nil {
		// What is left is a ledger that could not be saved: the outcomes of
		// the proofs that ran are reported, marked as not persisted.
		return result, err.Error(), nil
	}
	return result, "", err
}

// holdsCompletedLeaf reports whether the plan of a feature holds a completed
// leaf task. A feature without a plan holds none.
func holdsCompletedLeaf(feature spec.Feature) (bool, error) {
	if !feature.Tasks.Exists {
		return false, nil
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return false, err
	}
	for _, task := range tree.LeafTasks() {
		if task.Completed {
			return true, nil
		}
	}
	return false, nil
}

// featureOutcome names the one outcome of a feature the run reached. Where
// two apply, the first of blocked, failed and not-run holds.
func featureOutcome(result VerifyResult, blocked string) string {
	switch {
	case blocked != "":
		return OutcomeBlocked
	case len(result.Failed) > 0:
		return OutcomeFailed
	case len(result.NotRun) > 0:
		return OutcomeNotRun
	case len(result.Outcomes) > 0:
		return OutcomeProven
	}
	return OutcomeNothingToVerify
}
