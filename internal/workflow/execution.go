package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

// ExecutableTask is the workflow-facing execution view of one runnable leaf task.
type ExecutableTask struct {
	ID           string
	Title        string
	ParentID     string
	Completed    bool
	Level        int
	Requirements []string
	DesignRefs   []string
	Verification string
	Proof        spec.VerificationSpec
}

// ExecutionReadiness captures whether a feature can enter deterministic execution.
type ExecutionReadiness struct {
	Feature          string
	Runnable         bool
	CurrentPhase     Phase
	BlockingDocument string
	NextTask         *ExecutableTask
	Blockers         []string
	NextAction       string
	// GateBlocked distinguishes approval/freshness gate blockers from an
	// exhausted implementation plan: gates must fail commands, a finished
	// plan must not.
	GateBlocked bool
	// EvidenceWarnings surface completed tasks whose evidence is not
	// verified — the honest answer to "the plan is complete" after specs
	// or code moved underneath it.
	EvidenceWarnings []string
}

// TaskStartContext is the deterministic execution context returned when a task starts.
type TaskStartContext struct {
	Feature      string
	CurrentPhase Phase
	Task         ExecutableTask
	NextAction   string
}

// TaskCompletionResult is the deterministic outcome of a proof-gated task completion.
type TaskCompletionResult struct {
	Feature        string
	CurrentPhase   Phase
	Task           ExecutableTask
	CompletedTasks []string
	ProofCommand   string
	NextAction     string
	Warnings       []string
}

// BatchCompletionResult is the deterministic outcome of completing multiple runnable leaf tasks in order.
type BatchCompletionResult struct {
	Feature                string
	CurrentPhase           Phase
	CompletedTasks         []string
	CompletedLeafTasks     []string
	AutoCompletedParentIDs []string
	FailedTask             string
	Failure                string
	NextAction             string
	Warnings               []string
}

// LoadExecutionReadiness loads and resolves execution readiness for a feature.
func LoadExecutionReadiness(root, featureName string) (ExecutionReadiness, error) {
	feature, err := spec.LoadFeature(root, featureName)
	if err != nil {
		return ExecutionReadiness{}, err
	}

	snapshot, _ := consolidate.LoadSnapshot(root)
	resolution := consolidate.NewLinkIndex(snapshot).For(feature.Name)
	return executionReadinessWithEvidence(root, feature, resolution)
}

func executionReadinessWithEvidence(root string, feature spec.Feature, resolution consolidate.LinkResolution) (ExecutionReadiness, error) {
	readiness, err := ReadinessWithLinks(feature, resolution)
	if err != nil {
		return ExecutionReadiness{}, err
	}
	if !readiness.GateBlocked {
		readiness.EvidenceWarnings = evidenceWarnings(context.Background(), root, feature, resolution)
	}
	return readiness, nil
}

// evidenceWarnings derives the evidence states of completed tasks and
// summarizes every non-verified one. Gate blockers already tell the chain
// story, so this runs only on an unblocked chain.
func evidenceWarnings(ctx context.Context, root string, feature spec.Feature, resolution consolidate.LinkResolution) []string {
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return nil
	}

	current, leafs := evidence.FeatureInputs(feature, tree)
	applySupersededLinks(resolution, tree, leafs)
	anyCompleted := false
	for _, task := range leafs {
		if task.Completed {
			anyCompleted = true
		}
	}
	if !anyCompleted {
		return nil
	}

	ledger, err := evidence.Load(root, feature.Name)
	if err != nil {
		return []string{fmt.Sprintf("evidence: ledger unreadable (%v) — retain %s and inspect it with a compatible reader", err, evidence.DocumentPath(root, feature.Name))}
	}
	identity, identityOK := evidence.Identity(ctx, identityRunner, root)
	evidence.ResolvePlans(ctx, identityRunner, root, feature, ledger, &current, "")
	notVerified := []string{}
	for _, derived := range evidence.Derive(ledger, current, identity, identityOK, leafs) {
		// A delivered or superseded task is not among the tasks that are not
		// verified: its proof is not run again.
		if derived.State == evidence.StateVerified || derived.State == evidence.StatePending || derived.State == evidence.StateDelivered || derived.State == evidence.StateSuperseded {
			continue
		}
		notVerified = append(notVerified, fmt.Sprintf("%s (%s): %s", derived.TaskID, derived.State, derived.GapSummary()))
	}
	if len(notVerified) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("evidence: %d completed task(s) not verified — %s; inspect scope/gaps with `walden adopt %s`, then request applicable proofs with `walden verify %s`", len(notVerified), strings.Join(notVerified, ", "), feature.Name, feature.Name)}
}

