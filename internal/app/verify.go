package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/workflow"
)

func runVerify(args []string, stdout io.Writer, stderr io.Writer) int {
	parsed, handled, code := triageArgs("verify", "verify", args, stdout, stderr)
	if handled {
		return code
	}
	jsonMode := parsed.Bool("--json")
	all := parsed.Bool("--all")
	check := parsed.Bool("--check")
	positional := parsed.Positionals

	if len(positional) > 1 {
		return emitResult("verify", errorResult(errors.New("verify takes at most one feature name")), jsonMode, stdout, stderr)
	}
	if len(positional) == 0 {
		// Without a feature name the run is the portfolio. A task belongs to
		// a feature, so the flag is rejected before the first effect.
		if parsed.Count("--task") > 0 {
			return emitResult("verify", errorResult(errors.New("--task needs a feature name: run 'walden verify --help'")), jsonMode, stdout, stderr)
		}
		return runVerifyPortfolio(all, check, jsonMode, stdout, stderr)
	}

	taskID, err := selectedTask(parsed)
	if err != nil {
		return emitResult("verify", errorResult(err), jsonMode, stdout, stderr)
	}

	root, err := os.Getwd()
	if err != nil {
		return emitResult("verify", errorResult(fmt.Errorf("resolve working directory: %w", err)), jsonMode, stdout, stderr)
	}

	chain, err := enterChain(proofchain.Target{Root: root, Feature: chainFeature(positional[0]), Task: taskID, Proofs: true})
	if err != nil {
		return emitResult("verify", errorResult(err), jsonMode, stdout, stderr)
	}
	watch := watchStops()
	ctx := chainContext(watch.ctx, chain)

	var verifyResult workflow.VerifyResult
	if taskID != "" {
		verifyResult, err = workflow.VerifyTask(ctx, root, positional[0], taskID, check, commandRunner)
	} else {
		verifyResult, err = workflow.Verify(ctx, root, positional[0], all, check, commandRunner)
	}
	if sig := watch.close(); sig != nil {
		return endBySignal(sig)
	}
	if err != nil {
		return emitResult("verify", errorResult(err), jsonMode, stdout, stderr)
	}

	result := verifyOutputResult(verifyResult)
	code = emitResult("verify", result, jsonMode, stdout, stderr)
	if code != 0 && !jsonMode {
		output.PrintWarnings(stderr, result.Warnings)
	}
	return code
}

// runVerifyPortfolio proves every feature of the root in one run. Progress
// streams in text mode only: JSON stays one envelope.
func runVerifyPortfolio(all, check, jsonMode bool, stdout, stderr io.Writer) int {
	root, err := os.Getwd()
	if err != nil {
		return emitResult("verify", errorResult(fmt.Errorf("resolve working directory: %w", err)), jsonMode, stdout, stderr)
	}
	// The run addresses every leaf task of every feature of the root.
	chain, err := enterChain(proofchain.Target{Root: root, Proofs: true})
	if err != nil {
		return emitResult("verify", errorResult(err), jsonMode, stdout, stderr)
	}
	options := workflow.PortfolioOptions{}
	if !jsonMode {
		// Two lines frame each proof. The second, with the line of its
		// failure, is the one walden adopt --apply prints.
		options.TaskStarted = func(event workflow.PortfolioTaskStart) {
			_, _ = fmt.Fprintf(stdout, "verifying %s (%d/%d) task %s (%d/%d): starting proof\n",
				event.Feature, event.FeatureIndex, event.FeatureTotal, event.TaskID, event.Index, event.Total)
		}
		options.TaskFinished = func(event workflow.PortfolioTaskFinish) {
			printAdoptTaskFinish(stdout, event.Feature, event.VerifyTaskFinish)
		}
		// A step that takes the result of an earlier execution is a line
		// between those two, printed when it happens.
		options.StepReused = func(event workflow.PortfolioStepReuse) {
			_, _ = fmt.Fprintf(stdout, "verifying %s (%d/%d) task %s (%d/%d): step %d reused the execution of %s task %s step %d\n",
				event.Feature, event.FeatureIndex, event.FeatureTotal, event.TaskID, event.Index, event.Total,
				event.Step, event.From.Feature, event.From.Task, event.From.Step)
		}
	}
	watch := watchStops()
	report, err := workflow.VerifyPortfolio(chainContext(watch.ctx, chain), root, all, check, commandRunner, options)
	// A stop signal ends Walden by the signal, without a result: the ledgers
	// of the features the run had finished are saved.
	if sig := watch.close(); sig != nil {
		return endBySignal(sig)
	}
	if err != nil {
		return emitResult("verify", errorResult(err), jsonMode, stdout, stderr)
	}
	result := verifyPortfolioOutput(report)
	if jsonMode || result.ExitCode == 0 {
		return emitResult("verify", result, jsonMode, stdout, stderr)
	}
	// A portfolio run that fails is a work list, not an invocation error:
	// the whole result is printed, as adopt and release check print theirs.
	output.PrintText(stderr, result)
	return result.ExitCode
}

