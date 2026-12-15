package workflow

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

// VerifyOutcome separates an accepted execution from final-tree freshness.
// A pure prefix can pass while becoming stale-code after a later mutation.
type VerifyOutcome struct {
	TaskID           string
	State            string
	Passed           bool
	Failure          string
	RecordedIdentity string
	CurrentIdentity  string
	Profile          evidence.Profile
	Assessment       evidence.TaskEvidence
	Elapsed          *time.Duration
	// Reused lists the steps of the proof that took the result of an
	// execution made for an earlier task of a portfolio run. A named run
	// executes every step and lists none.
	Reused []ReusedStep
}

type VerifyResult struct {
	Feature  string
	Task     string   // the selected id; empty without a selection
	Open     []string // completed tasks outside the selection not verified, in plan order
	Outcomes []VerifyOutcome
	Failed   []string
	Checked  bool
	Skipped  []string
	// Kept holds the delivered tasks the run did not prove again, with the
	// commit each was attested on.
	Kept []KeptTask
	// Left holds the tasks whose recorded pass awaits adoption: the run left
	// their proofs alone.
	Left []string
	// Superseded holds the tasks skipped because all of their referenced
	// statements are superseded or retired by newer approved specifications.
	Superseded []SupersededTask
	// NotRun holds the selected tasks whose proof a portfolio run did not
	// start, because the run had become contaminated. A named run has none.
	NotRun            []string
	Pruned            []string
	Warnings          []string
	EvidencePersisted *bool
}

// SupersededTask is a task skipped because newer approved specifications
// supersede or retire all of its referenced statements.
type SupersededTask struct {
	TaskID string
	Links  []evidence.ContractLink
}

// KeptTask is a delivered task a run kept as it was.
type KeptTask struct {
	TaskID string
	Commit string
	Sealed bool
}

// The causes of a contamination.
const (
	// ContaminationProof: the proof of the task changed the working tree.
	ContaminationProof = "proof-changed-tree"
	// ContaminationBoundary: the working tree before the proof of the task
	// differs from the tree the run last saw.
	ContaminationBoundary = "tree-changed-before-proof"
	// ContaminationIdentity: a code identity the proof of the task needed
	// could not be captured.
	ContaminationIdentity = "identity-unavailable"
)

// Contamination is where a run stopped vouching for the tree it proves on:
// the first proof that changed it, the first proof before which it was found
// changed, or the first proof around which no code identity could be captured.
type Contamination struct {
	Feature string
	Task    string
	Cause   string
	Paths   []string
}

// Warning says where a portfolio run became contaminated, that it started no
// further proof and that a new run is needed.
func (c Contamination) Warning() string {
	where := fmt.Sprintf("task %s of %s", c.Task, c.Feature)
	var what string
	switch c.Cause {
	case ContaminationProof:
		what = "proof side effects of " + where + " modified the repository: " + formatBounded(c.Paths)
	case ContaminationBoundary:
		what = "the working tree changed before the proof of " + where + ": " + formatBounded(c.Paths)
	default:
		what = "no code identity could be captured for the proof of " + where + ": restore usable Git"
	}
	return what + "; the run is contaminated and started no further proof: a new run is needed"
}

// VerifyTaskStart identifies an actual selected proof attempt.
type VerifyTaskStart struct {
	TaskID string
	Index  int
	Total  int
}

// VerifyTaskFinish is an execution observation, not final freshness or a
// persistence claim. Its collections never alias the verifier's records.
type VerifyTaskFinish struct {
	TaskID          string
	Index           int
	Total           int
	Passed          bool
	Failure         string
	AssertionResult string
	Integrity       string
	CauseTask       string
	ChangedPaths    []string
	Elapsed         time.Duration
}

// verifySelection decides which completed tasks one invocation re-proves:
// those not verified by default, every one with all, exactly one with task.
// attest is set by walden verify and not by the verify run of adoption: on a
// committed tree it also proves the delivery tasks that hold no attestation.
type verifySelection struct {
	all    bool
	task   string
	attest bool
}