// ResolveExecutionReadiness determines whether execution can start and which task is next.
func ResolveExecutionReadiness(feature spec.Feature) (ExecutionReadiness, error) {
	var resolution consolidate.LinkResolution
	if root := rootFromFeature(feature); root != "" {
		if snapshot, err := consolidate.LoadSnapshot(root); err == nil {
			resolution = consolidate.NewLinkIndex(snapshot).For(feature.Name)
		}
	}
	return ReadinessWithLinks(feature, resolution)
}

// ReadinessWithLinks reuses the judgment's captured ownership decisions.
func ReadinessWithLinks(feature spec.Feature, resolution consolidate.LinkResolution) (ExecutionReadiness, error) {
	state := ResolveFeatureState(feature)
	readiness := ExecutionReadiness{
		Feature:      feature.Name,
		CurrentPhase: state.CurrentPhase,
		NextAction:   state.NextAction,
	}

	if blockingDocument, blockers := executionBlockers(state); len(blockers) > 0 {
		readiness.BlockingDocument = blockingDocument
		readiness.Blockers = blockers
		readiness.GateBlocked = true
		return readiness, nil
	}

	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return ExecutionReadiness{}, err
	}

	supersededTasks, _ := resolution.TaskLinks(tree.LeafTasks())
	for _, task := range tree.LeafTasks() {
		if task.Completed || len(supersededTasks[task.ID]) > 0 {
			continue
		}

		readiness.Runnable = true
		readiness.NextTask = &ExecutableTask{
			ID:           task.ID,
			Title:        task.Title,
			ParentID:     task.ParentID,
			Completed:    task.Completed,
			Level:        task.Level,
			Requirements: append([]string(nil), task.Requirements...),
			DesignRefs:   append([]string(nil), task.DesignRefs...),
			Verification: task.Verification,
			Proof:        task.Proof,
		}
		readiness.NextAction = fmt.Sprintf("Start task %s", task.ID)
		return readiness, nil
	}

	readiness.BlockingDocument = "tasks.md"
	readiness.Blockers = []string{"implementation plan has no remaining runnable leaf tasks"}
	readiness.NextAction = "No runnable tasks remain; implementation plan is complete"
	return readiness, nil
}

// rootFromFeature derives the Walden root directory from a loaded feature's
// `.walden/specs/<name>` path without changing ResolveExecutionReadiness's signature.
func rootFromFeature(feature spec.Feature) string {
	dir := feature.Root
	if dir == "" && feature.Requirements.Path != "" {
		dir = filepath.Dir(feature.Requirements.Path)
	}
	if dir == "" {
		return ""
	}
	specsDir := filepath.Dir(dir)
	if filepath.Base(specsDir) != "specs" {
		return ""
	}
	waldenDir := filepath.Dir(specsDir)
	if filepath.Base(waldenDir) != ".walden" {
		return ""
	}
	return filepath.Dir(waldenDir)
}