// verifyPortfolioOutput is the one result of a portfolio run: every feature
// with its outcome, one summary, one exit status. The run fails when a
// feature is failed, blocked or not run.
func verifyPortfolioOutput(report workflow.PortfolioResult) output.Result {
	names := make([]string, 0, len(report.Features))
	status := &output.VerificationStatus{ElapsedMS: report.Elapsed.Milliseconds(), Features: []output.VerificationFeature{}, ReusedSteps: report.Reused}
	counts := map[string]int{}
	var warnings []string
	reproven, failed, skipped, left := 0, 0, 0, 0
	for _, feature := range report.Features {
		names = append(names, feature.Name)
		counts[feature.Outcome]++
		verified := feature.Result
		view := output.VerificationFeature{
			Feature: feature.Name, Outcome: feature.Outcome, Reason: feature.Cause,
			Skipped: len(verified.Skipped), NotRun: append([]string(nil), verified.NotRun...),
			LeftForAdoption:   append([]string(nil), verified.Left...),
			EvidencePersisted: verified.EvidencePersisted,
			ElapsedMS:         elapsedMilliseconds(feature.Elapsed),
		}
		// A task entry is the one of a named run, with the duration of its
		// proof.
		for _, outcome := range verified.Outcomes {
			view.Evidence = append(view.Evidence, verificationOutcomeView(outcome))
			if outcome.Passed {
				reproven++
			} else {
				failed++
			}
		}
		for _, kept := range verified.Kept {
			view.Kept = append(view.Kept, output.KeptDelivery{TaskID: kept.TaskID, Commit: kept.Commit, Sealed: kept.Sealed})
		}
		for _, sup := range verified.Superseded {
			view.Superseded = append(view.Superseded, output.SupersededTaskView{TaskID: sup.TaskID, Links: append([]evidence.ContractLink(nil), sup.Links...)})
		}
		skipped += len(verified.Skipped)
		left += len(verified.Left)
		// A warning names the feature that raised it.
		if len(verified.Pruned) > 0 && !verified.Checked {
			warnings = append(warnings, fmt.Sprintf("%s: pruned %d orphaned evidence entr%s no longer in the plan: %s", feature.Name, len(verified.Pruned), map[bool]string{true: "y", false: "ies"}[len(verified.Pruned) == 1], strings.Join(verified.Pruned, ", ")))
		}
		for _, warning := range verified.Warnings {
			warnings = append(warnings, feature.Name+": "+warning)
		}
		status.Features = append(status.Features, view)
	}

	scope := evidence.NewScope(false, names...)
	result := output.Result{Scope: &scope, Verification: status, ExitCode: 0}
	verdict := "passed"
	if counts[workflow.OutcomeFailed]+counts[workflow.OutcomeBlocked]+counts[workflow.OutcomeNotRun] > 0 {
		verdict, result.ExitCode = "failed", 1
	}
	// The summary states the steps that reused an execution only when there
	// are some: a run that reused nothing reads as it did before.
	suffix := ""
	if report.Reused > 0 {
		suffix = fmt.Sprintf("; steps: %d reused", report.Reused)
	}
	if report.Checked {
		suffix += " (check mode: nothing persisted)"
	}
	result.Summary = fmt.Sprintf("verification %s for the portfolio of %d feature(s): %d proven, %d failed, %d blocked, %d not run, %d with nothing to verify; tasks: %d re-proven, %d failed, %d skipped as verified%s",
		verdict, len(report.Features),
		counts[workflow.OutcomeProven], counts[workflow.OutcomeFailed], counts[workflow.OutcomeBlocked], counts[workflow.OutcomeNotRun], counts[workflow.OutcomeNothingToVerify],
		reproven, failed, skipped, suffix)

	// The contamination is named once, for the whole run.
	if cause := report.Contamination; cause != nil {
		status.Contamination = &output.VerificationContamination{Feature: cause.Feature, Task: cause.Task, Cause: cause.Cause, Paths: append([]string(nil), cause.Paths...)}
		warnings = append(warnings, cause.Warning())
	}
	// A run without the directory of its note files executed every step.
	if report.ReuseUnavailable != "" {
		warnings = append(warnings, "no step reused an execution: "+report.ReuseUnavailable)
	}
	result.Warnings = warnings

	// The next action keeps the portfolio as its scope.
	switch {
	case report.Contamination != nil:
		result.NextAction = "Remove the cause of the contamination and rerun walden verify"
	case counts[workflow.OutcomeFailed] > 0:
		result.NextAction = "Fix the failing proofs and rerun walden verify"
	case counts[workflow.OutcomeBlocked] > 0:
		result.NextAction = "Resolve what blocks each blocked feature and rerun walden verify"
	case left > 0:
		result.NextAction = "Review walden adopt: it can seal the recorded pass of each task left for adoption"
	}
	return result
}