// VerifyOptions configures observation, never proof selection or policy.
// Now is invocation-local; production time.Time values retain monotonic time.
type VerifyOptions struct {
	TaskStarted  func(VerifyTaskStart)
	TaskFinished func(VerifyTaskFinish)
	// StepReused observes a step that takes the result of an earlier
	// execution, when it happens: after the start of the proof of its task
	// and before the end.
	StepReused func(VerifyStepReuse)
	Now        func() time.Time
}

// Verify re-proves one selected feature. Selection is fixed at the initial
// assessment; contamination is sticky and cannot be repaired by restoring
// source bytes within the invocation. Check mode has identical judgments but
// no Walden writes. Commands themselves are not sandboxed or rolled back.
func Verify(ctx context.Context, root, featureName string, all, check bool, runner shell.Runner) (VerifyResult, error) {
	result, err := verify(ctx, root, featureName, verifySelection{all: all, attest: true}, check, runner, nil)
	if err != nil {
		return VerifyResult{}, err
	}
	return result, nil
}

// VerifyTask re-proves one completed leaf task. Records outside the selection,
// orphans included, stay as they are, and the result claims nothing about the
// rest of the feature.
func VerifyTask(ctx context.Context, root, featureName, taskID string, check bool, runner shell.Runner) (VerifyResult, error) {
	result, err := verify(ctx, root, featureName, verifySelection{task: taskID}, check, runner, nil)
	if err != nil {
		return VerifyResult{}, err
	}
	return result, nil
}

// VerifyWithOptions preserves observed results even if their final save fails.
// Verify keeps its compatibility error-return convention; both use this loop.
func VerifyWithOptions(ctx context.Context, root, featureName string, all, check bool, runner shell.Runner, options VerifyOptions) (VerifyResult, error) {
	if options.Now == nil {
		options.Now = time.Now
	}
	return verify(ctx, root, featureName, verifySelection{all: all}, check, runner, &options)
}

// VerifyWithLinkIndex lets adoption share its invocation-owned link facts with
// each named verifier. It preserves the ordinary selection and evidence path.
func VerifyWithLinkIndex(ctx context.Context, root, featureName string, runner shell.Runner, options VerifyOptions, links *consolidate.LinkIndex) (VerifyResult, error) {
	if options.Now == nil {
		options.Now = time.Now
	}
	return verifyWithLinks(ctx, root, featureName, verifySelection{}, false, runner, &options, links)
}

func verify(ctx context.Context, root, featureName string, selection verifySelection, check bool, runner shell.Runner, options *VerifyOptions) (VerifyResult, error) {
	return verifyWithLinks(ctx, root, featureName, selection, check, runner, options, nil)
}

func verifyWithLinks(ctx context.Context, root, featureName string, selection verifySelection, check bool, runner shell.Runner, options *VerifyOptions, links *consolidate.LinkIndex) (VerifyResult, error) {
	if runner == nil {
		return VerifyResult{}, fmt.Errorf("proof runner is required")
	}
	feature, err := spec.LoadFeature(root, featureName)
	if err != nil {
		return VerifyResult{}, err
	}
	if links == nil {
		snapshot, _ := consolidate.LoadSnapshot(root)
		links = consolidate.NewLinkIndex(snapshot)
	}
	resolution := links.For(feature.Name)
	readiness, err := ReadinessWithLinks(feature, resolution)
	if err != nil {
		return VerifyResult{}, err
	}
	if readiness.GateBlocked && len(readiness.Blockers) > 0 {
		return VerifyResult{}, fmt.Errorf("%s", readiness.Blockers[0])
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return VerifyResult{}, err
	}
	current, leafs := evidence.FeatureInputs(feature, tree)
	applySupersededLinks(resolution, tree, leafs)
	if selection.task != "" {
		if err := refuseSuperseded(leafs, selection.task); err != nil {
			return VerifyResult{}, err
		}
		if err := checkTaskSelection(tree, feature.Name, selection.task); err != nil {
			return VerifyResult{}, err
		}
	}
	ledger, err := evidence.Load(root, feature.Name)
	if err != nil {
		return VerifyResult{}, err
	}
	ledger.Feature = feature.Name
	if selection.task != "" {
		// A delivered task is not proven again. The refusal comes before the
		// first effect of the run: no probe, no capture, no proof, no write.
		if err := refuseDelivered(ledger, current, leafs, selection.task); err != nil {
			return VerifyResult{}, err
		}
	}
	run := &verifyRun{ctx: ctx, root: root, check: check, runner: runner, options: options, links: links}
	return run.prove(provable{feature: feature, tree: tree, ledger: ledger, current: current, leafs: leafs}, selection)
}

