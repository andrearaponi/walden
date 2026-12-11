package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/trace"
)

// Result is the shared structured output model for CLI commands.
type Result struct {
	Summary               string              `json:"summary"`
	CreatedFiles          []string            `json:"created_files,omitempty"`
	UpdatedFiles          []string            `json:"updated_files,omitempty"`
	ChangedFiles          []string            `json:"changed_files"`
	SkippedFiles          []string            `json:"skipped_files"`
	CompletedTasks        []string            `json:"completed_tasks,omitempty"`
	AutoCompleted         []string            `json:"auto_completed,omitempty"`
	ValidatedPhases       []string            `json:"validated_phases,omitempty"`
	SkippedPhases         []string            `json:"skipped_phases,omitempty"`
	GitInitialized        bool                `json:"git_initialized,omitempty"`
	GitAlreadyInitialized bool                `json:"git_already_initialized,omitempty"`
	CurrentPhase          string              `json:"current_phase,omitempty"`
	DocumentSchemaVersion string              `json:"document_schema_version,omitempty"`
	Completion            string              `json:"completion,omitempty"`
	CertifiedCommit       string              `json:"certified_commit,omitempty"`
	BranchName            string              `json:"branch_name,omitempty"`
	Document              string              `json:"document,omitempty"`
	Documents             []DocumentStatus    `json:"documents,omitempty"`
	Task                  *TaskStatus         `json:"task,omitempty"`
	Blockers              []string            `json:"blockers,omitempty"`
	NextAction            string              `json:"next_action,omitempty"`
	Warnings              []string            `json:"warnings"`
	EARSValidation        []EARSCriterion     `json:"ears_validation,omitempty"`
	Coverage              *CoverageReport     `json:"coverage,omitempty"`
	EARSDistribution      *EARSDistribution   `json:"ears_distribution,omitempty"`
	Features              []FeatureValidation `json:"features,omitempty"`
	Evidence              []EvidenceStatus    `json:"evidence,omitempty"`
	// Kept lists the delivered tasks a verify run did not prove again, with
	// the commit each was attested on.
	Kept []KeptDelivery `json:"kept,omitempty"`
	// LeftForAdoption lists the tasks whose recorded pass awaits adoption: a
	// verify run that names no task leaves their proofs alone.
	LeftForAdoption []string `json:"left_for_adoption,omitempty"`
	// Superseded lists the tasks skipped because newer approved specifications
	// supersede or retire all of their referenced statements.
	Superseded []SupersededTaskView `json:"superseded,omitempty"`
	// CurrentTree is what the current code identity is made of: the commit
	// and the paths that differ from it. Only `evidence status` sets it.
	CurrentTree *evidence.CurrentTree `json:"current_tree,omitempty"`
	Scope       *evidence.Scope       `json:"scope,omitempty"`
	Update      *UpdateStatus         `json:"update,omitempty"`
	Release     *ReleaseStatus        `json:"release,omitempty"`
	Adoption    *AdoptionStatus       `json:"adoption,omitempty"`
	// Verification is the result of a portfolio run of verify: a run with a
	// feature name reports its tasks in Evidence and holds none.
	Verification  *VerificationStatus  `json:"verification,omitempty"`
	Waiver        *WaiverStatus        `json:"waiver,omitempty"`
	Consolidation *ConsolidationStatus `json:"consolidation,omitempty"`
	Content       string               `json:"content,omitempty"`
	// Trace is the report of `walden trace`: the statements of a feature
	// with the proof steps that cover them, the leaves of its plan and the
	// holes. Only that command sets it.
	Trace    *trace.Report `json:"trace,omitempty"`
	ExitCode int           `json:"exit_code"`
}

// KeptDelivery is a delivered task a verify run kept as it was.
type KeptDelivery struct {
	TaskID string `json:"task_id"`
	Commit string `json:"commit"`
	Sealed bool   `json:"sealed"`
}

// SupersededTaskView is a task skipped by verify because newer approved
// specifications supersede or retire all of its referenced statements.
type SupersededTaskView struct {
	TaskID string                  `json:"task_id"`
	Links  []evidence.ContractLink `json:"links,omitempty"`
}