func executionBlockers(state FeatureState) (string, []string) {
	switch {
	case !state.Requirements.Exists:
		return "requirements.md", []string{"requirements.md must be approved and fresh before execution"}
	case state.Requirements.Status != "approved":
		return "requirements.md", []string{"requirements.md must be approved and fresh before execution"}
	case !state.Requirements.Fresh:
		return "requirements.md", []string{staleDocumentMessage("requirements.md", state.Requirements)}
	case !state.Design.Exists:
		return "design.md", []string{"design.md must be approved and fresh before execution"}
	case state.Design.Status != "approved":
		return "design.md", []string{"design.md must be approved and fresh before execution"}
	case !state.Design.Fresh:
		return "design.md", []string{staleChainMessage("design.md", "requirements.md", state.Design)}
	case !state.Tasks.Exists:
		return "tasks.md", []string{"tasks.md must be approved and fresh before execution"}
	case state.Tasks.Status != "approved":
		return "tasks.md", []string{"tasks.md must be approved and fresh before execution"}
	case !state.Tasks.Fresh:
		return "tasks.md", []string{staleChainMessage("tasks.md", "design.md", state.Tasks)}
	default:
		return "", nil
	}
}

// StartTask resolves and validates the next executable task context without mutating task state.
func StartTask(root, featureName, taskID string) (TaskStartContext, error) {
	feature, err := spec.LoadFeature(root, featureName)
	if err != nil {
		return TaskStartContext{}, err
	}

	state := ResolveFeatureState(feature)
	if _, blockers := executionBlockers(state); len(blockers) > 0 {
		return TaskStartContext{}, fmt.Errorf("%s", blockers[0])
	}

	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		return TaskStartContext{}, err
	}

	nextRunnable := nextRunnableTask(tree)
	selected := nextRunnable
	if taskID != "" {
		task, ok := tree.FindTask(taskID)
		if !ok {
			return TaskStartContext{}, fmt.Errorf("task %q does not exist", taskID)
		}
		if len(task.Children) > 0 {
			return TaskStartContext{}, fmt.Errorf("task %q is not an executable leaf task", taskID)
		}
		if task.Completed {
			return TaskStartContext{}, fmt.Errorf("task %q is already completed", taskID)
		}
		if nextRunnable == nil || task.ID != nextRunnable.ID {
			blockingID := ""
			if nextRunnable != nil {
				blockingID = nextRunnable.ID
			}
			if blockingID != "" {
				return TaskStartContext{}, fmt.Errorf("task %q is blocked by incomplete prerequisite task %q", taskID, blockingID)
			}
			return TaskStartContext{}, fmt.Errorf("task %q cannot start", taskID)
		}

		selected = &ExecutableTask{
			ID:           task.ID,
			Title:        task.Title,
			ParentID:     task.ParentID,
			Completed:    task.Completed,
			Level:        task.Level,
			Requirements: append([]string(nil), task.Requirements...),
			DesignRefs:   append([]string(nil), task.DesignRefs...),
			Verification: task.Verification,
			Proof:        task.Proof,
		}
	}

	if selected == nil {
		return TaskStartContext{}, fmt.Errorf("implementation plan has no remaining runnable leaf tasks")
	}

	return TaskStartContext{
		Feature:      feature.Name,
		CurrentPhase: state.CurrentPhase,
		Task:         *selected,
		NextAction:   fmt.Sprintf("Implement the task, run %s, then complete task %s", selected.Verification, selected.ID),
	}, nil
}

func nextRunnableTask(tree spec.TaskTree) *ExecutableTask {
	for _, task := range tree.LeafTasks() {
		if task.Completed {
			continue
		}

		return &ExecutableTask{
			ID:           task.ID,
			Title:        task.Title,
			ParentID:     task.ParentID,
			Completed:    task.Completed,
			Level:        task.Level,
			Requirements: append([]string(nil), task.Requirements...),
			DesignRefs:   append([]string(nil), task.DesignRefs...),
			Verification: task.Verification,
			Proof:        task.Proof,
		}
	}

	return nil
}