// provable is a feature whose documents allow execution, as a run reads it
// when its turn comes.
type provable struct {
	feature spec.Feature
	tree    spec.TaskTree
	ledger  evidence.Document
	current evidence.ChainFingerprints
	leafs   []evidence.LeafTask
}

// VerifyStepReuse is the observation of a step that took the result of an
// execution made for an earlier task of a portfolio run: the task of the
// step, with its position among the selected tasks of its feature, and the
// reuse.
type VerifyStepReuse struct {
	TaskID string
	Index  int
	Total  int
	ReusedStep
}

// verifyRun is what one invocation keeps across the proofs it runs: the tree
// it started from, the last tree it saw and its first contamination. A named
// run holds one feature. A portfolio run holds every feature of the root, so
// the tree is captured once and a contamination spans the features.
type verifyRun struct {
	ctx     context.Context
	root    string
	check   bool
	runner  shell.Runner
	options *VerifyOptions
	// contain is set by a portfolio run: once contaminated it starts no
	// further proof, where a named run proves the rest and records it failed.
	contain bool

	captured       bool
	initialCapture evidence.Capture
	initialOK      bool
	previous       evidence.Manifest
	previousOK     bool
	// proofs counts the proofs the run has executed.
	proofs int
	// cause is the first contamination of the run.
	cause *Contamination
	// lend holds the executions that a portfolio run lends to the identical
	// steps of later tasks. A named run has none and executes every step.
	lend *executions
	// links holds the invocation's ownership index, never a cross-command cache.
	links *consolidate.LinkIndex
}

// lender is what the run hands the proof of one task: the executions it
// lends, under the feature of the task. A named run lends nothing and hands
// no lender. A reuse is observed when it happens, inside the proof, with the
// position of the task among the selected tasks of its feature.
func (r *verifyRun) lender(feature, task string, index, total int) *stepLender {
	if r.lend == nil {
		return nil
	}
	lender := &stepLender{runs: r.lend, feature: feature}
	if r.options != nil && r.options.StepReused != nil {
		observe := r.options.StepReused
		lender.reused = func(step ReusedStep) {
			observe(VerifyStepReuse{TaskID: task, Index: index, Total: total, ReusedStep: step})
		}
	}
	return lender
}

// initial is the capture of the tree the run started from, taken before the
// first proof and once for the whole run.
func (r *verifyRun) initial() (evidence.Capture, bool) {
	if !r.captured {
		// The pre-proof capture of each task is the one a record binds, so it
		// is the one that also keeps the commit and the differing paths. The
		// post-proof captures only judge purity and stay identity-only.
		r.initialCapture, r.initialOK = evidence.CaptureTree(r.ctx, identityRunner, r.root)
		r.previous, r.previousOK = r.initialCapture.Manifest, r.initialOK
		r.captured = true
	}
	return r.initialCapture, r.initialOK
}

// contaminate keeps the first contamination of the run.
func (r *verifyRun) contaminate(feature, task, cause string, paths []string) {
	if r.cause == nil {
		r.cause = &Contamination{Feature: feature, Task: task, Cause: cause, Paths: paths}
	}
}

