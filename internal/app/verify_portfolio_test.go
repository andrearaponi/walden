package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
)

// treeFiles reads every file under a root, by path: the working tree and
// .walden alike. The database of the repository is left out.
func treeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read the files under %s: %v", root, err)
	}
	return files
}

// effects is what a command may leave in a root: the steps of its proofs,
// the file a declared probe leaves, the git processes it starts and the
// files it writes.
type effects struct {
	root     string
	sentinel string // empty where the root declares no probe
	steps    *int
	gitCalls string
	before   map[string]string
}

// watchEffects starts to observe a root. From here on every proof step
// passes and is counted, and so is every git process.
func watchEffects(t *testing.T, root, sentinel string) *effects {
	t.Helper()
	return &effects{root: root, sentinel: sentinel, steps: passingRunner(t), gitCalls: countGit(t), before: treeFiles(t, root)}
}

// requireNone fails the test when a command left an effect.
func (e *effects) requireNone(t *testing.T, label string) {
	t.Helper()
	if *e.steps != 0 {
		t.Errorf("%s: %d proof step(s) ran", label, *e.steps)
	}
	if e.sentinel != "" {
		if _, err := os.Stat(e.sentinel); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the environment probe ran (stat: %v)", label, err)
		}
	}
	if n := gitCallCount(t, e.gitCalls); n != 0 {
		t.Errorf("%s: git was started %d time(s)", label, n)
	}
	if !reflect.DeepEqual(treeFiles(t, e.root), e.before) {
		t.Errorf("%s: a file of the working tree or under .walden changed", label)
	}
}

// requireAll is the control of requireNone: a command that is not refused
// runs its steps and the probe, starts git and writes under .walden, and
// nowhere else.
func (e *effects) requireAll(t *testing.T, label string, steps int) {
	t.Helper()
	if *e.steps != steps {
		t.Errorf("%s: %d proof step(s) ran, want %d", label, *e.steps, steps)
	}
	if _, err := os.Stat(e.sentinel); err != nil {
		t.Errorf("%s: the environment probe did not run: %v", label, err)
	}
	if n := gitCallCount(t, e.gitCalls); n == 0 {
		t.Errorf("%s: the wrapper saw no git process", label)
	}
	written := false
	after := treeFiles(t, e.root)
	for path, content := range after {
		if e.before[path] == content {
			continue
		}
		if !strings.HasPrefix(path, filepath.Join(e.root, ".walden")+string(filepath.Separator)) {
			t.Errorf("%s: %s changed, a file outside .walden", label, path)
		}
		written = true
	}
	if !written || len(after) < len(e.before) {
		t.Errorf("%s: no file under .walden changed (%d files before, %d after)", label, len(e.before), len(after))
	}
}