// identityRunner executes the read-only git invocations behind the code
// identity. It is a seam so tests control identity outcomes without
// consuming the proof runner's scripted responses.
var identityRunner shell.Runner = shell.NewExecRunner()

// CompleteTask runs the declared proof for a leaf task and marks it complete only if the proof succeeds.
func CompleteTask(ctx context.Context, root, featureName, taskID string, runner shell.Runner) (TaskCompletionResult, error) {
	return completeTaskWithLinks(ctx, root, featureName, taskID, runner, nil)
}

// A batch shares only its link resolution. Every task still reloads documents,
// executes its own proof and captures the resulting whole-code identity.
func completeTaskWithLinks(ctx context.Context, root, featureName, taskID string, runner shell.Runner, resolution *consolidate.LinkResolution) (TaskCompletionResult, error) {
	if runner == nil {
		return TaskCompletionResult{}, fmt.Errorf("proof runner is required")
	}

	startContext, err := StartTask(root, featureName, taskID)
	if err != nil {
		return TaskCompletionResult{}, err
	}

	// Captured before the proof runs: a malformed probe declaration must
	// fail the command before any work executes.
	profile, err := runProfile(ctx, root)
	if err != nil {
		return TaskCompletionResult{}, err
	}

	run, err := executeProof(proofContext(ctx, root, startContext.Feature, startContext.Task.ID), runner, startContext.Task, nil)
	if err != nil {
		return TaskCompletionResult{}, err
	}

	feature, err := spec.LoadFeature(root, featureName)
	if err != nil {
		return TaskCompletionResult{}, err
	}

	completedAt := time.Now().UTC().Format("2006-01-02T15:04:05Z")

	// Evidence is recorded before the checkbox moves: a completion the
	// ledger cannot remember is a completion that did not happen.
	// One capture gives the identity and the facts that explain it later:
	// the commit and the paths that differ from it after the proof.
	capture, identityOK := evidence.CaptureTree(ctx, identityRunner, root)
	// A stop signal that arrived after the proof ends the command before
	// anything is recorded: the capture it interrupted is not a fact.
	if err := Stopped(ctx); err != nil {
		return TaskCompletionResult{}, err
	}
	identity := ""
	var tree *evidence.TreeFacts
	if identityOK {
		identity = capture.Manifest.Digest()
		tree = capture.Facts()
	}
	warnings := append([]string{}, run.warnings...)
	if !identityOK {
		warnings = append(warnings, "code identity unavailable (git not usable here); evidence recorded without it")
	}

	ledger, err := evidence.Load(root, feature.Name)
	if err != nil {
		return TaskCompletionResult{}, err
	}
	ledger.Feature = feature.Name
	facts := &evidence.ExecutionFacts{
		Origin: "complete", Policy: evidence.CompletionPolicy, AssertionResult: evidence.ResultPassed,
		Integrity: "post-state", AfterCodeIdentity: identity,
	}
	if !identityOK {
		facts.Integrity = "identity-unavailable"
	}
	record := evidence.Record{
		TaskFingerprint:         executableTaskFingerprint(startContext.Task),
		TaskFingerprintScheme:   spec.TaskFingerprintScheme,
		Execution:               facts,
		RequirementsFingerprint: feature.Requirements.Fields["approved_fingerprint"],
		DesignFingerprint:       feature.Design.Fields["approved_fingerprint"],
		TasksFingerprint:        feature.Tasks.Fields["approved_fingerprint"],
		CodeIdentity:            identity,
		Tree:                    tree,
		Statements:              statementFacts(feature.Requirements.Body, startContext.Task.Requirements, startContext.Task.Proof),
		Profile:                 profile,
		Steps:                   run.steps,
		Result:                  evidence.ResultPassed,
		VerifiedAt:              completedAt,
	}
	// A delivery proof that passed is attested when the tree it left is the
	// tree of its commit. The capture is the one the record is bound to.
	if startContext.Task.Proof.Delivery && identityOK {
		record.Attestation = evidence.Attest(record, capture)
	}
	ledger.Tasks[startContext.Task.ID] = record
	if err := evidence.Save(root, ledger); err != nil {
		return TaskCompletionResult{}, fmt.Errorf("record evidence before completion: %w", err)
	}
	updatedTasks, completedTasks, err := spec.MarkTaskCompleteWithCascade(feature.Tasks, startContext.Task.ID, completedAt)
	if err != nil {
		return TaskCompletionResult{}, err
	}
	if err := spec.SaveDocument(updatedTasks); err != nil {
		return TaskCompletionResult{}, err
	}

	feature.Tasks = updatedTasks
	var readiness ExecutionReadiness
	if resolution == nil {
		readiness, err = ResolveExecutionReadiness(feature)
	} else {
		readiness, err = ReadinessWithLinks(feature, *resolution)
	}
	if err != nil {
		return TaskCompletionResult{}, err
	}

	return TaskCompletionResult{
		Feature:        feature.Name,
		CurrentPhase:   startContext.CurrentPhase,
		Task:           startContext.Task,
		CompletedTasks: completedTasks,
		ProofCommand:   run.display,
		NextAction:     readiness.NextAction,
		Warnings:       warnings,
	}, nil
}