// FeatureValidation is one feature's verdict in a portfolio validation run.
type FeatureValidation struct {
	Feature string `json:"feature"`
	Valid   bool   `json:"valid"`
	Summary string `json:"summary"`
}

// ReleaseStatus is the JSON output view of a release certification run.
type ReleaseStatus struct {
	Scope      *evidence.Scope  `json:"scope,omitempty"`
	Releasable bool             `json:"releasable"`
	Strict     bool             `json:"strict"`
	Features   []ReleaseFeature `json:"features"`
	Worktree   ReleaseWorktree  `json:"worktree"`
	// RepositoryWarnings are additive, non-blocking repository-level notes,
	// such as a due contract consolidation; they never change the verdict.
	RepositoryWarnings []string `json:"repository_warnings,omitempty"`
}

// ReleaseFeature is one feature's per-criterion certification outcome.
type ReleaseFeature struct {
	Feature  string             `json:"feature"`
	Criteria []ReleaseCriterion `json:"criteria"`
	Pending  []string           `json:"pending,omitempty"`
	Evidence []EvidenceStatus   `json:"evidence,omitempty"`
	// DeliveryOnly lists the statements that only delivery proofs cover.
	DeliveryOnly []string `json:"delivery_only,omitempty"`
}

// ReleaseCriterion is a single certification criterion's verdict.
type ReleaseCriterion struct {
	Name     string   `json:"name"`
	Passed   bool     `json:"passed"`
	Blockers []string `json:"blockers,omitempty"`
}

// ReleaseWorktree is the repository-level worktree criterion's outcome.
type ReleaseWorktree struct {
	Blockers     []string       `json:"blockers,omitempty"`
	WaldenDirty  []string       `json:"walden_dirty,omitempty"`
	GitSkipped   bool           `json:"git_skipped"`
	InputBinding string         `json:"input_binding,omitempty"`
	Inputs       []ReleaseInput `json:"inputs,omitempty"`
}

