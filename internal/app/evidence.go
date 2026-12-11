package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/workflow"
)

func runEvidence(args []string, stdout io.Writer, stderr io.Writer) int {
	if groupHelp("evidence", args, stdout) {
		return 0
	}
	if len(args) > 0 && args[0] == "status" {
		return runEvidenceStatus(args[1:], stdout, stderr)
	}

	_, _ = fmt.Fprintf(stderr, "unknown command: evidence %s\n\n", strings.Join(args, " "))
	printUsage(stderr)
	return 1
}

func runEvidenceStatus(args []string, stdout io.Writer, stderr io.Writer) int {
	parsed, handled, code := triageArgs("evidence status", "evidence-status", args, stdout, stderr)
	if handled {
		return code
	}
	jsonMode := parsed.Bool("--json")
	positional := parsed.Positionals

	if len(positional) != 1 {
		return emitResult("evidence-status", errorResult(errors.New("evidence status requires exactly one feature name")), jsonMode, stdout, stderr)
	}

	root, err := os.Getwd()
	if err != nil {
		return emitResult("evidence-status", errorResult(fmt.Errorf("resolve working directory: %w", err)), jsonMode, stdout, stderr)
	}

	chain, err := enterChain(proofchain.Target{Root: root})
	if err != nil {
		return emitResult("evidence-status", errorResult(err), jsonMode, stdout, stderr)
	}
	watch := watchStops()
	reading, err := workflow.ReadEvidence(chainContext(watch.ctx, chain), root, positional[0])
	if sig := watch.close(); sig != nil {
		return endBySignal(sig)
	}
	if err != nil {
		return emitResult("evidence-status", errorResult(err), jsonMode, stdout, stderr)
	}
	featureName, entries := reading.Feature, reading.Entries

	counts := map[string]int{}
	legacy, awaiting := false, false
	rendered := make([]output.EvidenceStatus, 0, len(entries))
	for _, entry := range entries {
		counts[entry.State]++
		legacy = legacy || entry.Execution.State == "legacy-unattested"
		awaiting = awaiting || entry.AwaitsAdoption
		rendered = append(rendered, output.EvidenceView(entry))
	}

	summaryParts := []string{}
	for _, state := range []string{"verified", "delivered", "superseded", "failed", "stale-spec", "stale-code", "unattested", "unrecorded", "pending"} {
		if counts[state] > 0 {
			summaryParts = append(summaryParts, fmt.Sprintf("%d %s", counts[state], state))
		}
	}
	summary := fmt.Sprintf("evidence status for %s", featureName)
	if len(summaryParts) > 0 {
		summary = fmt.Sprintf("evidence status for %s: %s", featureName, strings.Join(summaryParts, ", "))
	}

	// Evidence status is a report, not a gate: derived states never change
	// the exit code.
	result := output.Result{Summary: summary, Evidence: rendered, CurrentTree: reading.Current, ExitCode: 0}
	if counts["stale-spec"]+counts["stale-code"]+counts["failed"]+counts["unattested"]+counts["unrecorded"] > 0 {
		result.NextAction = fmt.Sprintf("Run walden verify %s to re-prove the current code", featureName)
	}
	if awaiting {
		// A pass that awaits adoption is left alone by walden verify and can
		// be sealed by adoption: adoption comes first.
		result.NextAction = fmt.Sprintf("Review walden adopt %s before any walden verify: it can seal the recorded pass of each delivery task that awaits adoption", featureName)
	}
	if legacy {
		result.NextAction = fmt.Sprintf("Review selected scope and legacy assurance gaps with walden adopt %s before requesting proof execution", featureName)
	}
	return emitResult("evidence-status", result, jsonMode, stdout, stderr)
}