// CompleteAllTasks completes runnable leaf tasks in plan order until the plan is exhausted or one proof fails.
func CompleteAllTasks(ctx context.Context, root, featureName string, runner shell.Runner) (BatchCompletionResult, error) {
	if runner == nil {
		return BatchCompletionResult{}, fmt.Errorf("proof runner is required")
	}

	completedTasks := []string{}
	completedLeafTasks := []string{}
	autoCompletedParentIDs := []string{}
	var warnings []string
	var resolution *consolidate.LinkResolution

	for {
		// Reload the selected feature even at exhaustion: only link facts are
		// invocation-local, never readiness, task definitions or proof state.
		feature, err := spec.LoadFeature(root, featureName)
		if err != nil {
			return BatchCompletionResult{}, err
		}
		if resolution == nil {
			snapshot, _ := consolidate.LoadSnapshot(root)
			captured := consolidate.NewLinkIndex(snapshot).For(feature.Name)
			resolution = &captured
		}
		readiness, err := executionReadinessWithEvidence(root, feature, *resolution)
		if err != nil {
			return BatchCompletionResult{}, err
		}
		if !readiness.Runnable || readiness.NextTask == nil {
			if readiness.GateBlocked && len(readiness.Blockers) > 0 {
				return BatchCompletionResult{
					Feature:                readiness.Feature,
					CurrentPhase:           readiness.CurrentPhase,
					CompletedTasks:         completedTasks,
					CompletedLeafTasks:     completedLeafTasks,
					AutoCompletedParentIDs: autoCompletedParentIDs,
					NextAction:             readiness.NextAction,
					Warnings:               warnings,
				}, fmt.Errorf("%s", readiness.Blockers[0])
			}
			return BatchCompletionResult{
				Feature:                readiness.Feature,
				CurrentPhase:           readiness.CurrentPhase,
				CompletedTasks:         completedTasks,
				CompletedLeafTasks:     completedLeafTasks,
				AutoCompletedParentIDs: autoCompletedParentIDs,
				NextAction:             readiness.NextAction,
				Warnings:               warnings,
			}, nil
		}

		result, err := completeTaskWithLinks(ctx, root, featureName, readiness.NextTask.ID, runner, resolution)
		if err != nil {
			return BatchCompletionResult{
				Feature:                readiness.Feature,
				CurrentPhase:           readiness.CurrentPhase,
				CompletedTasks:         completedTasks,
				CompletedLeafTasks:     completedLeafTasks,
				AutoCompletedParentIDs: autoCompletedParentIDs,
				FailedTask:             readiness.NextTask.ID,
				Failure:                err.Error(),
				NextAction:             fmt.Sprintf("Fix failing proof for task %s and rerun batch completion", readiness.NextTask.ID),
				Warnings:               warnings,
			}, err
		}

		completedTasks = append(completedTasks, result.CompletedTasks...)
		completedLeafTasks = append(completedLeafTasks, result.Task.ID)
		warnings = append(warnings, result.Warnings...)
		for _, completedTaskID := range result.CompletedTasks {
			if completedTaskID != result.Task.ID {
				autoCompletedParentIDs = append(autoCompletedParentIDs, completedTaskID)
			}
		}
	}
}