// prove selects and runs the proofs of one feature inside the run, and saves
// its ledger.
func (r *verifyRun) prove(p provable, selection verifySelection) (VerifyResult, error) {
	ctx, root, check, runner, options := r.ctx, r.root, r.check, r.runner, r.options
	feature, tree, ledger, current, leafs := p.feature, p.tree, p.ledger, p.current, p.leafs
	profile, err := runProfile(ctx, root)
	if err != nil {
		return VerifyResult{}, err
	}
	evidence.ResolvePlans(ctx, identityRunner, root, feature, ledger, &current, "")
	initialCapture, initialOK := r.initial()
	// A capture that a stop signal cut short is not a fact.
	if err := Stopped(ctx); err != nil {
		return VerifyResult{}, err
	}
	identity := ""
	if initialOK {
		identity = initialCapture.Manifest.Digest()
	}
	selected := map[string]bool{}
	result := VerifyResult{Feature: feature.Name, Task: selection.task, Checked: check}
	entries := evidence.Derive(ledger, current, identity, initialOK, leafs)
	choice := SelectProofs(entries, selection.all, selection.task, selection.attest && initialOK && initialCapture.Committed())
	for _, id := range choice.Run {
		selected[id] = true
	}
	result.Skipped, result.Left = choice.Skipped, choice.Left
	kept := map[string]bool{}
	for _, id := range choice.Kept {
		kept[id] = true
	}
	superseded := map[string]bool{}
	for _, id := range choice.Superseded {
		superseded[id] = true
	}
	for _, entry := range entries {
		if kept[entry.TaskID] && entry.Attestation != nil {
			result.Kept = append(result.Kept, KeptTask{TaskID: entry.TaskID, Commit: entry.Attestation.Commit, Sealed: entry.Attestation.Sealed})
		}
		if superseded[entry.TaskID] {
			result.Superseded = append(result.Superseded, SupersededTask{TaskID: entry.TaskID, Links: append([]evidence.ContractLink(nil), entry.SupersededBy...)})
		}
	}
	if len(selected) > 0 && !initialOK {
		if !r.contain {
			return VerifyResult{}, fmt.Errorf("verification requires a usable initial code identity; no proofs executed — restore usable Git and retry walden verify %s", feature.Name)
		}
		// A portfolio run without a tree to bind starts no proof and writes
		// nothing: the feature and the ones after it are not run.
		r.contaminate(feature.Name, choice.Run[0], ContaminationIdentity, nil)
		result.NotRun = append([]string(nil), choice.Run...)
		return result, nil
	}
	if selection.task == "" {
		planIDs := map[string]bool{}
		for _, leaf := range leafs {
			planIDs[leaf.ID] = true
		}
		for id := range ledger.Tasks {
			if !planIDs[id] {
				result.Pruned = append(result.Pruned, id)
			}
		}
		sort.Strings(result.Pruned)
	}

	var poisoned []string
	verifiedAt := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	position := 0
	for _, task := range tree.LeafTasks() {
		if !selected[task.ID] {
			continue
		}
		// A task the run meets after its contamination costs no capture.
		if r.contain && r.cause != nil {
			result.NotRun = append(result.NotRun, task.ID)
			continue
		}
		// A new capture precedes every proof but the first of the run.
		preCapture, preOK := initialCapture, initialOK
		if r.proofs > 0 {
			preCapture, preOK = evidence.CaptureTree(ctx, identityRunner, root)
		}
		// A stop signal ends the run: no further proof, no record, no write.
		if err := Stopped(ctx); err != nil {
			return result, err
		}
		pre := preCapture.Manifest
		priorContamination := r.cause != nil
		var policyProblems []string
		if priorContamination {
			poisoned = append(poisoned, task.ID)
			policyProblems = append(policyProblems, fmt.Sprintf("verification contaminated by task %s; a new clean invocation is required", r.cause.Task))
		}
		var boundaryPaths []string
		if preOK && r.previousOK {
			boundaryPaths = evidence.DiffPaths(r.previous, pre)
		}
		if len(boundaryPaths) > 0 {
			policyProblems = append(policyProblems, "code changed before this proof: "+formatBounded(boundaryPaths))
			r.contaminate(feature.Name, task.ID, ContaminationBoundary, boundaryPaths)
		}
		if !preOK {
			policyProblems = append(policyProblems, "required pre-proof code identity unavailable")
			r.contaminate(feature.Name, task.ID, ContaminationIdentity, nil)
		}
		if r.contain && r.cause != nil {
			// A portfolio run starts no proof on a tree it cannot vouch for.
			// The tree it found is the last it saw, so the states it reports
			// for this feature are read against it.
			r.previous, r.previousOK = pre, preOK
			result.NotRun = append(result.NotRun, task.ID)
			continue
		}
		position++
		var started time.Time
		var elapsed *time.Duration
		if options != nil {
			if options.TaskStarted != nil {
				options.TaskStarted(VerifyTaskStart{TaskID: task.ID, Index: position, Total: len(selected)})
			}
			started = options.Now()
		}
		run, proofErr := executeProof(proofContext(ctx, root, feature.Name, task.ID), runner, toExecutableTask(task), r.lender(feature.Name, task.ID, position, len(selected)))
		if err := Stopped(ctx); err != nil {
			return result, err
		}
		result.Warnings = append(result.Warnings, run.warnings...)
		if options != nil {
			duration := options.Now().Sub(started)
			elapsed = &duration
		}
		post, postOK := evidence.CaptureManifest(ctx, identityRunner, root)
		if err := Stopped(ctx); err != nil {
			return result, err
		}
		var changed []string
		if preOK && postOK {
			changed = evidence.DiffPaths(pre, post)
		}
		if !postOK {
			policyProblems = append(policyProblems, "required post-proof code identity unavailable")
			r.contaminate(feature.Name, task.ID, ContaminationIdentity, nil)
		}
		if len(changed) > 0 {
			policyProblems = append(policyProblems, fmt.Sprintf("working tree changed while task %s proof ran: modified paths: %s", task.ID, formatBounded(changed)))
			r.contaminate(feature.Name, task.ID, ContaminationProof, changed)
		}
		facts := &evidence.ExecutionFacts{Origin: "verify", Policy: evidence.VerifyPolicy, Integrity: "pure", AssertionResult: evidence.ResultPassed}
		if preOK {
			facts.BeforeCodeIdentity = pre.Digest()
		}
		if postOK {
			facts.AfterCodeIdentity = post.Digest()
		}
		if proofErr != nil {
			facts.AssertionResult = evidence.ResultFailed
		}
		switch {
		case !preOK || !postOK:
			facts.Integrity = "identity-unavailable"
		case priorContamination || len(boundaryPaths) > 0:
			facts.Integrity = "contaminated"
		case len(changed) > 0:
			facts.Integrity = "mutated"
		}
		if len(policyProblems) > 0 {
			facts.CauseTask = r.cause.Task
		}
		facts.ChangedPaths = changed
		if len(boundaryPaths) > 0 {
			facts.ChangedPaths = append(append([]string(nil), boundaryPaths...), changed...)
		}
		record := evidence.Record{
			TaskFingerprint: spec.TaskDefinitionFingerprint(task), TaskFingerprintScheme: spec.TaskFingerprintScheme,
			RequirementsFingerprint: current.Requirements, DesignFingerprint: current.Design,
			TasksFingerprint: feature.Tasks.ApprovedFingerprint, CodeIdentity: facts.BeforeCodeIdentity,
			Profile: profile, Steps: run.steps, Result: evidence.ResultPassed, VerifiedAt: verifiedAt, Execution: facts,
		}
		if preOK {
			record.Tree = preCapture.Facts()
		}
		record.Statements = statementFacts(feature.Requirements.Body, task.Requirements, task.Proof)
		outcome := VerifyOutcome{TaskID: task.ID, Passed: true, Profile: profile, Elapsed: elapsed, Reused: run.reused}
		if proofErr != nil {
			outcome.Failure = proofErr.Error()
		}
		if len(policyProblems) > 0 {
			if outcome.Failure != "" {
				outcome.Failure += "; "
			}
			outcome.Failure += "verification policy: " + strings.Join(policyProblems, "; ")
		}
		if outcome.Failure != "" {
			record.Result, outcome.Passed = evidence.ResultFailed, false
			result.Failed = append(result.Failed, task.ID)
			if old, exists := ledger.Tasks[task.ID]; exists {
				if drift := evidence.DiffProfile(old.Profile, profile); len(drift) > 0 {
					outcome.Failure += "; environment drift: " + formatProfileDrift(drift)
				}
			}
		}
		// A delivery proof that passed is attested when the tree it ran on
		// was the tree of its commit. The pre-proof capture is the one the
		// record binds, and a rejected run holds no pass to attest.
		if task.Proof.Delivery && preOK {
			record.Attestation = evidence.Attest(record, preCapture)
		}
		// Check mode uses the same in-memory ledger; only Save is suppressed.
		ledger.Tasks[task.ID] = record
		result.Outcomes = append(result.Outcomes, outcome)
		r.previous, r.previousOK = post, postOK
		r.proofs++
		if options != nil && options.TaskFinished != nil {
			options.TaskFinished(VerifyTaskFinish{
				TaskID: task.ID, Index: position, Total: len(selected),
				Passed: outcome.Passed, Failure: outcome.Failure,
				AssertionResult: facts.AssertionResult, Integrity: facts.Integrity,
				CauseTask: facts.CauseTask, ChangedPaths: append([]string(nil), facts.ChangedPaths...),
				Elapsed: *elapsed,
			})
		}
	}
	// A feature the run did not finish keeps its orphaned entries: the run
	// writes to it only the records of the proofs that ran.
	if len(result.NotRun) > 0 {
		result.Pruned = nil
	}
	finalIdentity := ""
	if r.previousOK {
		finalIdentity = r.previous.Digest()
	}
	assessments := map[string]evidence.TaskEvidence{}
	for _, entry := range evidence.Derive(ledger, current, finalIdentity, r.previousOK, leafs) {
		assessments[entry.TaskID] = entry
		// A delivered or superseded task is not among the completed tasks that
		// are not verified: nothing is left to prove for it.
		if selection.task != "" && entry.TaskID != selection.task && entry.State != evidence.StatePending && entry.State != evidence.StateVerified && entry.State != evidence.StateDelivered && entry.State != evidence.StateSuperseded {
			result.Open = append(result.Open, entry.TaskID)
		}
	}
	for i := range result.Outcomes {
		entry := assessments[result.Outcomes[i].TaskID]
		result.Outcomes[i].State = entry.State
		result.Outcomes[i].RecordedIdentity = entry.RecordedIdentity
		result.Outcomes[i].CurrentIdentity = entry.CurrentIdentity
		result.Outcomes[i].Assessment = entry
	}
	// A portfolio run names its contamination once, for the whole run.
	if !r.contain && r.cause != nil {
		warning := "verification integrity unavailable after task " + r.cause.Task
		if len(r.cause.Paths) > 0 {
			warning = "proof side effects modified the repository: " + formatBounded(r.cause.Paths)
		}
		warning += "; run contamination remains until a new valid invocation"
		if len(poisoned) > 0 {
			warning += "; tasks re-proven on the modified tree: " + strings.Join(poisoned, ", ")
		}
		result.Warnings = append(result.Warnings, warning)
	}
	if len(result.Open) > 0 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%d other completed task(s) not verified: %s", len(result.Open), formatBounded(result.Open)))
	}
	// Nothing of a stopped run is persisted.
	if err := Stopped(ctx); err != nil {
		return result, err
	}
	if !check && (len(result.Outcomes) > 0 || len(result.Pruned) > 0) {
		for _, id := range result.Pruned {
			delete(ledger.Tasks, id)
		}
		persisted := false
		result.EvidencePersisted = &persisted
		if err := evidence.Save(root, ledger); err != nil {
			return result, fmt.Errorf("persist refreshed evidence: %w", err)
		}
		persisted = true
	}
	return result, nil
}