// requireRejected runs an invocation with --json and in text mode. Both exit
// 1 with the error: as the summary of the one envelope, and alone on standard
// error with nothing on standard output.
func requireRejected(t *testing.T, want string, args ...string) {
	t.Helper()
	result, code := integrityCLI(t, args...)
	if code != 1 || result.Summary != want {
		t.Errorf("%v --json: exit %d, summary\n  %s\nwant exit 1 and\n  %s", args, code, result.Summary, want)
	}
	var stdout, stderr bytes.Buffer
	code = Run(args, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || strings.TrimSpace(stderr.String()) != want {
		t.Errorf("%v: exit %d, standard output %q, standard error\n  %s\nwant exit 1, no output and\n  %s", args, code, stdout.String(), stderr.String(), want)
	}
}

// declareSentinelProbe declares a probe that leaves a file whenever it runs,
// and returns the file.
func declareSentinelProbe(t *testing.T, root string) string {
	t.Helper()
	sentinel := filepath.Join(t.TempDir(), "probe-ran")
	probes := fmt.Sprintf("- sentinel: [\"touch\", %q]\n", sentinel)
	if err := os.WriteFile(filepath.Join(root, ".walden", "environment.md"), []byte(probes), 0o644); err != nil {
		t.Fatalf("declare the probe: %v", err)
	}
	return sentinel
}

func TestVerifyPortfolioArguments(t *testing.T) {
	outsideAChain(t)
	const (
		needsName  = "--task needs a feature name: run 'walden verify --help'"
		oneName    = "verify takes at most one feature name"
		noFeatures = "no feature specs found: run 'walden feature init <feature-name>' to create one"
	)

	t.Run("a task without a feature name, and two feature names", func(t *testing.T) {
		// markers holds the completed leaf 1.1 and the pending leaf 1.2,
		// second holds two pending leaves, and a declared probe leaves a
		// file whenever it runs.
		root, sentinel := setupSelectionRepo(t)
		addReleasableFeature(t, root, "second")
		watch := watchEffects(t, root, sentinel)

		for _, tc := range []struct {
			args []string
			want string
		}{
			{[]string{"verify", "--task", "1.1"}, needsName},
			{[]string{"verify", "--task", "1.1", "--check"}, needsName},
			{[]string{"verify", "--all", "--task", "1.1"}, needsName},
			{[]string{"verify", "--task", "1.1", "--task", "1.2"}, needsName},
			{[]string{"verify", "--task", "9.9"}, needsName},
			{[]string{"verify", "--task", ""}, needsName},
			{[]string{"verify", "markers", "second"}, oneName},
			{[]string{"verify", "markers", "second", "--all"}, oneName},
			{[]string{"verify", "markers", "second", "--check"}, oneName},
			{[]string{"verify", "markers", "second", "--task", "1.1"}, oneName},
			{[]string{"verify", "markers", "markers"}, oneName},
			{[]string{"verify", "markers", "second", "third"}, oneName},
		} {
			requireRejected(t, tc.want, tc.args...)
			watch.requireNone(t, strings.Join(tc.args, " "))
		}

		// Control: in the same repository the run that is not rejected proves
		// the one completed task, runs the probe, starts git and writes the
		// ledger. Without it the four observations above could not fail.
		integrityMustCLI(t, "verify", "--all")
		watch.requireAll(t, "verify --all", 1)
	})

	t.Run("a repository without features", func(t *testing.T) {
		root := chdirContract(t)
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"repo", "init"}, &stdout, &stderr); code != 0 {
			t.Fatalf("repo init exited %d: %s", code, stderr.String())
		}
		watch := watchEffects(t, root, declareSentinelProbe(t, root))

		for _, args := range [][]string{{"verify"}, {"verify", "--all"}, {"verify", "--check"}, {"verify", "--all", "--check"}} {
			requireRejected(t, noFeatures, args...)
			watch.requireNone(t, strings.Join(args, " "))
		}
		// The error is the one of walden validate there, word for word.
		requireRejected(t, noFeatures, "validate")
	})

	t.Run("a directory without .walden", func(t *testing.T) {
		root := chdirContract(t)
		watch := watchEffects(t, root, "")

		for _, args := range [][]string{{"verify"}, {"verify", "--all"}, {"verify", "--check"}, {"verify", "--all", "--check"}} {
			requireRejected(t, noFeatures, args...)
			watch.requireNone(t, strings.Join(args, " "))
		}
		requireRejected(t, noFeatures, "validate")
		if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
			t.Errorf("the directory holds %d entr(ies) after the rejected runs (%v), want none", len(entries), err)
		}
	})
}