type proofCommand struct {
	Name         string
	Args         []string
	Display      string
	ExpectExit   int
	ExpectOutput string
	Timeout      time.Duration
	TimeoutLabel string
}

// defaultProofStepTimeout bounds every proof step without a declared timeout:
// a hung proof must fail its command, never block it indefinitely. The label
// is what failure messages name for the default budget.
const (
	defaultProofStepTimeout      = 10 * time.Minute
	defaultProofStepTimeoutLabel = "10m"
)

func resolveProofCommands(task ExecutableTask) ([]proofCommand, string, error) {
	if len(task.Proof.Steps) > 0 {
		commands := make([]proofCommand, 0, len(task.Proof.Steps))
		for _, step := range task.Proof.Steps {
			if len(step.Argv) == 0 {
				return nil, "", fmt.Errorf("verification command is required")
			}
			expectExit := 0
			if step.ExpectExit != nil {
				expectExit = *step.ExpectExit
			}
			expectOutput := ""
			if step.ExpectOutput != nil {
				expectOutput = *step.ExpectOutput
			}
			timeout := defaultProofStepTimeout
			timeoutLabel := defaultProofStepTimeoutLabel
			if step.Timeout != nil {
				parsed, err := time.ParseDuration(*step.Timeout)
				if err != nil {
					return nil, "", fmt.Errorf("invalid timeout value %q for task %q: %v", *step.Timeout, task.ID, err)
				}
				if parsed <= 0 {
					return nil, "", fmt.Errorf("invalid timeout value %q for task %q: must be positive", *step.Timeout, task.ID)
				}
				timeout = parsed
				timeoutLabel = *step.Timeout
			}
			commands = append(commands, proofCommand{
				Name:         step.Argv[0],
				Args:         append([]string(nil), step.Argv[1:]...),
				Display:      formatCommandProofStep(step.Argv),
				ExpectExit:   expectExit,
				ExpectOutput: expectOutput,
				Timeout:      timeout,
				TimeoutLabel: timeoutLabel,
			})
		}
		return commands, task.Verification, nil
	}

	name, args, display, err := parseVerificationCommand(task.Verification)
	if err != nil {
		return nil, "", err
	}
	return []proofCommand{{
		Name:         name,
		Args:         args,
		Display:      display,
		Timeout:      defaultProofStepTimeout,
		TimeoutLabel: defaultProofStepTimeoutLabel,
	}}, display, nil
}

// statementFacts fingerprints the statements a task names: the identifiers of
// its Requirements line and those in the covers of its proof steps. An
// identifier that defines no statement, such as a requirement heading, gets
// no entry. A task that names none still records the scheme with an empty
// set, so a later reader can tell "names no statement" from "no facts kept".
func statementFacts(requirementsBody string, requirements []string, proof spec.VerificationSpec) *evidence.StatementFacts {
	return evidence.NamedStatements(spec.StatementFingerprints(requirementsBody), requirements, proof)
}

// executableTaskFingerprint bridges the execution view back to the spec
// task-definition fingerprint.
func executableTaskFingerprint(task ExecutableTask) string {
	return spec.TaskDefinitionFingerprint(&spec.Task{
		ID:           task.ID,
		Title:        task.Title,
		Requirements: task.Requirements,
		DesignRefs:   task.DesignRefs,
		Proof:        task.Proof,
	})
}