// checkTaskSelection accepts only a completed leaf of the plan. It runs ahead
// of the first effect of the path, so a wrong id executes nothing.
func checkTaskSelection(tree spec.TaskTree, feature, id string) error {
	for _, task := range tree.LeafTasks() {
		if task.ID != id {
			continue
		}
		if !task.Completed {
			return fmt.Errorf("task %q is not completed: run walden task complete %s %s", id, feature, id)
		}
		return nil
	}
	return fmt.Errorf("task %q is not a leaf task of %s", id, feature)
}

// applySupersededLinks populates SupersededBy on every leaf whose referenced
// defined statements all carry effective supersedes or retires links.
func applySupersededLinks(resolution consolidate.LinkResolution, tree spec.TaskTree, leafs []evidence.LeafTask) {
	byTask, _ := resolution.TaskLinks(tree.LeafTasks())
	if len(byTask) == 0 {
		return
	}
	for i := range leafs {
		links := byTask[leafs[i].ID]
		if len(links) == 0 {
			continue
		}
		converted := make([]evidence.ContractLink, 0, len(links))
		for _, link := range links {
			converted = append(converted, evidence.ContractLink{Kind: link.Kind, By: link.Source})
		}
		leafs[i].SupersededBy = converted
	}
}

// refuseSuperseded rejects a run that names a superseded task before any probe,
// proof, or write.
func refuseSuperseded(leafs []evidence.LeafTask, id string) error {
	for _, leaf := range leafs {
		if leaf.ID == id && len(leaf.SupersededBy) > 0 {
			parts := make([]string, 0, len(leaf.SupersededBy))
			for _, link := range leaf.SupersededBy {
				parts = append(parts, fmt.Sprintf("%s by %s", consolidate.LinkPastTense(link.Kind), link.By))
			}
			return fmt.Errorf("task %q is superseded (%s) and is not run again", id, strings.Join(parts, ", "))
		}
	}
	return nil
}