// selectedTask returns the id passed with --task, or "" without the flag. It
// refuses what the arguments alone show to be wrong: the parser keeps the last
// of a repeated flag, and an empty value would widen into the whole feature.
func selectedTask(parsed commandArgs) (string, error) {
	taskID := parsed.Value("--task")
	switch count := parsed.Count("--task"); {
	case count > 1:
		return "", errors.New("--task accepts one task id: run 'walden verify --help'")
	case count == 1 && taskID == "":
		return "", errors.New("--task requires a task id: run 'walden verify --help'")
	case count == 1 && parsed.Bool("--all"):
		return "", errors.New("--task cannot be combined with --all: run 'walden verify --help'")
	}
	return taskID, nil
}

func elapsedMilliseconds(duration *time.Duration) *int64 {
	if duration == nil {
		return nil
	}
	milliseconds := duration.Milliseconds()
	return &milliseconds
}

func verificationOutcomeView(outcome workflow.VerifyOutcome) output.EvidenceStatus {
	passed := outcome.Passed
	view := output.EvidenceView(outcome.Assessment)
	view.TaskID, view.State = outcome.TaskID, outcome.State
	view.Passed, view.Failure, view.Profile = &passed, outcome.Failure, outcome.Profile
	view.RecordedIdentity, view.CurrentIdentity = outcome.RecordedIdentity, outcome.CurrentIdentity
	view.ElapsedMS = elapsedMilliseconds(outcome.Elapsed)
	// Only a portfolio run lends executions: the outcomes of a named run
	// hold no reuse, and its entries gain no field.
	for _, step := range outcome.Reused {
		view.Reused = append(view.Reused, output.ReusedStep{Step: step.Step, From: step.From})
	}
	return view
}

