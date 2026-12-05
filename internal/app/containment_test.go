package app

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/testutil"
)

// outsideAChain gives a test what it must not inherit. The suite may itself
// run inside a proof, so the test starts from no chain and sets the one each
// command starts from; and the repositories it makes read no git
// configuration but their own, so that nothing of the machine, such as a
// file system monitor, reaches them.
func outsideAChain(t *testing.T) {
	t.Helper()
	t.Setenv(proofchain.EnvVar, "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// waldenFiles reads every file under .walden, by path.
func waldenFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(root, ".walden"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read .walden: %v", err)
	}
	return files
}

// countGit puts a wrapper ahead of git on PATH: it adds a line to a file for
// every git process and then runs the real one. No seam of this package sees
// a git call. It returns the file.
func countGit(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available in PATH")
	}
	wrappers := t.TempDir()
	calls := filepath.Join(t.TempDir(), "git.calls")
	script := "#!/bin/sh\necho \"$*\" >> \"$WALDEN_TEST_GIT_CALLS\"\nexec \"" + git + "\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(wrappers, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write the git wrapper: %v", err)
	}
	t.Setenv("WALDEN_TEST_GIT_CALLS", calls)
	t.Setenv("PATH", wrappers+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func gitCallCount(t *testing.T, calls string) int {
	t.Helper()
	data, err := os.ReadFile(calls)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatalf("read the git calls: %v", err)
	}
	return strings.Count(string(data), "\n")
}

// passingRunner makes every proof step pass and counts the steps.
func passingRunner(t *testing.T) *int {
	t.Helper()
	steps := 0
	previous := commandRunner
	commandRunner = integrityRunnerFunc(func(context.Context, string, ...string) (shell.Response, error) {
		steps++
		return shell.Response{Stdout: "ok"}, nil
	})
	t.Cleanup(func() { commandRunner = previous })
	return &steps
}

