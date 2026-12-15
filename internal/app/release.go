package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/release"
)

func runRelease(args []string, stdout io.Writer, stderr io.Writer) int {
	if groupHelp("release", args, stdout) {
		return 0
	}
	if len(args) > 0 && args[0] == "check" {
		return runReleaseCheck(args[1:], stdout, stderr)
	}

	_, _ = fmt.Fprintf(stderr, "unknown command: release %s\n\n", strings.Join(args, " "))
	printUsage(stderr)
	return 1
}

func runReleaseCheck(args []string, stdout io.Writer, stderr io.Writer) int {
	parsed, handled, code := triageArgs("release check", "release-check", args, stdout, stderr)
	if handled {
		return code
	}
	jsonMode := parsed.Bool("--json")
	strict := parsed.Bool("--strict")
	allowPending := parsed.Bool("--allow-pending")
	reason := strings.TrimSpace(parsed.Value("--reason"))
	positional := parsed.Positionals

	// A waiver is a recorded decision: the flags are refused at the boundary
	// so the kernel never sees an invalid combination.
	if allowPending && reason == "" {
		return emitResult("release-check", errorResult(errors.New(`--allow-pending requires --reason "<text>" — a waiver is a recorded decision`)), jsonMode, stdout, stderr)
	}
	if reason != "" && !allowPending {
		return emitResult("release-check", errorResult(errors.New("--reason is only meaningful with --allow-pending")), jsonMode, stdout, stderr)
	}

	if len(positional) > 1 {
		return emitResult("release-check", errorResult(errors.New("release check takes at most one feature name")), jsonMode, stdout, stderr)
	}
	featureName := ""
	if len(positional) == 1 {
		featureName = positional[0]
	}

	root, err := os.Getwd()
	if err != nil {
		return emitResult("release-check", errorResult(fmt.Errorf("resolve working directory: %w", err)), jsonMode, stdout, stderr)
	}

	report, err := release.ReleaseCheck(context.Background(), root, featureName, release.Options{Strict: strict, AllowPending: allowPending, WaiverReason: reason})
	if err != nil {
		return emitResult("release-check", errorResult(err), jsonMode, stdout, stderr)
	}

	result := releaseCheckResult(report)
	// The due-consolidation warning is repository-level and additive: verdict,
	// blockers, completion class and exit status are computed above.
	if due := dueConsolidationWarning(root); due != "" && result.Release != nil {
		result.Release.RepositoryWarnings = append(result.Release.RepositoryWarnings, due)
	}
	if jsonMode {
		return emitResult("release-check", result, jsonMode, stdout, stderr)
	}
	if result.ExitCode != 0 {
		// A failed certification is a work list, not an invocation error:
		// render the full report, mirroring validate's convention.
		output.PrintText(stderr, result)
		return result.ExitCode
	}
	output.PrintText(stdout, result)
	return 0
}

func releaseCheckResult(report release.ReleaseReport) output.Result {
	status := &output.ReleaseStatus{
		Scope:      &report.Scope,
		Releasable: report.Releasable(),
		Strict:     report.Strict,
		Worktree: output.ReleaseWorktree{
			Blockers:     append([]string(nil), report.WorktreeBlockers...),
			WaldenDirty:  append([]string(nil), report.WaldenDirty...),
			GitSkipped:   report.GitSkipped,
			InputBinding: report.CommittedInputBinding,
		},
	}

	for _, input := range report.Inputs {
		status.Worktree.Inputs = append(status.Worktree.Inputs, output.ReleaseInput{Path: input.Path, State: input.State, Detail: input.Detail})
	}
	result := output.Result{ExitCode: 0}
	pendingTotal, deliveredTotal, supersededTotal := 0, 0, 0
	for _, feature := range report.Features {
		result.Warnings = append(result.Warnings, feature.Warnings...)
		view := output.ReleaseFeature{
			Feature:      feature.Feature,
			Pending:      append([]string(nil), feature.Pending...),
			DeliveryOnly: append([]string(nil), feature.DeliveryOnly...),
		}
		for _, entry := range feature.Evidence {
			view.Evidence = append(view.Evidence, output.EvidenceView(entry))
			switch entry.State {
			case evidence.StateDelivered:
				deliveredTotal++
			case evidence.StateSuperseded:
				supersededTotal++
			}
		}
		pendingTotal += len(feature.Pending)
		for _, criterion := range feature.Criteria {
			view.Criteria = append(view.Criteria, output.ReleaseCriterion{
				Name:     criterion.Name,
				Passed:   criterion.Passed,
				Blockers: append([]string(nil), criterion.Blockers...),
			})
			for _, blocker := range criterion.Blockers {
				result.Blockers = append(result.Blockers, fmt.Sprintf("%s: %s", feature.Feature, blocker))
			}
		}
		status.Features = append(status.Features, view)
	}
	result.Blockers = append(result.Blockers, report.WorktreeBlockers...)
	result.Release = status
	// Facts, not verdicts: both hold whether or not the check is releasable.
	result.Completion = report.Completion()
	result.CertifiedCommit = report.CertifiedCommit
	if waived := report.WaivedTasks(); len(waived) > 0 {
		// The verdict is the waiver's durable record.
		result.Waiver = &output.WaiverStatus{Reason: report.WaiverReason, Tasks: waived}
	}

	if !report.Strict {
		// Under strict these paths are already blockers; the not-blocking
		// warning would contradict the verdict.
		for _, path := range report.WaldenDirty {
			result.Warnings = append(result.Warnings, fmt.Sprintf("uncommitted under .walden/ (not blocking): %s", path))
		}
	}

	if report.Releasable() {
		result.Summary = fmt.Sprintf("RELEASABLE — %d feature(s) certified [%s]", len(report.Features), report.Scope.Description())
		if pendingTotal > 0 && report.AllowPending {
			result.Summary += fmt.Sprintf(", %d task(s) waived (reason: %s)", pendingTotal, report.WaiverReason)
		} else if pendingTotal > 0 {
			result.Summary += fmt.Sprintf(", %d task(s) still planned", pendingTotal)
		}
		// A verdict that counts deliveries or superseded tasks says how many
		// tasks it accepted without proving them again.
		if deliveredTotal > 0 {
			result.Summary += fmt.Sprintf(", %d delivered task(s) not proven again", deliveredTotal)
		}
		if supersededTotal > 0 {
			result.Summary += fmt.Sprintf(", %d superseded task(s) not proven again", supersededTotal)
		}
		if report.CertifiedCommit != "" {
			short := report.CertifiedCommit
			if len(short) > 12 {
				short = short[:12]
			}
			result.Summary += ", commit " + short
		}
		return result
	}

	result.Summary = fmt.Sprintf("NOT RELEASABLE — %d blocker(s) [%s]", report.BlockerCount(), report.Scope.Description())
	retry := "walden release check"
	if name := report.Scope.NamedFeature(); name != "" {
		retry += " " + name
	}
	if report.Strict {
		retry += " --strict"
	}
	result.NextAction = "Resolve the named blockers and retry " + retry
	if report.AllowPending {
		result.NextAction += "; retain the recorded pending waiver only if still explicitly authorized"
	}
	result.ExitCode = 1
	return result
}
