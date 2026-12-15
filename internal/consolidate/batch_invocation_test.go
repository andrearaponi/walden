package consolidate_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/consolidate"
	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
	"github.com/andrearaponi/walden/internal/workflow"
)

type batchMarkerRunner struct{ output []string }

func (r *batchMarkerRunner) Run(ctx context.Context, name string, args ...string) (shell.Response, error) {
	response, err := shell.NewExecRunner().Run(ctx, name, args...)
	r.output = append(r.output, response.Stdout)
	return response, err
}

func TestCompleteAllInvocationLinkWork(t *testing.T) {
	for _, failSecond := range []bool{false, true} {
		t.Run(fmt.Sprintf("fail-second=%v", failSecond), func(t *testing.T) {
			root := invocationFixture(t, 8, true, false)
			if failSecond {
				feature, err := spec.LoadFeature(root, "feature-0001")
				if err != nil {
					t.Fatal(err)
				}
				feature.Tasks.Body = strings.Replace(feature.Tasks.Body, "printf MARKER-1-2", "printf MARKER-1-2; exit 7", 1)
				feature.Tasks.Fields["approved_fingerprint"] = spec.Fingerprint(feature.Tasks.Path, feature.Tasks.Body)
				if err := spec.SaveDocument(feature.Tasks); err != nil {
					t.Fatal(err)
				}
			}
			operations := map[string]int{}
			reads := map[string]int{}
			restore := consolidate.ObserveSnapshotWork(func(op, path string) {
				operations[op]++
				if op == "link-read" {
					reads[path]++
				}
			})
			defer restore()
			runner := &batchMarkerRunner{}
			result, err := workflow.CompleteAllTasks(context.Background(), root, "feature-0001", runner)
			if (err != nil) != failSecond {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			want := []string{"1", "2"}
			if failSecond {
				want = want[:1]
				if result.FailedTask != "2" {
					t.Fatalf("failed task=%q", result.FailedTask)
				}
			}
			if !reflect.DeepEqual(result.CompletedLeafTasks, want) || !reflect.DeepEqual(result.CompletedTasks, want) {
				t.Fatalf("completed prefix=%+v want %v", result, want)
			}
			if !reflect.DeepEqual(runner.output, []string{"MARKER-1-1", "MARKER-1-2"}) {
				t.Fatalf("actual ordered proof output=%q", runner.output)
			}
			feature, loadErr := spec.LoadFeature(root, "feature-0001")
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			tree, parseErr := spec.ParseTaskTree(feature.Tasks)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			for i, leaf := range tree.LeafTasks() {
				if leaf.Completed != (i < len(want)) {
					t.Fatalf("plan leaf=%+v want prefix %v", leaf, want)
				}
			}
			ledger, loadErr := evidence.Load(root, "feature-0001")
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if len(ledger.Tasks) != len(want) {
				t.Fatalf("ledger=%+v", ledger.Tasks)
			}
			for _, id := range want {
				record := ledger.Tasks[id]
				if record.Result != evidence.ResultPassed || record.Execution == nil || record.Execution.Origin != "complete" || record.CodeIdentity == "" {
					t.Fatalf("ledger task %s=%+v", id, record)
				}
			}
			t.Logf("actual batch link work=%v reads=%v", operations, reads)
			if operations["scan"] != 1 || operations["link-read"] != 8 || operations["index-build"] != 1 || len(reads) != 8 {
				t.Fatalf("want 1/8/1 across entire batch, got %v", operations)
			}
			for path, n := range reads {
				if n != 1 {
					t.Errorf("repeated link read %s=%d", path, n)
				}
			}
		})
	}
}

func TestCompleteAllExemptThenAuthorityWithdrawal(t *testing.T) {
	root := invocationFixture(t, 8, true, false)
	owner, err := spec.LoadFeature(root, "feature-0001")
	if err != nil {
		t.Fatal(err)
	}
	owner.Requirements.Body = strings.Replace(owner.Requirements.Body, "`feature-0000#R1.AC1`", "`feature-0000#R1.AC1`, `feature-0000#R1.AC2`", 1)
	owner.Requirements.Fields["approved_fingerprint"] = spec.Fingerprint(owner.Requirements.Path, owner.Requirements.Body)
	owner.Design.Fields["source_requirements_fingerprint"] = owner.Requirements.Fields["approved_fingerprint"]
	for _, doc := range []spec.Document{owner.Requirements, owner.Design} {
		if err := spec.SaveDocument(doc); err != nil {
			t.Fatal(err)
		}
	}
	operations := map[string]int{}
	restore := consolidate.ObserveSnapshotWork(func(op, _ string) { operations[op]++ })
	defer restore()
	runner := &batchMarkerRunner{}
	result, err := workflow.CompleteAllTasks(context.Background(), root, "feature-0000", runner)
	if err != nil || len(result.CompletedLeafTasks) != 0 || len(runner.output) != 0 {
		t.Fatalf("exempt batch=%+v err=%v actual=%q", result, err, runner.output)
	}
	if _, err := os.Stat(filepath.Join(root, ".walden", "evidence", "feature-0000.json")); !os.IsNotExist(err) {
		t.Fatalf("exempt batch wrote ledger: %v", err)
	}
	if operations["scan"] != 1 || operations["link-read"] != 8 || operations["index-build"] != 1 {
		t.Fatalf("exempt work=%v", operations)
	}
	feature, err := spec.LoadFeature(root, "feature-0000")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := spec.ParseTaskTree(feature.Tasks)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaf := range tree.LeafTasks() {
		if leaf.Completed {
			t.Fatalf("exempt leaf was checked: %+v", leaf)
		}
	}
	// A new call in the same process must see withdrawn authority, not a cache.
	owner.Requirements.Fields["status"] = "draft"
	if err := spec.SaveDocument(owner.Requirements); err != nil {
		t.Fatal(err)
	}
	operations = map[string]int{}
	result, err = workflow.CompleteAllTasks(context.Background(), root, "feature-0000", runner)
	if err != nil || !reflect.DeepEqual(result.CompletedLeafTasks, []string{"1", "2"}) || !reflect.DeepEqual(runner.output, []string{"MARKER-0-1", "MARKER-0-2"}) {
		t.Fatalf("withdrawn batch=%+v err=%v actual=%q", result, err, runner.output)
	}
	ledger, err := evidence.Load(root, "feature-0000")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Tasks) != 2 || ledger.Tasks["1"].Result != evidence.ResultPassed || ledger.Tasks["2"].Result != evidence.ResultPassed {
		t.Fatalf("withdrawn ledger=%+v", ledger)
	}
	if operations["scan"] != 1 || operations["link-read"] != 8 || operations["index-build"] != 1 {
		t.Fatalf("new invocation reused or reread facts: %v", operations)
	}
}