func TestRefusedCommandHasNoEffect(t *testing.T) {
	outsideAChain(t)
	// Task 1.1 of markers is completed, task 1.2 is pending, and a declared
	// probe leaves a file whenever it runs.
	root, sentinel := setupSelectionRepo(t)
	runner := overrideCommandRunner(t, testutil.NewFakeRunner())
	gitCalls := countGit(t)
	before := waldenFiles(t, root)
	elsewhere := t.TempDir()

	task := func(id string) proofchain.Entry {
		return proofchain.Entry{Root: root, Feature: verifyTaskFeature, Task: id}
	}
	value := func(entries ...proofchain.Entry) string { return proofchain.Chain(entries).Encode() }
	probe := proofchain.Entry{Root: root, Probe: "sentinel"}

	const refused = ": refused, nothing was run. "
	const above = "Running above this command, outermost first: "
	taskText := func(feature, id string) string {
		return "task " + id + " of " + feature + " is running its proof above this command, which would run that proof again" + refused +
			above + "task " + id + " of " + feature + " in " + root +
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
		// The eight invocations that address task 1.1, inside its proof.
		{"verify", value(task("1.1")), []string{"verify", "markers"}, taskText("markers", "1.1")},
		{"verify --all", value(task("1.1")), []string{"verify", "markers", "--all"}, taskText("markers", "1.1")},
		{"verify --check", value(task("1.1")), []string{"verify", "markers", "--check"}, taskText("markers", "1.1")},
		{"verify --task", value(task("1.1")), []string{"verify", "markers", "--task", "1.1"}, taskText("markers", "1.1")},
		{"task complete", value(task("1.1")), []string{"task", "complete", "markers", "1.1"}, taskText("markers", "1.1")},
		{"task complete-all", value(task("1.1")), []string{"task", "complete-all", "markers"}, taskText("markers", "1.1")},
		{"adopt of the feature, with --apply", value(task("1.1")), []string{"adopt", "markers", "--apply"}, taskText("markers", "1.1")},
		{"adopt of the root, with --apply", value(task("1.1")), []string{"adopt", "--apply"}, taskText("markers", "1.1")},

		// The answer does not depend on the state of the task: 1.2 is pending.
		{"verify, inside a pending task", value(task("1.2")), []string{"verify", "markers"}, taskText("markers", "1.2")},
		{"verify --task, inside a pending task", value(task("1.2")), []string{"verify", "markers", "--task", "1.2"}, taskText("markers", "1.2")},
		{"task complete, inside a pending task", value(task("1.2")), []string{"task", "complete", "markers", "1.2"}, taskText("markers", "1.2")},
		{"task complete-all, inside a pending task", value(task("1.2")), []string{"task", "complete-all", "markers"}, taskText("markers", "1.2")},
		{"adopt of the root, inside a pending task", value(task("1.2")), []string{"adopt", "--apply"}, taskText("markers", "1.2")},

		// Nor on the feature: it is not read before the refusal.
		{"verify, a feature that does not exist", value(proofchain.Entry{Root: root, Feature: "ghost", Task: "1"}), []string{"verify", "ghost"}, taskText("ghost", "1")},
		{"verify, the feature spelled another way", value(task("1.1")), []string{"verify", "Markers"}, taskText("markers", "1.1")},
		{"adopt, the feature spelled another way", value(task("1.1")), []string{"adopt", "Markers", "--apply"}, taskText("markers", "1.1")},

		// The limit, a value that is not a chain, a probe of the root.
		{"verify, under eight entries", eight.Encode(), []string{"verify", "markers"}, limitText},
		{"evidence status, under eight entries", eight.Encode(), []string{"evidence", "status", "markers"}, limitText},
		{"verify, under a value that is not a chain", "not a chain", []string{"verify", "markers"}, unreadableText},
		{"evidence status, under a value that is not a chain", "not a chain", []string{"evidence", "status", "markers"}, unreadableText},
		{"verify, under a probe of the root", value(probe), []string{"verify", "markers"}, probeText},
		{"task complete, under a probe of the root", value(probe), []string{"task", "complete", "markers", "1.2"}, probeText},
		{"evidence status, under a probe of the root", value(probe), []string{"evidence", "status", "markers"}, probeText},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(proofchain.EnvVar, tc.chain)

			// With --json: ok false, the error as the summary, exit 1.
			result, code := integrityCLI(t, tc.args...)
			if code != 1 || result.Summary != tc.want {
				t.Errorf("--json: exit %d, summary\n  %s\nwant exit 1 and\n  %s", code, result.Summary, tc.want)
			}
			// In text mode: the error on standard error, nothing printed.
			var stdout, stderr bytes.Buffer
			code = Run(tc.args, &stdout, &stderr)
			if code != 1 || stdout.Len() != 0 || strings.TrimSpace(stderr.String()) != tc.want {
				t.Errorf("text mode: exit %d, stdout %q, stderr\n  %s\nwant exit 1, no output and\n  %s", code, stdout.String(), stderr.String(), tc.want)
			}

			if calls := runner.Calls(); len(calls) != 0 {
				t.Errorf("the refused command ran proof steps: %v", calls)
			}
			if _, err := os.Stat(sentinel); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the refused command ran the environment probe (stat: %v)", err)
			}
			if n := gitCallCount(t, gitCalls); n != 0 {
				t.Errorf("the refused command started git %d time(s)", n)
			}
			if !reflect.DeepEqual(waldenFiles(t, root), before) {
				t.Error("the refused command changed a file under .walden")
			}
		})
	}

	// Positive control: in the same repository a command that is not refused
	// runs its step, the probe and git, and writes the ledger. Without it
	// the four observations above could not fail.
	t.Run("control: a command that is not refused leaves all four", func(t *testing.T) {
		t.Setenv(proofchain.EnvVar, value(task("1.2")))
		steps := passingRunner(t)

		integrityMustCLI(t, "verify", "markers", "--task", "1.1")

		if *steps != 1 {
			t.Errorf("the command ran %d proof step(s), want one", *steps)
		}
		if _, err := os.Stat(sentinel); err != nil {
			t.Errorf("the command did not run the environment probe: %v", err)
		}
		if n := gitCallCount(t, gitCalls); n == 0 {
			t.Error("the wrapper saw no git call of the command")
		} else {
			t.Logf("git calls of the command that was not refused: %d", n)
		}
		if reflect.DeepEqual(waldenFiles(t, root), before) {
			t.Error("the command changed no file under .walden")
		}
	})
}