func TestVerifyPortfolioRefusedInsideAProof(t *testing.T) {
	outsideAChain(t)
	// Task 1.1 of markers is completed, task 1.2 is pending, and a declared
	// probe leaves a file whenever it runs.
	root, sentinel := setupSelectionRepo(t)
	watch := watchEffects(t, root, sentinel)
	elsewhere := t.TempDir()

	task := func(id string) proofchain.Entry {
		return proofchain.Entry{Root: root, Feature: verifyTaskFeature, Task: id}
	}
	value := func(entries ...proofchain.Entry) string { return proofchain.Chain(entries).Encode() }
	probe := proofchain.Entry{Root: root, Probe: "sentinel"}
	outer := proofchain.Entry{Root: elsewhere, Feature: "other", Task: "7"}

	// The texts of a refusal, as TestRefusedCommandHasNoEffect fixes them for
	// walden adopt --apply without a feature name.
	const refused = ": refused, nothing was run. "
	const above = "Running above this command, outermost first: "
	taskText := func(feature, id string, chain ...string) string {
		return "task " + id + " of " + feature + " is running its proof above this command, which would run that proof again" + refused +
			above + strings.Join(append(chain, "task "+id+" of "+feature+" in "+root), " > ") +
			". In the plan, remove the step or narrow it to walden verify " + feature + " --task <another task>"
	}
	probeText := `environment probe "sentinel" of this repository started this command, which would run the probe again` + refused +
		above + "probe sentinel in " + root + ". Remove the Walden command from the probe in .walden/environment.md"
	var eight proofchain.Chain
	var eightNames []string
	for i := 1; i <= 8; i++ {
		eight = append(eight, proofchain.Entry{Root: elsewhere, Feature: "other", Task: strconv.Itoa(i)})
		eightNames = append(eightNames, "task "+strconv.Itoa(i)+" of other in "+elsewhere)
	}
	limitText := "8 proofs and probes are running above this command, the most Walden nests" + refused + above + strings.Join(eightNames, " > ")
	unreadableText := "WALDEN_PROOF_CHAIN does not hold a chain of proofs (it is not a JSON list of entries)" + refused +
		`Its value: "not a chain". Walden sets the variable for the steps it starts; unset it to run this command on its own`

	cases := []struct {
		name  string
		chain string
		args  []string
		want  string
	}{
		// Inside the proof of a task of the root, whatever the flags.
		{"inside a completed task", value(task("1.1")), []string{"verify"}, taskText("markers", "1.1")},
		{"inside a completed task, with --all", value(task("1.1")), []string{"verify", "--all"}, taskText("markers", "1.1")},
		{"inside a completed task, with --check", value(task("1.1")), []string{"verify", "--check"}, taskText("markers", "1.1")},
		{"inside a completed task, with --all and --check", value(task("1.1")), []string{"verify", "--all", "--check"}, taskText("markers", "1.1")},

		// Whatever the state of the task: 1.2 is pending, and the root holds
		// no feature named ghost. Nothing of the root is read before the
		// refusal.
		{"inside a pending task", value(task("1.2")), []string{"verify"}, taskText("markers", "1.2")},
		{"inside a pending task, with --all", value(task("1.2")), []string{"verify", "--all"}, taskText("markers", "1.2")},
		{"inside a pending task, with --check", value(task("1.2")), []string{"verify", "--check"}, taskText("markers", "1.2")},
		{"inside a task of a feature the root does not hold", value(proofchain.Entry{Root: root, Feature: "ghost", Task: "1"}), []string{"verify"}, taskText("ghost", "1")},

		// The task of the root may be anywhere in the chain, which the error
		// names from its outermost entry.
		{"inside a task of the root, below a task of another root", value(outer, task("1.1")), []string{"verify"}, taskText("markers", "1.1", "task 7 of other in "+elsewhere)},

		// A probe of the root, the limit, a value that is no chain: as for a
		// run with a feature name.
		{"under a probe of the root", value(probe), []string{"verify"}, probeText},
		{"under a probe of the root, with --check", value(probe), []string{"verify", "--check"}, probeText},
		{"under eight entries", eight.Encode(), []string{"verify"}, limitText},
		{"under eight entries, with --all", eight.Encode(), []string{"verify", "--all"}, limitText},
		{"under a text that is no chain", "not a chain", []string{"verify"}, unreadableText},
		{"under a text that is no chain, with --check", "not a chain", []string{"verify", "--check"}, unreadableText},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(proofchain.EnvVar, tc.chain)
			requireRejected(t, tc.want, tc.args...)
			watch.requireNone(t, strings.Join(tc.args, " "))

			// The text is the one walden adopt --apply gives under the same
			// chain: both address every feature of the root.
			requireRejected(t, tc.want, "adopt", "--apply")
			watch.requireNone(t, "adopt --apply")
		})
	}

	// Under a chain that holds a task and a probe of another root the run is
	// not refused, though the feature and the task have the names of this
	// root: it proves the completed task, runs the probe, starts git and
	// writes the ledger. It is also the control of the observations above.
	t.Run("a chain of another root does not refuse the run", func(t *testing.T) {
		t.Setenv(proofchain.EnvVar, value(
			proofchain.Entry{Root: elsewhere, Probe: "sentinel"},
			proofchain.Entry{Root: elsewhere, Feature: verifyTaskFeature, Task: "1.1"},
		))
		integrityMustCLI(t, "verify", "--all")
		watch.requireAll(t, "verify --all", 1)
	})
}
