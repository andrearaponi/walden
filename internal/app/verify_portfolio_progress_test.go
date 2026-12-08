package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/andrearaponi/walden/internal/shell"
)

func TestVerifyPortfolioProgress(t *testing.T) {
	outsideAChain(t)
	// Four features. Every step of alpha declares a timeout of 10 ms. beta
	// holds a verified task before a stale one, delta has nothing to prove,
	// and alpha and gamma hold two stale tasks each.
	root := chdirContract(t)
	timed := ownCommands("alpha", releasableTasks)
	for _, id := range []string{"1.1", "1.2"} {
		command := `command: ["sh", "-c", "true", "alpha ` + id + `"]`
		timed = strings.Replace(timed, command, command+"\n        timeout: 10ms", 1)
	}
	writeRawFeatureFile(t, root, "alpha", "requirements.md", releasableRequirements)
	writeRawFeatureFile(t, root, "alpha", "design.md", releasableDesign)
	writeRawFeatureFile(t, root, "alpha", "tasks.md", timed)
	for _, phase := range []string{"requirements", "design", "tasks"} {
		integrityMustCLI(t, "review", "open", "alpha", "--phase", phase)
		integrityMustCLI(t, "review", "approve", "alpha", "--phase", phase)
	}
	for _, name := range []string{"beta", "delta", "gamma"} {
		addOwnCommandsFeature(t, root, name)
	}
	gitify(t, root)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		completeReleasableFeature(t, name)
	}
	staleTree(t, root)
	passingRunner(t)
	integrityMustCLI(t, "verify", "beta", "--task", "1.1")
	completeReleasableFeature(t, "delta")

	// The proof double sees what was printed before its command: Run prints
	// to the buffer the double reads.
	var stdout, stderr bytes.Buffer
	var seen []string
	calls := 0
	late := filepath.Join(root, "late")
	failing := true
	previous := commandRunner
	t.Cleanup(func() { commandRunner = previous })
	commandRunner = integrityRunnerFunc(func(ctx context.Context, _ string, _ ...string) (shell.Response, error) {
		calls++
		lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
		seen = append(seen, lines[len(lines)-1])
		if !failing {
			return shell.Response{Stdout: "ok"}, nil
		}
		switch calls {
		case 1: // the first proof of alpha outlives its timeout
			<-ctx.Done()
			return shell.Response{}, nil
		case 2: // the second exits with an unexpected code
			return shell.Response{ExitCode: 7, Stderr: "boom"}, nil
		case 4: // the first proof of gamma changes the tree
			if err := os.WriteFile(late, []byte("changed by a proof"), 0o644); err != nil {
				t.Errorf("change the tree: %v", err)
			}
		}
		return shell.Response{Stdout: "ok"}, nil
	})

	code := Run([]string{"verify", "--check"}, &stdout, &stderr)
	if code != 1 || calls != 4 {
		t.Fatalf("verify --check exited %d after %d steps, want 1 after four:\n%s%s", code, calls, stdout.String(), stderr.String())
	}
	// Two lines frame each proof, and the cause of a rejected execution
	// follows its line. The feature has its position among the features of
	// the run: delta, which has nothing to prove, takes the third. The task
	// has its position among the tasks selected in its feature: the verified
	// task of beta takes none. No line follows the proof that changed the
	// tree: the run starts no further proof.
	progress := []string{
		`verifying alpha \(1/4\) task 1\.1 \(1/2\): starting proof`,
		`  alpha task 1\.1: execution rejected, assertion=failed, integrity=pure, elapsed=\d+ ms`,
		`    .*exceeded timeout 10ms.*`,
		`verifying alpha \(1/4\) task 1\.2 \(2/2\): starting proof`,
		`  alpha task 1\.2: execution rejected, assertion=failed, integrity=pure, elapsed=\d+ ms`,
		`    .*exited with code 7.*`,
		`verifying beta \(2/4\) task 1\.2 \(1/1\): starting proof`,
		`  beta task 1\.2: execution accepted, assertion=passed, integrity=pure, elapsed=\d+ ms`,
		`verifying gamma \(4/4\) task 1\.1 \(1/2\): starting proof`,
		`  gamma task 1\.1: execution rejected, assertion=passed, integrity=mutated, elapsed=\d+ ms`,
		`    verification policy: working tree changed while task 1\.1 proof ran: modified paths: late`,
	}
	// A run that fails prints its progress on standard output and nothing
	// else there: the result is on standard error.
	printed := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
	if len(printed) != len(progress) {
		t.Fatalf("standard output holds %d line(s), want the %d of the progress:\n%s", len(printed), len(progress), stdout.String())
	}
	for i, pattern := range progress {
		if !regexp.MustCompile(`^` + pattern + `$`).MatchString(printed[i]) {
			t.Errorf("line %d of standard output is\n  %s\nwant\n  %s", i+1, printed[i], pattern)
		}
	}
	// The line of a proof that starts is printed before its first command.
	if want := []string{
		"verifying alpha (1/4) task 1.1 (1/2): starting proof",
		"verifying alpha (1/4) task 1.2 (2/2): starting proof",
		"verifying beta (2/4) task 1.2 (1/1): starting proof",
		"verifying gamma (4/4) task 1.1 (1/2): starting proof",
	}; !reflect.DeepEqual(seen, want) {
		t.Errorf("at each command the last line printed was\n  %s\nwant\n  %s", strings.Join(seen, "\n  "), strings.Join(want, "\n  "))
	}
	requireHolds(t, "standard error", stderr.String(),
		"Summary: verification failed for the portfolio of 4 feature(s): 1 proven, 2 failed, 0 blocked, 0 not run, 1 with nothing to verify; tasks: 1 re-proven, 3 failed, 3 skipped as verified"+checkSuffix+"\n",
		"  not run: 1.2\n",
	)

	// A run that passes prints its result on standard output, after its
	// progress.
	if err := os.Remove(late); err != nil {
		t.Fatalf("restore the tree: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	calls, seen, failing = 0, nil, false
	if code := Run([]string{"verify", "--check"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 || calls != 5 {
		t.Fatalf("verify --check exited %d after %d steps, want 0 after five:\n%s%s", code, calls, stdout.String(), stderr.String())
	}
	requireInOrder(t, "standard output", stdout.String(),
		"verifying alpha (1/4) task 1.1 (1/2): starting proof\n",
		"  alpha task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=",
		"verifying alpha (1/4) task 1.2 (2/2): starting proof\n",
		"  alpha task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=",
		"verifying beta (2/4) task 1.2 (1/1): starting proof\n",
		"  beta task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=",
		"verifying gamma (4/4) task 1.1 (1/2): starting proof\n",
		"  gamma task 1.1: execution accepted, assertion=passed, integrity=pure, elapsed=",
		"verifying gamma (4/4) task 1.2 (2/2): starting proof\n",
		"  gamma task 1.2: execution accepted, assertion=passed, integrity=pure, elapsed=",
		"Summary: verification passed for the portfolio of 4 feature(s): 3 proven, 0 failed, 0 blocked, 0 not run, 1 with nothing to verify; tasks: 5 re-proven, 0 failed, 3 skipped as verified"+checkSuffix+"\n",
	)
	if strings.Contains(stdout.String(), "delta task") || strings.Contains(stdout.String(), "beta task 1.1") {
		t.Errorf("a task that was not proven has a progress line:\n%s", stdout.String())
	}

	// With --json no line is printed: standard output is one envelope.
	calls = 0
	oneEnvelope(t, 0, "verify", "--check")
	if calls != 5 {
		t.Errorf("with --json %d steps ran, want five", calls)
	}
}