type ReleaseInput struct {
	Path   string `json:"path"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// WaiverStatus is the verdict-carried record of a pending-task waiver: the
// operator's reason and the feature-qualified tasks it covered.
type WaiverStatus struct {
	Reason string   `json:"reason"`
	Tasks  []string `json:"tasks"`
}

// VerificationStatus is the JSON output view of a portfolio run of verify:
// what the run did with every feature of the portfolio, in name order.
type VerificationStatus struct {
	ElapsedMS int64                 `json:"elapsed_ms"`
	Features  []VerificationFeature `json:"features"`
	// ReusedSteps counts the steps that took the result of an execution made
	// for an earlier task of the run, instead of starting their command. It
	// is always present, 0 when every step executed.
	ReusedSteps int `json:"reused_steps"`
	// Contamination is where the run stopped starting proofs, absent for a
	// run that stayed pure.
	Contamination *VerificationContamination `json:"contamination,omitempty"`
}

// VerificationFeature is one feature of a portfolio run with its outcome:
// proven, failed, nothing-to-verify, blocked or not-run. Its task entries
// are those a run with the feature name reports, each with its duration.
type VerificationFeature struct {
	Feature string `json:"feature"`
	Outcome string `json:"outcome"`
	// Reason says what blocks a blocked feature.
	Reason   string           `json:"reason,omitempty"`
	Evidence []EvidenceStatus `json:"evidence,omitempty"`
	Skipped  int              `json:"skipped"`
	// NotRun lists the selected tasks whose proof the run did not start.
	NotRun          []string       `json:"not_run,omitempty"`
	Kept            []KeptDelivery       `json:"kept,omitempty"`
	LeftForAdoption []string             `json:"left_for_adoption,omitempty"`
	Superseded      []SupersededTaskView `json:"superseded,omitempty"`
	// EvidencePersisted is absent when nothing was to be saved.
	EvidencePersisted *bool `json:"evidence_persisted,omitempty"`
	// ElapsedMS is present when a proof of the feature ran.
	ElapsedMS *int64 `json:"elapsed_ms,omitempty"`
}

// VerificationContamination names the proof at which a portfolio run became
// contaminated, with its cause: proof-changed-tree, tree-changed-before-proof
// or identity-unavailable.
type VerificationContamination struct {
	Feature string   `json:"feature"`
	Task    string   `json:"task"`
	Cause   string   `json:"cause"`
	Paths   []string `json:"paths,omitempty"`
}

// AdoptionStatus is the JSON output view of a brownfield adoption plan or run.
type AdoptionStatus struct {
	Scope     *evidence.Scope          `json:"scope,omitempty"`
	Apply     bool                     `json:"apply"`
	Features  []AdoptionFeature        `json:"features"`
	Workload  *AdoptionWorkloadSummary `json:"workload,omitempty"`
	ElapsedMS *int64                   `json:"elapsed_ms,omitempty"`
}

// AdoptionWorkload keeps known zero distinct from unavailable work.
type AdoptionWorkload struct {
	Available bool   `json:"available"`
	Tasks     *int   `json:"tasks,omitempty"`
	Steps     *int   `json:"steps,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// AdoptionWorkloadSummary reports only the assessed part of the scope.
type AdoptionWorkloadSummary struct {
	AssessedTasks      int      `json:"assessed_tasks"`
	AssessedSteps      int      `json:"assessed_steps"`
	UnassessedFeatures []string `json:"unassessed_features"`
}

// AdoptionFeature is one feature's adoption classification and outcome.
type AdoptionFeature struct {
	Feature           string            `json:"feature"`
	Class             string            `json:"class"`
	SealableDocs      []string          `json:"sealable_docs,omitempty"`
	SealedDocs        []string          `json:"sealed_docs,omitempty"`
	ReproveCount      int               `json:"reprove_count,omitempty"`
	Workload          *AdoptionWorkload `json:"workload,omitempty"`
	EvidencePersisted *bool             `json:"evidence_persisted,omitempty"`
	ElapsedMS         *int64            `json:"elapsed_ms,omitempty"`
	Evidence          []EvidenceStatus  `json:"evidence,omitempty"`
	Verified          []string          `json:"verified,omitempty"`
	Failed            []string          `json:"failed,omitempty"`
	Skipped           int               `json:"skipped,omitempty"`
	Reason            string            `json:"reason,omitempty"`
	// SealablePasses are the recorded passes of delivery tasks the plan can
	// seal as attestations; SealedPasses those an apply run sealed, without
	// executing their proofs; UnsealedPasses those left as they were, each
	// with its reason and what proves its task again.
	SealablePasses []AdoptionPass         `json:"sealable_passes,omitempty"`
	SealedPasses   []AdoptionPass         `json:"sealed_passes,omitempty"`
	UnsealedPasses []AdoptionUnsealedPass `json:"unsealed_passes,omitempty"`
}

// AdoptionPass is a recorded pass with the commit that holds its tree.
type AdoptionPass struct {
	TaskID string `json:"task_id"`
	Commit string `json:"commit"`
}

// AdoptionUnsealedPass is a recorded pass adoption leaves unsealed.
type AdoptionUnsealedPass struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// ReusedStep is a step of a task of a portfolio run that took the result of
// an earlier execution: its position in the proof of its task, from 1, and
// the step that executed.
type ReusedStep struct {
	Step int                 `json:"step"`
	From evidence.StepOrigin `json:"from"`
}

// EvidenceStatus is the JSON output view of one task's execution evidence.
type EvidenceStatus struct {
	TaskID           string                        `json:"task_id"`
	State            string                        `json:"state"`
	Passed           *bool                         `json:"passed,omitempty"`
	Failure          string                        `json:"failure,omitempty"`
	RecordedIdentity string                        `json:"recorded_identity,omitempty"`
	CurrentIdentity  string                        `json:"current_identity,omitempty"`
	Profile          map[string]string             `json:"profile,omitempty"`
	ProfileDrift     []ProfileDriftEntry           `json:"profile_drift,omitempty"`
	ProfileLegacy    bool                          `json:"profile_legacy,omitempty"`
	Binding          *evidence.BindingAssessment   `json:"binding,omitempty"`
	CodeFreshness    string                        `json:"code_freshness,omitempty"`
	Execution        *evidence.ExecutionAssessment `json:"execution,omitempty"`
	Gaps             []evidence.Gap                `json:"gaps,omitempty"`
	ElapsedMS        *int64                        `json:"elapsed_ms,omitempty"`
	// Reused lists the steps of the task that took the result of an
	// execution made for an earlier task of a portfolio run. It is absent
	// when every step executed, and so in every result of a named run.
	Reused []ReusedStep `json:"reused,omitempty"`
	// Explanation says what changed since the record was written. It is
	// present only where `evidence status` has something to explain.
	Explanation *evidence.Explanation `json:"explanation,omitempty"`
	// RecordedDurationMS is how long the recorded execution took: the sum
	// of its steps, a measurement and never an estimate. elapsed_ms is the
	// duration of a current attempt and stays a different field.
	RecordedDurationMS *int64 `json:"recorded_duration_ms,omitempty"`
	// Delivery marks a task whose proof the plan declares as a delivery
	// proof.
	Delivery bool `json:"delivery,omitempty"`
	// Attestation holds the commit a delivered task was attested on, and
	// whether adoption sealed the attestation. It is present when the state
	// is delivered.
	Attestation *evidence.AttestedCommit `json:"attestation,omitempty"`
	// SupersededBy holds the declaring links when the task state is superseded.
	SupersededBy []evidence.ContractLink `json:"superseded_by,omitempty"`
	// AwaitsAdoption marks a pass recorded before the plan declared the
	// delivery: walden adopt can seal it.
	AwaitsAdoption bool `json:"awaits_adoption,omitempty"`
}

// ProfileDriftEntry is one differing execution-profile entry: the recorded
// value against the current machine's.
type ProfileDriftEntry struct {
	Key      string `json:"key"`
	Recorded string `json:"recorded"`
	Current  string `json:"current"`
}

// UpdateStatus is the JSON output view of an update check or run.
type UpdateStatus struct {
	CurrentVersion  string `json:"current_version"`
	TargetVersion   string `json:"target_version"`
	UpdateAvailable bool   `json:"update_available"`
	Applied         bool   `json:"applied"`
}

// EARSDistribution is the JSON output view of EARS form counts.
type EARSDistribution struct {
	Ubiquitous  int `json:"ubiquitous"`
	EventDriven int `json:"event_driven"`
	StateDriven int `json:"state_driven"`
	Optional    int `json:"optional"`
	Unwanted    int `json:"unwanted"`
	Complex     int `json:"complex"`
	Total       int `json:"total"`
}

// CoverageReport is the JSON output view of task and proof coverage metrics.
type CoverageReport struct {
	TaskReferenceCoverage  CoverageStatus `json:"task_reference_coverage"`
	ProofReferenceCoverage CoverageStatus `json:"proof_reference_coverage"`
}

// CoverageStatus reports whether coverage is complete and which IDs are missing.
type CoverageStatus struct {
	Complete bool     `json:"complete"`
	Missing  []string `json:"missing,omitempty"`
}

// EARSCriterion is the JSON output view of an EARS parse result.
type EARSCriterion struct {
	ID       string   `json:"id"`
	Form     string   `json:"form"`
	Valid    bool     `json:"valid"`
	Errors   []string `json:"errors,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// DocumentStatus is the shared output view for one Walden document.
type DocumentStatus struct {
	Name                string   `json:"name"`
	Status              string   `json:"status"`
	Fresh               bool     `json:"fresh"`
	ApprovedAt          string   `json:"approved_at,omitempty"`
	ApprovedFingerprint string   `json:"approved_fingerprint,omitempty"`
	StaleCauses         []string `json:"stale_causes,omitempty"`
}

// TaskStatus is the shared output view for one execution task context.
type TaskStatus struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	ParentID     string   `json:"parent_id,omitempty"`
	Requirements []string `json:"requirements,omitempty"`
	DesignRefs   []string `json:"design_refs,omitempty"`
	// Proof is the proof kind the task declares, "delivery", and is absent
	// for a task that declares none: its proof is a regression proof.
	Proof        string `json:"proof,omitempty"`
	Verification string `json:"verification,omitempty"`
}

// PrintText renders a compact human-readable result summary.
func PrintText(w io.Writer, result Result) {
	_, _ = fmt.Fprintf(w, "Summary: %s\n", result.Summary)
	if result.Scope != nil {
		_, _ = fmt.Fprintf(w, "Scope: %s; guarantee: %s\n", result.Scope.Description(), result.Scope.Guarantee)
	}

	if len(result.CreatedFiles) > 0 {
		_, _ = fmt.Fprintln(w, "Created files:")
		for _, path := range result.CreatedFiles {
			_, _ = fmt.Fprintf(w, "- %s\n", path)
		}
	}

	if len(result.UpdatedFiles) > 0 {
		_, _ = fmt.Fprintln(w, "Updated files:")
		for _, path := range result.UpdatedFiles {
			_, _ = fmt.Fprintf(w, "- %s\n", path)
		}
	}

	if len(result.CreatedFiles) == 0 && len(result.UpdatedFiles) == 0 && len(result.ChangedFiles) > 0 {
		_, _ = fmt.Fprintln(w, "Changed files:")
		for _, path := range result.ChangedFiles {
			_, _ = fmt.Fprintf(w, "- %s\n", path)
		}
	}

	if len(result.SkippedFiles) > 0 {
		_, _ = fmt.Fprintln(w, "Skipped files:")
		for _, path := range result.SkippedFiles {
			_, _ = fmt.Fprintf(w, "- %s\n", path)
		}
	}

	if len(result.CompletedTasks) > 0 {
		_, _ = fmt.Fprintf(w, "Completed tasks: %s\n", strings.Join(result.CompletedTasks, ", "))
	}

	if len(result.AutoCompleted) > 0 {
		_, _ = fmt.Fprintf(w, "Auto-completed tasks: %s\n", strings.Join(result.AutoCompleted, ", "))
	}

	if result.CurrentPhase != "" {
		_, _ = fmt.Fprintf(w, "Current phase: %s\n", result.CurrentPhase)
	}

	switch {
	case result.GitInitialized:
		_, _ = fmt.Fprintln(w, "Git: initialized new repository")
	case result.GitAlreadyInitialized:
		_, _ = fmt.Fprintln(w, "Git: repository already initialized")
	}

	if len(result.ValidatedPhases) > 0 {
		_, _ = fmt.Fprintf(w, "Validated phases: %s\n", strings.Join(result.ValidatedPhases, ", "))
	}

	if len(result.SkippedPhases) > 0 {
		_, _ = fmt.Fprintf(w, "Skipped phases: %s\n", strings.Join(result.SkippedPhases, ", "))
	}

	if result.BranchName != "" {
		_, _ = fmt.Fprintf(w, "Branch: %s\n", result.BranchName)
	}

	if result.Document != "" {
		_, _ = fmt.Fprintf(w, "Document: %s\n", result.Document)
	}

	if len(result.Documents) > 0 {
		_, _ = fmt.Fprintln(w, "Documents:")
		for _, document := range result.Documents {
			_, _ = fmt.Fprintf(w, "- %s: status=%s fresh=%t", document.Name, document.Status, document.Fresh)
			if document.ApprovedAt != "" {
				_, _ = fmt.Fprintf(w, " approved_at=%s", document.ApprovedAt)
			}
			if len(document.StaleCauses) > 0 {
				_, _ = fmt.Fprintf(w, " causes: %s", strings.Join(document.StaleCauses, "; "))
			}
			_, _ = fmt.Fprintln(w)
		}
	}

	if result.Task != nil {
		_, _ = fmt.Fprintf(w, "Task: %s %s\n", result.Task.ID, result.Task.Title)
		if result.Task.ParentID != "" {
			_, _ = fmt.Fprintf(w, "Task parent: %s\n", result.Task.ParentID)
		}
		if len(result.Task.Requirements) > 0 {
			_, _ = fmt.Fprintf(w, "Task requirements: %s\n", strings.Join(result.Task.Requirements, ", "))
		}
		if len(result.Task.DesignRefs) > 0 {
			_, _ = fmt.Fprintf(w, "Task design refs: %s\n", strings.Join(result.Task.DesignRefs, ", "))
		}
		if result.Task.Proof != "" {
			_, _ = fmt.Fprintf(w, "Task proof: %s\n", result.Task.Proof)
		}
		if result.Task.Verification != "" {
			_, _ = fmt.Fprintf(w, "Task verification: %s\n", result.Task.Verification)
		}
	}

	if len(result.Features) > 0 {
		_, _ = fmt.Fprintln(w, "Features:")
		for _, feature := range result.Features {
			verdict := "VALID"
			if !feature.Valid {
				verdict = feature.Summary
			}
			_, _ = fmt.Fprintf(w, "- %s: %s\n", feature.Feature, verdict)
		}
	}

	printCurrentTree(w, result.CurrentTree)

	if len(result.Evidence) > 0 {
		_, _ = fmt.Fprintln(w, "Evidence:")
		printEvidence(w, result.Evidence, "")
	}

	if len(result.Kept) > 0 {
		kept := make([]string, 0, len(result.Kept))
		for _, task := range result.Kept {
			entry := task.TaskID + " at " + task.Commit
			if task.Sealed {
				entry += " (sealed by adoption)"
			}
			kept = append(kept, entry)
		}
		_, _ = fmt.Fprintf(w, "Kept as delivered: %s\n", strings.Join(kept, ", "))
	}
	if len(result.LeftForAdoption) > 0 {
		_, _ = fmt.Fprintf(w, "Left for adoption: %s", strings.Join(result.LeftForAdoption, ", "))
		if result.Scope != nil && result.Scope.NamedFeature() != "" {
			_, _ = fmt.Fprintf(w, " — walden adopt %s", result.Scope.NamedFeature())
		}
		_, _ = fmt.Fprintln(w)
	}
	if len(result.Superseded) > 0 {
		_, _ = fmt.Fprintf(w, "Superseded: %s\n", formatSupersededTasks(result.Superseded))
	}

	if result.Update != nil {
		_, _ = fmt.Fprintf(w, "Update: current=%s target=%s available=%t applied=%t\n",
			result.Update.CurrentVersion, result.Update.TargetVersion, result.Update.UpdateAvailable, result.Update.Applied)
	}

	if result.Adoption != nil {
		_, _ = fmt.Fprintln(w, "Adoption:")
		if result.Adoption.Scope != nil {
			_, _ = fmt.Fprintf(w, "Scope: %s; guarantee: %s\n", result.Adoption.Scope.Description(), result.Adoption.Scope.Guarantee)
		}
		if work := result.Adoption.Workload; work != nil {
			_, _ = fmt.Fprintf(w, "Assessed workload: %d task(s), %d declared step(s)", work.AssessedTasks, work.AssessedSteps)
			if len(work.UnassessedFeatures) > 0 {
				_, _ = fmt.Fprintf(w, "; unassessed: %s", strings.Join(work.UnassessedFeatures, ", "))
			}
			_, _ = fmt.Fprintln(w)
		}
		if result.Adoption.ElapsedMS != nil {
			_, _ = fmt.Fprintf(w, "Adoption elapsed: %d ms\n", *result.Adoption.ElapsedMS)
		}
		for _, feature := range result.Adoption.Features {
			_, _ = fmt.Fprintf(w, "- %s: %s", feature.Feature, feature.Class)
			var work []string
			if len(feature.SealableDocs) > 0 {
				work = append(work, fmt.Sprintf("%d doc(s) to seal, %d task(s) to re-prove", len(feature.SealableDocs), feature.ReproveCount))
			} else if !result.Adoption.Apply && feature.ReproveCount > 0 {
				work = append(work, fmt.Sprintf("%d task(s) to re-prove", feature.ReproveCount))
			}
			if len(feature.SealablePasses) > 0 {
				work = append(work, fmt.Sprintf("%d recorded pass(es) to seal", len(feature.SealablePasses)))
			}
			if len(work) > 0 {
				_, _ = fmt.Fprintf(w, " (%s)", strings.Join(work, ", "))
			}
			if len(feature.SealedDocs) > 0 {
				_, _ = fmt.Fprintf(w, " sealed=%d", len(feature.SealedDocs))
			}
			if len(feature.Verified) > 0 || len(feature.Failed) > 0 || feature.Skipped > 0 {
				_, _ = fmt.Fprintf(w, " verified=%d failed=%d skipped=%d", len(feature.Verified), len(feature.Failed), feature.Skipped)
			}
			if feature.Reason != "" {
				_, _ = fmt.Fprintf(w, " (%s)", feature.Reason)
			}
			if feature.ElapsedMS != nil {
				_, _ = fmt.Fprintf(w, " elapsed=%d ms", *feature.ElapsedMS)
			}
			_, _ = fmt.Fprintln(w)
			if work := feature.Workload; work != nil {
				if work.Available && work.Tasks != nil && work.Steps != nil {
					_, _ = fmt.Fprintf(w, "  workload: %d task(s), %d declared step(s)\n", *work.Tasks, *work.Steps)
				} else {
					_, _ = fmt.Fprintf(w, "  workload unavailable: %s\n", work.Reason)
				}
			}
			if feature.EvidencePersisted != nil && !*feature.EvidencePersisted {
				_, _ = fmt.Fprintln(w, "  evidence not persisted; task results describe this attempt only")
			}
			for _, pass := range feature.SealablePasses {
				_, _ = fmt.Fprintf(w, "  seal %s at %s\n", pass.TaskID, pass.Commit)
			}
			for _, pass := range feature.SealedPasses {
				_, _ = fmt.Fprintf(w, "  sealed %s at %s\n", pass.TaskID, pass.Commit)
			}
			for _, pass := range feature.UnsealedPasses {
				_, _ = fmt.Fprintf(w, "  unsealed %s (%s): %s\n", pass.TaskID, pass.Reason, pass.Detail)
			}
			printEvidenceWithRunDetails(w, feature.Evidence, "  ", result.Adoption.Apply)
		}
	}

	printVerification(w, result.Verification)

	if result.Release != nil {
		_, _ = fmt.Fprintln(w, "Release:")
		if result.Release.Scope != nil {
			_, _ = fmt.Fprintf(w, "Scope: %s; guarantee: %s\n", result.Release.Scope.Description(), result.Release.Scope.Guarantee)
		}
		if result.Release.Worktree.InputBinding != "" {
			_, _ = fmt.Fprintf(w, "- committed input binding: %s\n", result.Release.Worktree.InputBinding)
		}
		for _, feature := range result.Release.Features {
			_, _ = fmt.Fprintf(w, "- %s:", feature.Feature)
			for _, criterion := range feature.Criteria {
				verdict := "pass"
				if !criterion.Passed {
					verdict = "FAIL"
				}
				_, _ = fmt.Fprintf(w, " %s=%s", criterion.Name, verdict)
			}
			if len(feature.Pending) > 0 {
				_, _ = fmt.Fprintf(w, " pending: %s", strings.Join(feature.Pending, ", "))
			}
			_, _ = fmt.Fprintln(w)
			printEvidence(w, feature.Evidence, "  ")
			if len(feature.DeliveryOnly) > 0 {
				_, _ = fmt.Fprintf(w, "  only delivery proofs cover: %s\n", strings.Join(feature.DeliveryOnly, ", "))
			}
		}
		switch {
		case result.Release.Worktree.GitSkipped:
			_, _ = fmt.Fprintln(w, "- worktree: no usable git (blocking)")
		case len(result.Release.Worktree.Blockers) > 0:
			_, _ = fmt.Fprintf(w, "- worktree: %d uncommitted path(s)\n", len(result.Release.Worktree.Blockers))
		default:
			_, _ = fmt.Fprintln(w, "- worktree: clean")
		}
		for _, warning := range result.Release.RepositoryWarnings {
			_, _ = fmt.Fprintf(w, "- warning: %s\n", warning)
		}
	}

	if result.Consolidation != nil {
		printConsolidation(w, result.Consolidation)
	}

	printTrace(w, result.Trace)

	if len(result.Blockers) > 0 {
		_, _ = fmt.Fprintln(w, "Blockers:")
		for _, blocker := range result.Blockers {
			_, _ = fmt.Fprintf(w, "- %s\n", blocker)
		}
	}

	if result.NextAction != "" {
		_, _ = fmt.Fprintf(w, "Next action: %s\n", result.NextAction)
	}

	PrintWarnings(w, result.Warnings)

	_, _ = fmt.Fprintf(w, "Exit code: %d\n", result.ExitCode)
}

// printVerification renders the result of a portfolio run of verify: one line
// per feature with its outcome and, under it, what a run with the feature
// name reports for it.
func printVerification(w io.Writer, status *VerificationStatus) {
	if status == nil {
		return
	}
	_, _ = fmt.Fprintln(w, "Verification:")
	_, _ = fmt.Fprintf(w, "Verification elapsed: %d ms\n", status.ElapsedMS)
	for _, feature := range status.Features {
		_, _ = fmt.Fprintf(w, "- %s: %s", feature.Feature, feature.Outcome)
		// The numbers of a feature the run selected in.
		if len(feature.Evidence) > 0 || feature.Skipped > 0 {
			failed := 0
			for _, entry := range feature.Evidence {
				if entry.Passed != nil && !*entry.Passed {
					failed++
				}
			}
			_, _ = fmt.Fprintf(w, " re-proven=%d failed=%d skipped=%d", len(feature.Evidence)-failed, failed, feature.Skipped)
		}
		if feature.Reason != "" {
			_, _ = fmt.Fprintf(w, " (%s)", feature.Reason)
		}
		if feature.ElapsedMS != nil {
			_, _ = fmt.Fprintf(w, " elapsed=%d ms", *feature.ElapsedMS)
		}
		_, _ = fmt.Fprintln(w)
		if feature.EvidencePersisted != nil && !*feature.EvidencePersisted {
			_, _ = fmt.Fprintln(w, "  evidence not persisted; task results describe this attempt only")
		}
		printEvidenceWithRunDetails(w, feature.Evidence, "  ", true)
		if len(feature.NotRun) > 0 {
			_, _ = fmt.Fprintf(w, "  not run: %s\n", strings.Join(feature.NotRun, ", "))
		}
		if len(feature.Kept) > 0 {
			kept := make([]string, 0, len(feature.Kept))
			for _, task := range feature.Kept {
				entry := task.TaskID + " at " + task.Commit
				if task.Sealed {
					entry += " (sealed by adoption)"
				}
				kept = append(kept, entry)
			}
			_, _ = fmt.Fprintf(w, "  kept as delivered: %s\n", strings.Join(kept, ", "))
		}
		if len(feature.LeftForAdoption) > 0 {
			_, _ = fmt.Fprintf(w, "  left for adoption: %s — walden adopt %s\n", strings.Join(feature.LeftForAdoption, ", "), feature.Feature)
		}
		if len(feature.Superseded) > 0 {
			_, _ = fmt.Fprintf(w, "  superseded: %s\n", formatSupersededTasks(feature.Superseded))
		}
	}
}

func formatSupersededTasks(tasks []SupersededTaskView) string {
	items := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if len(task.Links) == 0 {
			items = append(items, task.TaskID)
			continue
		}
		items = append(items, fmt.Sprintf("%s (%s)", task.TaskID, formatContractLinks(task.Links)))
	}
	return strings.Join(items, ", ")
}

func formatContractLinks(links []evidence.ContractLink) string {
	parts := make([]string, 0, len(links))
	for _, link := range links {
		parts = append(parts, fmt.Sprintf("%s by %s", linkPastTense(link.Kind), link.By))
	}
	return strings.Join(parts, ", ")
}

// PrintWarnings renders the warnings section of a text result, or nothing when
// there is no warning.
func PrintWarnings(w io.Writer, warnings []string) {
	if len(warnings) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "Warnings:")
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(w, "- %s\n", warning)
	}
}

// Envelope is the versioned JSON wrapper for machine-readable CLI output.
type Envelope struct {
	SchemaVersion string `json:"schema_version"`
	Command       string `json:"command"`
	OK            bool   `json:"ok"`
	Result        Result `json:"result"`
}

// PrintJSON renders the result inside a versioned JSON envelope.
func PrintJSON(w io.Writer, command string, result Result) error {
	envelope := Envelope{
		SchemaVersion: "v0beta1",
		Command:       command,
		OK:            result.ExitCode == 0,
		Result:        result,
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(envelope)
}