func verifyOutputResult(verifyResult workflow.VerifyResult) output.Result {
	entries := make([]output.EvidenceStatus, 0, len(verifyResult.Outcomes))
	for _, outcome := range verifyResult.Outcomes {
		entries = append(entries, verificationOutcomeView(outcome))
	}

	suffix := ""
	if verifyResult.Checked {
		suffix = " (check mode: nothing persisted)"
	}

	scope := evidence.NewScope(true, verifyResult.Feature)
	if verifyResult.Task != "" {
		scope = evidence.NewTaskScope(verifyResult.Feature, verifyResult.Task)
	}
	result := output.Result{Evidence: entries, Scope: &scope, ExitCode: 0}
	for _, kept := range verifyResult.Kept {
		result.Kept = append(result.Kept, output.KeptDelivery{TaskID: kept.TaskID, Commit: kept.Commit, Sealed: kept.Sealed})
	}
	for _, sup := range verifyResult.Superseded {
		result.Superseded = append(result.Superseded, output.SupersededTaskView{TaskID: sup.TaskID, Links: append([]evidence.ContractLink(nil), sup.Links...)})
	}
	result.LeftForAdoption = append([]string(nil), verifyResult.Left...)
	// The run names what it left as it was, apart from what it proved and
	// what it skipped as verified. Without such tasks the summary is the one
	// of a feature that declares no delivery proof.
	apart := ""
	if kept := len(verifyResult.Kept); kept > 0 {
		apart += fmt.Sprintf(", %d kept as delivered", kept)
	}
	if left := len(verifyResult.Left); left > 0 {
		apart += fmt.Sprintf(", %d left for adoption", left)
	}
	if sup := len(verifyResult.Superseded); sup > 0 {
		apart += fmt.Sprintf(", %d superseded", sup)
	}
	if len(verifyResult.Pruned) > 0 && !verifyResult.Checked {
		result.Warnings = append(result.Warnings, fmt.Sprintf("pruned %d orphaned evidence entr%s no longer in the plan: %s", len(verifyResult.Pruned), map[bool]string{true: "y", false: "ies"}[len(verifyResult.Pruned) == 1], strings.Join(verifyResult.Pruned, ", ")))
	}
	result.Warnings = append(result.Warnings, verifyResult.Warnings...)
	switch {
	case verifyResult.Task != "" && len(verifyResult.Failed) > 0:
		result.Summary = fmt.Sprintf("verification failed for task %s of %s%s", verifyResult.Task, verifyResult.Feature, suffix)
		result.NextAction = fmt.Sprintf("Fix the failing proof and rerun walden verify %s --task %s", verifyResult.Feature, verifyResult.Task)
		result.ExitCode = 1
	case verifyResult.Task != "":
		result.Summary = fmt.Sprintf("verification passed for task %s of %s%s", verifyResult.Task, verifyResult.Feature, suffix)
		if len(verifyResult.Open) > 0 {
			result.NextAction = fmt.Sprintf("Run walden verify %s to re-prove the other tasks", verifyResult.Feature)
		}
	case len(verifyResult.Failed) > 0:
		result.Summary = fmt.Sprintf("verification failed for %s: %s%s", verifyResult.Feature, strings.Join(verifyResult.Failed, ", "), suffix)
		result.NextAction = fmt.Sprintf("Fix the failing proofs and rerun walden verify %s", verifyResult.Feature)
		result.ExitCode = 1
	case len(verifyResult.Outcomes) == 0:
		result.Summary = fmt.Sprintf("nothing to verify for %s: %d completed task(s) already verified%s%s", verifyResult.Feature, len(verifyResult.Skipped), apart, suffix)
	default:
		result.Summary = fmt.Sprintf("verification passed for %s: %d task(s) re-proven, %d skipped as verified%s%s", verifyResult.Feature, len(verifyResult.Outcomes), len(verifyResult.Skipped), apart, suffix)
	}
	// A pass that awaits adoption is not proven by this command unless its
	// task is named: adoption is the step that can keep it.
	if result.ExitCode == 0 && len(verifyResult.Left) > 0 {
		result.NextAction = fmt.Sprintf("Review walden adopt %s: it can seal the recorded pass of each task left for adoption", verifyResult.Feature)
	}
	return result
}