// observation is what a command leaves: its exit status, what it printed and
// the ledger of the feature, with times and durations masked.
type observation struct {
	code           int
	stdout, stderr string
	ledger         string
}

var (
	maskedTime     = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})`)
	maskedDuration = regexp.MustCompile(`"([a-z_]*(duration|elapsed)_ms)":\s*\d+`)
)

func masked(text string) string {
	text = maskedTime.ReplaceAllString(text, "<time>")
	return maskedDuration.ReplaceAllString(text, `"$1": 0`)
}

// observe runs a command with --json from the given chain: an empty value is
// no chain, as for a command started by a person.
func observe(t *testing.T, root, chain string, args ...string) observation {
	t.Helper()
	t.Setenv(proofchain.EnvVar, chain)
	var stdout, stderr bytes.Buffer
	code := Run(append(append([]string{}, args...), "--json"), &stdout, &stderr)
	return observation{
		code:   code,
		stdout: masked(stdout.String()),
		stderr: masked(stderr.String()),
		ledger: masked(string(readLedger(t, root))),
	}
}

func TestNestedCommandRunsAsOutsideAChain(t *testing.T) {
	outsideAChain(t)
	// Tasks 1.1 and 1.2 of markers are completed and verified.
	root := setupCompletedMarkers(t)
	passingRunner(t)
	elsewhere := t.TempDir()

	ownProof := proofchain.Chain{{Root: root, Feature: verifyTaskFeature, Task: "1.1"}}
	cases := []struct {
		name  string
		above proofchain.Chain
		args  []string
		runs  bool // the command is expected to exit 0
	}{
		{"verify --task on another task of the feature",
			proofchain.Chain{{Root: root, Feature: verifyTaskFeature, Task: "1.2"}}, []string{"verify", "markers", "--task", "1.1"}, true},
		{"verify on another feature of the root",
			proofchain.Chain{{Root: root, Feature: "billing", Task: "1.1"}}, []string{"verify", "markers", "--all"}, true},
		{"verify --check on another feature of the root",
			proofchain.Chain{{Root: root, Feature: "billing", Task: "1.1"}}, []string{"verify", "markers", "--all", "--check"}, true},
		{"verify under the same names in another root",
			proofchain.Chain{{Root: elsewhere, Feature: verifyTaskFeature, Task: "1.1"}}, []string{"verify", "markers", "--all"}, true},
		{"verify three commands deep",
			proofchain.Chain{{Root: elsewhere, Feature: "outer", Task: "2"}, {Root: root, Feature: "billing", Task: "1.1"}}, []string{"verify", "markers", "--all"}, true},
		{"status inside a proof of the feature", ownProof, []string{"status", "markers"}, true},
		{"validate inside a proof of the feature", ownProof, []string{"validate", "markers"}, true},
		{"release check inside a proof of the feature", ownProof, []string{"release", "check", "markers"}, false},
		{"evidence status inside a proof of the feature", ownProof, []string{"evidence", "status", "markers"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The oracle is the same command started from no chain.
			outside := observe(t, root, "", tc.args...)
			inside := observe(t, root, tc.above.Encode(), tc.args...)

			if tc.runs && outside.code != 0 {
				t.Fatalf("outside a chain the command exits %d: %s%s", outside.code, outside.stdout, outside.stderr)
			}
			if inside.code != outside.code {
				t.Errorf("exit %d inside the chain, %d outside: %s%s", inside.code, outside.code, inside.stdout, inside.stderr)
			}
			if inside.stdout != outside.stdout {
				t.Errorf("the result differs.\ninside:  %s\noutside: %s", inside.stdout, outside.stdout)
			}
			if inside.stderr != outside.stderr {
				t.Errorf("standard error differs.\ninside:  %s\noutside: %s", inside.stderr, outside.stderr)
			}
			if inside.ledger != outside.ledger {
				t.Errorf("the ledger differs.\ninside:  %s\noutside: %s", inside.ledger, outside.ledger)
			}
		})
	}
}