// Stopped reports that the context of a command was canceled: a stop signal
// reached Walden. The error names the cancellation. A deadline is not a
// stop: the timeout of a step or of a probe keeps its own failure.
func Stopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("stopped by a signal: %w", context.Canceled)
	}
	return nil
}

// proofContext hands the steps of a proof the chain they run under: the
// chain the command started from, with this proof as its last entry.
func proofContext(ctx context.Context, root, feature, taskID string) context.Context {
	chain := proofchain.FromContext(ctx).Push(proofchain.Entry{Root: proofchain.Root(root), Feature: feature, Task: taskID})
	return shell.WithEnv(ctx, proofchain.EnvVar+"="+chain.Encode())
}

// proofRun is what executing a proof yields. Steps go to the evidence record;
// warnings are diagnosis and go to the command's result, never to the record.
type proofRun struct {
	steps    []evidence.StepResult
	display  string
	warnings []string
	// reused lists the steps that took the result of an earlier execution.
	reused []ReusedStep
}

// executeProof runs every proof step in order, enforcing exit-code and
// output expectations. A failure returns the steps run so far and no warning.
//
// With a lender, a step takes the result of the earliest execution of its
// argv that the run kept and that ended within the step's own timeout,
// instead of starting its command. Such a step is judged by its own
// expectations, with the code that judges an executed step. A step that
// repeats a step of its own task executes. A nil lender is the one of a
// named run: every step executes.
func executeProof(ctx context.Context, runner shell.Runner, task ExecutableTask, lender *stepLender) (proofRun, error) {
	proofCommands, display, err := resolveProofCommands(task)
	if err != nil {
		return proofRun{}, err
	}

	run := proofRun{steps: make([]evidence.StepResult, 0, len(proofCommands)), display: display}
	var warnings []string
	// The steps of a delivery proof neither take an execution nor lend one:
	// such a proof attests what its own execution found.
	if task.Proof.Delivery {
		lender = nil
	}
	// The argv of the steps of this task: the author of a task ordered its
	// steps, so a repeat among them executes.
	ownSteps := map[string]bool{}
	for index, proofStep := range proofCommands {
		// After a stop signal no further step starts.
		if err := Stopped(ctx); err != nil {
			return run, err
		}
		position := index + 1
		key := argvKey(append([]string{proofStep.Name}, proofStep.Args...))
		repeated := ownSteps[key]
		ownSteps[key] = true

		var (
			response   shell.Response
			err        error
			timedOut   bool
			durationMS *int64
			origin     *evidence.StepOrigin
		)
		earlier, lent := execution{}, false
		if !repeated {
			earlier, lent = lender.borrow(key, position, proofStep.Timeout)
		}
		if lent {
			// The reuse replaces the start of the command: the step has
			// the exit code and the output of that execution, and no
			// duration of its own.
			response = shell.Response{Stdout: earlier.combined, ExitCode: earlier.exit}
			origin = &earlier.origin
			run.reused = append(run.reused, ReusedStep{Step: position, From: earlier.origin})
		} else {
			stepCtx, cancel := context.WithTimeout(ctx, proofStep.Timeout)
			runCtx, notes := lender.prepare(stepCtx)
			// The step is timed around the run alone. time.Time keeps a
			// monotonic reading, so a wall-clock change cannot bend the result.
			started := time.Now()
			response, err = runner.Run(runCtx, proofStep.Name, proofStep.Args...)
			took := time.Since(started)
			measured := took.Milliseconds()
			durationMS = &measured
			timedOut = stepCtx.Err() == context.DeadlineExceeded
			cancel()
			// A step cut short by a stop signal neither passed nor failed.
			if err := Stopped(ctx); err != nil {
				return run, err
			}
			// An execution stopped by its timeout, or whose command could
			// not be started, is lent to no step.
			if err == nil && !timedOut {
				lender.keep(key, task.ID, position, response, took, notes)
			}
		}
		combined := response.Stdout + response.Stderr
		if timedOut {
			run.steps = append(run.steps, evidence.StepResult{
				Command:      append([]string{proofStep.Name}, proofStep.Args...),
				ExpectedExit: proofStep.ExpectExit,
				ActualExit:   response.ExitCode,
				OutputDigest: evidence.DigestOutput(combined),
				DurationMS:   durationMS,
			})
			return run, fmt.Errorf("verification failed for task %q: command %q exceeded timeout %s%s", task.ID, proofStep.Display, proofStep.TimeoutLabel, outputExcerpt(combined))
		}
		if err != nil {
			hint := ""
			if strings.Contains(err.Error(), "executable file not found") {
				hint = " (hint: shell operators require command: [\"sh\", \"-c\", \"...\"])"
			}
			return run, fmt.Errorf("verification failed for task %q: %w%s", task.ID, err, hint)
		}

		run.steps = append(run.steps, evidence.StepResult{
			Command:      append([]string{proofStep.Name}, proofStep.Args...),
			ExpectedExit: proofStep.ExpectExit,
			ActualExit:   response.ExitCode,
			OutputDigest: evidence.DigestOutput(combined),
			DurationMS:   durationMS,
			ReusedFrom:   origin,
		})

		if response.ExitCode != proofStep.ExpectExit {
			return run, fmt.Errorf("verification failed for task %q: command %q exited with code %d (expected %d)%s", task.ID, proofStep.Display, response.ExitCode, proofStep.ExpectExit, outputExcerpt(combined))
		}
		if proofStep.ExpectOutput != "" && !strings.Contains(combined, proofStep.ExpectOutput) {
			return run, fmt.Errorf("verification failed for task %q: command %q output does not contain expected content %q%s", task.ID, proofStep.Display, proofStep.ExpectOutput, outputExcerpt(combined))
		}
		if warning := emptyRunWarning(task.ID, proofStep, combined); warning != "" {
			warnings = append(warnings, warning)
		}
	}
	run.warnings = warnings
	return run, nil
}

