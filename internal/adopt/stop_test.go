package adopt

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/shell"
)

// stopFixture is a root with three features, adopted in this order: two
// whose completed task is proven again, and one from before the fingerprints,
// whose three documents adoption seals before it proves its task.
func stopFixture(t *testing.T) string {
	t.Helper()
	requireGit(t)
	// The repository reads no git configuration but its own.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	sealedDocs(t, root, "a-kept", true)
	sealedDocs(t, root, "b-stopped", true)
	preFingerprintDocs(t, root, "c-untouched")
	return root
}

// filesOf reads every file of a feature: its documents and its ledger.
func filesOf(t *testing.T, root, feature string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, ".walden", "specs", feature), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read the documents of %s: %v", feature, err)
	}
	if data, err := os.ReadFile(evidence.DocumentPath(root, feature)); err == nil {
		files[evidence.DocumentPath(root, feature)] = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read the ledger of %s: %v", feature, err)
	}
	return files
}

func recordedResult(t *testing.T, root, feature string) string {
	t.Helper()
	ledger, err := evidence.Load(root, feature)
	if err != nil {
		t.Fatalf("load the ledger of %s: %v", feature, err)
	}
	return ledger.Tasks["1.1"].Result
}

func TestApplyStopsAtAStop(t *testing.T) {
	// In this package a stop is a canceled context: the runner cancels it in
	// the step it names, as the watch of the command does at a stop signal.
	adopt := func(t *testing.T, root string, stopIn int) (steps int, started []string, err error) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		runner := diagnosticsRunnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
			if steps++; steps == stopIn {
				cancel()
			}
			return shell.Response{Stdout: "ok", ExitCode: 0}, nil
		})
		_, err = ApplyWithOptions(ctx, root, "", runner, ApplyOptions{FeatureStarted: func(name string, _, _ int) {
			started = append(started, name)
		}})
		return steps, started, err
	}

	t.Run("the stop arrives in the proof of the second feature", func(t *testing.T) {
		root := stopFixture(t)
		stoppedBefore := filesOf(t, root, "b-stopped")
		untouchedBefore := filesOf(t, root, "c-untouched")

		steps, started, err := adopt(t, root, 2)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("adoption returned %v, want the error of a stop", err)
		}
		if steps != 2 || !reflect.DeepEqual(started, []string{"a-kept", "b-stopped"}) {
			t.Errorf("%d steps ran and the features started are %v; want two steps and no third feature", steps, started)
		}
		// The feature saved before the stop is kept.
		if got := recordedResult(t, root, "a-kept"); got != evidence.ResultPassed {
			t.Errorf("the feature adopted before the stop is recorded as %q, want %q", got, evidence.ResultPassed)
		}
		// The proof the stop arrived in is not recorded.
		if !reflect.DeepEqual(filesOf(t, root, "b-stopped"), stoppedBefore) {
			t.Error("the feature whose proof was interrupted changed")
		}
		// The next feature is not touched: its documents are not sealed.
		if !reflect.DeepEqual(filesOf(t, root, "c-untouched"), untouchedBefore) {
			t.Error("the feature after the stop changed")
		}
	})

	// The control: without a stop the three features are adopted, and the
	// observations above can tell.
	t.Run("control: without a stop every feature is adopted", func(t *testing.T) {
		root := stopFixture(t)
		untouchedBefore := filesOf(t, root, "c-untouched")

		steps, started, err := adopt(t, root, 0)

		if err != nil {
			t.Fatalf("adoption returned %v", err)
		}
		if steps != 3 || !reflect.DeepEqual(started, []string{"a-kept", "b-stopped", "c-untouched"}) {
			t.Errorf("%d steps ran and the features started are %v; want three of each", steps, started)
		}
		for _, feature := range []string{"a-kept", "b-stopped", "c-untouched"} {
			if got := recordedResult(t, root, feature); got != evidence.ResultPassed {
				t.Errorf("%s is recorded as %q, want %q", feature, got, evidence.ResultPassed)
			}
		}
		after := filesOf(t, root, "c-untouched")
		if reflect.DeepEqual(after, untouchedBefore) {
			t.Error("adoption left the documents of the last feature as they were: it did not seal them")
		}
		for path, content := range after {
			if strings.HasSuffix(path, "requirements.md") && !strings.Contains(content, "approved_fingerprint:") {
				t.Errorf("the requirements of the last feature are not sealed:\n%s", content)
			}
		}
	})
}