// refuseDelivered rejects a run that names a delivered task. The state is
// derived without a code identity, which the reading of an attestation does
// not need, so nothing is asked of git either.
func refuseDelivered(ledger evidence.Document, current evidence.ChainFingerprints, leafs []evidence.LeafTask, id string) error {
	for _, entry := range evidence.Derive(ledger, current, "", false, leafs) {
		if entry.TaskID == id && entry.State == evidence.StateDelivered && entry.Attestation != nil {
			return fmt.Errorf(
				"task %q is delivered: its proof was attested at commit %s and is not run again — a delivered task is proven again only after its declaration or its proof changes in the approved plan, or after a statement it names changes",
				id, entry.Attestation.Commit,
			)
		}
	}
	return nil
}

func formatProfileDrift(drifts []evidence.ProfileDrift) string {
	parts := make([]string, 0, len(drifts))
	for _, drift := range drifts {
		parts = append(parts, fmt.Sprintf("%s: recorded %q → current %q", drift.Key, drift.Recorded, drift.Current))
	}
	return strings.Join(parts, ", ")
}

func formatBounded(items []string) string {
	const maxListed = 10
	if len(items) <= maxListed {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s, +%d more", strings.Join(items[:maxListed], ", "), len(items)-maxListed)
}

func toExecutableTask(task *spec.Task) ExecutableTask {
	return ExecutableTask{ID: task.ID, Title: task.Title, ParentID: task.ParentID,
		Completed: task.Completed, Level: task.Level, Requirements: append([]string(nil), task.Requirements...),
		DesignRefs: append([]string(nil), task.DesignRefs...), Verification: task.Verification, Proof: task.Proof}
}

// EvidenceReading is what `evidence status` shows: each task's assessment
// with the explanation of what changed since its record was written.
type EvidenceReading struct {
	Feature string
	Entries []evidence.TaskEvidence
	// Current is what the current identity is made of, nil when no
	// identity could be captured.
	Current *evidence.CurrentTree
}

// EvidenceReport is a diagnostic view, not the probe-free migration surface:
// it retains profile probes. Adoption planning and release do not call it.
func EvidenceReport(ctx context.Context, root, featureName string) (string, []evidence.TaskEvidence, error) {
	reading, err := ReadEvidence(ctx, root, featureName)
	if err != nil {
		return "", nil, err
	}
	return reading.Feature, reading.Entries, nil
}

// ReadEvidence derives the states as every evidence consumer does and then
// explains them. The explanations are a second reading of the same records:
// they are computed after Derive and never passed back to it. Git is asked
// once for the current tree and once for each distinct recorded commit that
// a stale record names, however many tasks were recorded at it.
func ReadEvidence(ctx context.Context, root, featureName string) (EvidenceReading, error) {
	feature, err := spec.LoadFeature(root, featureName)
	if err != nil {
		return EvidenceReading{}, err
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return EvidenceReading{}, err
	}
	ledger, err := evidence.Load(root, feature.Name)
	if err != nil {
		return EvidenceReading{}, err
	}
	currentProfile, err := runProfile(ctx, root)
	if err != nil {
		return EvidenceReading{}, err
	}
	capture, identityOK := evidence.CaptureTree(ctx, identityRunner, root)
	identity := ""
	if identityOK {
		identity = capture.Manifest.Digest()
	}
	snapshot, _ := consolidate.LoadSnapshot(root)
	current, leafs := evidence.FeatureInputs(feature, tree)
	applySupersededLinks(consolidate.NewLinkIndex(snapshot).For(feature.Name), tree, leafs)
	evidence.ResolvePlans(ctx, identityRunner, root, feature, ledger, &current, "")
	entries := evidence.Derive(ledger, current, identity, identityOK, leafs)

	listings := map[string]evidence.CommitListing{}
	statements := spec.StatementFingerprints(feature.Requirements.Body)
	for i := range entries {
		if entries[i].State == evidence.StateSuperseded {
			continue
		}
		entries[i].ProfileDrift = evidence.DiffProfile(entries[i].RecordedProfile, currentProfile)

		record, recorded := ledger.Tasks[entries[i].TaskID]
		if !recorded {
			continue
		}
		if commit, needed := commitToList(record, entries[i]); needed {
			if _, listed := listings[commit]; !listed {
				listings[commit] = evidence.ListCommit(ctx, identityRunner, root, commit)
			}
		}
		entries[i].RecordedDurationMS = evidence.RecordedDuration(record)
		entries[i].Explanation = evidence.Explain(record, entries[i], evidence.ExplainInput{
			Feature:    feature.Name,
			Current:    capture.Manifest,
			Listings:   listings,
			Chain:      current,
			Statements: statements,
		})
	}
	reading := EvidenceReading{Feature: feature.Name, Entries: entries}
	if identityOK {
		reading.Current = capture.Current()
	}
	return reading, nil
}

// commitToList reports the recorded commit whose tree an explanation needs:
// only a stale record that kept its commit and its paths has one.
func commitToList(record evidence.Record, entry evidence.TaskEvidence) (string, bool) {
	// A delivered or superseded task is not explained, so git is asked nothing for it.
	if entry.State == evidence.StateDelivered || entry.State == evidence.StateSuperseded {
		return "", false
	}
	if entry.CodeFreshness != "stale" || record.Tree == nil || record.Tree.Commit == "" || record.Tree.PathsOmitted > 0 {
		return "", false
	}
	return record.Tree.Commit, true
}