// failureOutputLimit is the largest output excerpt a failure diagnostic carries.
const failureOutputLimit = 4096

// outputExcerpt renders the end of a step's output as a diagnostic suffix. The
// excerpt is diagnosis, never evidence: assessment reads the complete output
// and nothing records the excerpt. A cut inside a UTF-8 character starts at the
// next one; the scan stops at the longest character, so binary output keeps an
// excerpt too.
func outputExcerpt(combined string) string {
	text := strings.TrimSpace(combined)
	if text == "" {
		return ""
	}
	if len(text) <= failureOutputLimit {
		return ": " + text
	}
	start := len(text) - failureOutputLimit
	for skipped := 0; skipped < utf8.UTFMax-1 && !utf8.RuneStart(text[start]); skipped++ {
		start++
	}
	return fmt.Sprintf(": [%d bytes omitted] %s", start, text[start:])
}

func parseVerificationCommand(verification string) (string, []string, string, error) {
	trimmed := strings.TrimSpace(verification)
	if trimmed == "" {
		return "", nil, "", fmt.Errorf("verification command is required")
	}

	display := trimmed
	trimmed = strings.Trim(trimmed, "`")

	fmt.Fprintf(os.Stderr, "warning: legacy verification format is deprecated; migrate to structured command: [\"...\"] format\n")

	if strings.ContainsAny(trimmed, "'\"|;$") {
		fmt.Fprintf(os.Stderr, "warning: verification %q contains shell operators; consider using structured format: command: [\"sh\", \"-c\", \"...\"]\n", display)
	}

	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", nil, "", fmt.Errorf("verification command is required")
	}

	return fields[0], fields[1:], display, nil
}

func formatCommandProofStep(argv []string) string {
	payload, _ := json.Marshal(argv)
	return fmt.Sprintf("command %s", string(payload))
}
