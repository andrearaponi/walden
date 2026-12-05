//go:build unix

package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden/internal/evidence"
	"github.com/andrearaponi/walden/internal/output"
	"github.com/andrearaponi/walden/internal/proofchain"
)

// stopScript is the first step of every level of a nest, and the probe of a
// test that needs one:
//
//	sh stop.sh <directory> <walden> <level> <leaf> [<root of the next level>]
//
// It leaves the chain it was handed. With a next root it becomes the Walden
// command that verifies that root. Without one it is the leaf: it appends a
// line to a file every 50 ms and ends by itself, after 30 s at the latest,
// so a test that fails leaves nothing running for long.
//
// A nest is finite by construction: each level names the next root in its
// plan, and the last names none.
const stopScript = `#!/bin/sh
out="$1"
walden="$2"
level="$3"
leaf="$4"
next="${5:-}"
printf '%s\n' "${WALDEN_PROOF_CHAIN:-}" > "$out/chain.$level"
if [ -n "$next" ]; then
    cd "$next" && exec "$walden" verify ledger-demo --all
fi
beats=600
case "$leaf" in
    ignore) trap '' TERM ;;
    file) trap 'echo asked > "$out/asked"; exit 0' TERM ;;
    short) beats=30 ;;
esac
i=0
while [ "$i" -lt "$beats" ]; do echo x >> "$out/beat"; sleep 0.05; i=$((i + 1)); done
echo done > "$out/done"
`

// What the leaf of a nest does when it is asked to stop.
const (
	leafBeats      = "beat"   // ends at SIGTERM, as a process does by default
	leafIgnores    = "ignore" // ignores SIGTERM
	leafLeavesFile = "file"   // leaves a file at SIGTERM and exits
	leafEnds       = "short"  // ends by itself after a second and a half
)

// stopNest is a nest of Walden commands, one repository for each level, and
// the directory where the script leaves what it saw.
type stopNest struct {
	binary, out, script string
	roots               []string
}

// newStopNest makes levels repositories, each with three completed tasks.
// The proof of the first verifies the next repository, and in the last
// repository it is the leaf; the proofs of the second and of the third leave
// a file each. The step of the outermost level declares the given timeout,
// when there is one.
func newStopNest(t *testing.T, binary string, levels int, leaf, outerTimeout string) stopNest {
	t.Helper()
	nest := stopNest{binary: binary, out: t.TempDir()}
	writeFile(t, nest.out, "stop.sh", stopScript)
	nest.script = filepath.Join(nest.out, "stop.sh")
	for level := 0; level < levels; level++ {
		nest.roots = append(nest.roots, fixtureRepo(t))
	}
	for level, root := range nest.roots {
		first := proofLeaf{done: true, argv: nest.step(strconv.Itoa(level), leaf)}
		if level+1 < levels {
			first.argv = append(first.argv, nest.roots[level+1])
		}
		if level == 0 {
			first.timeout = outerTimeout
		}
		writeProofPlan(t, binary, root, "ledger-demo", first, nest.laterProof(level, 2), nest.laterProof(level, 3))
	}
	return nest
}

// step is the argument vector of the script as the leaf of the given kind.
func (n stopNest) step(level, leaf string) []string {
	return []string{"sh", n.script, n.out, n.binary, level, leaf}
}

// laterProof is the proof of a task that comes after the first of its
// level: it leaves a file, outside the repository, when it runs.
func (n stopNest) laterProof(level, task int) proofLeaf {
	file := filepath.Join(n.out, "later."+strconv.Itoa(level)+"."+strconv.Itoa(task))
	return proofLeaf{done: true, argv: []string{"sh", "-c", `echo ran > "$1"`, "sh", file}}
}

// laterProofs lists the proofs after the first that ran at a level.
func (n stopNest) laterProofs(t *testing.T, level int) []string {
	t.Helper()
	ran, err := filepath.Glob(filepath.Join(n.out, "later."+strconv.Itoa(level)+".*"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range ran {
		ran[i] = filepath.Base(ran[i])
	}
	return ran
}

func (n stopNest) exists(name string) bool {
	_, err := os.Stat(filepath.Join(n.out, name))
	return err == nil
}

func (n stopNest) beats() int64 {
	info, err := os.Stat(filepath.Join(n.out, "beat"))
	if err != nil {
		return 0
	}
	return info.Size()
}

// requireNotBeating reads the size of the file of the leaf twice, 300 ms
// apart: the processes of a nested group are not children of the test, and
// this is how it sees that they have ended.
func (n stopNest) requireNotBeating(t *testing.T) {
	t.Helper()
	first := n.beats()
	time.Sleep(300 * time.Millisecond)
	second := n.beats()
	if first == 0 {
		t.Error("the innermost step left no beat: it had not started")
	}
	if second != first {
		t.Errorf("the innermost step is still running: %d then %d bytes", first, second)
	}
}

// chainLengths reads the chain each level was handed and returns their
// lengths, after checking that the last entry of each is its own proof.
func (n stopNest) chainLengths(t *testing.T) []int {
	t.Helper()
	var lengths []int
	for level, root := range n.roots {
		data, err := os.ReadFile(filepath.Join(n.out, "chain."+strconv.Itoa(level)))
		if err != nil {
			t.Fatal(err)
		}
		chain, err := proofchain.Parse(strings.TrimSpace(string(data)))
		if err != nil || len(chain) == 0 {
			t.Fatalf("level %d was handed %q: %v", level, data, err)
		}
		lengths = append(lengths, len(chain))
		want := proofchain.Entry{Root: proofchain.Root(root), Feature: "ledger-demo", Task: "1.1"}
		if last := chain[len(chain)-1]; last != want {
			t.Errorf("level %d: the last entry is %+v, want %+v", level, last, want)
		}
	}
	return lengths
}

func ledgerOf(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(evidence.DocumentPath(root, "ledger-demo"))
	if err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	return data
}

// fromFiveAbove is the environment of a command that starts under five
// proofs of another root. Three nested commands then have grace periods of
// 1.5 s, 1 s and 0.5 s. The chain is the control: nothing else sets the
// grace period of a binary.
func fromFiveAbove() []string {
	var above proofchain.Chain
	for i := 1; i <= 5; i++ {
		above = above.Push(proofchain.Entry{Root: "/elsewhere", Feature: "other", Task: strconv.Itoa(i)})
	}
	return append(os.Environ(), proofchain.EnvVar+"="+above.Encode())
}

// ended is how a command ended.
type ended struct {
	stdout, stderr string
	// signal is the signal the command died by, or zero when it exited.
	signal syscall.Signal
	code   int
	// held is the time from the signal, or from the start, to the end.
	held time.Duration
}

func finish(t *testing.T, command *exec.Cmd, stdout, stderr *bytes.Buffer, since time.Time) ended {
	t.Helper()
	err := command.Wait()
	end := ended{stdout: stdout.String(), stderr: stderr.String(), held: time.Since(since)}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		status, _ := exit.Sys().(syscall.WaitStatus)
		if status.Signaled() {
			end.signal = status.Signal()
		}
		end.code = exit.ExitCode()
	default:
		t.Fatalf("the command could not be waited for: %v", err)
	}
	return end
}

// start starts a command of the nest with the signal at its default action.
// A process ignores SIGINT when it runs as a background job of a script, and
// SIGHUP under nohup, and a command it starts would then ignore it too: while
// a channel is notified the signal is caught here, and a caught signal goes
// back to its default in the process this one starts.
//
// The signal is ignored again with signal.Ignore, not with signal.Stop: Stop
// puts the inherited action back, but from then on signal.Ignored reports
// that the signal is not ignored, here and in the commands this process runs
// in itself.
func start(t *testing.T, command *exec.Cmd, sig syscall.Signal) (*bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if sig != 0 && signal.Ignored(sig) {
		signal.Notify(make(chan os.Signal, 1), sig)
		defer signal.Ignore(sig)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill() })
	return &stdout, &stderr
}

// interrupt starts the command, waits for the leaf to beat, sends the signal
// to the command alone and returns how it ended.
func (n stopNest) interrupt(t *testing.T, command *exec.Cmd, sig syscall.Signal) ended {
	t.Helper()
	stdout, stderr := start(t, command, sig)
	deadline := time.Now().Add(30 * time.Second)
	for n.beats() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("the leaf never started\nstdout=%s\nstderr=%s", stdout.String(), stderr.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	sent := time.Now()
	if err := command.Process.Signal(sig); err != nil {
		t.Fatal(err)
	}
	return finish(t, command, stdout, stderr, sent)
}

// requireDeathBy fails unless the command died by the signal without
// printing a result, within the bound of a stop.
func requireDeathBy(t *testing.T, end ended, sig syscall.Signal) {
	t.Helper()
	if end.signal != sig {
		t.Errorf("the command ended with signal %v and exit status %d, want a death by %v\nstderr=%s", end.signal, end.code, sig, end.stderr)
	}
	if end.stdout != "" {
		t.Errorf("the command printed a result: %s", end.stdout)
	}
	if end.held > 10*time.Second {
		t.Errorf("the stop held the command %s, more than ten seconds", end.held)
	}
}

func TestStopSignalThroughNestedCommands(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	for _, tc := range []struct {
		name string
		sig  syscall.Signal
		leaf string
	}{
		{"SIGINT", syscall.SIGINT, leafBeats},
		{"SIGTERM", syscall.SIGTERM, leafBeats},
		{"SIGHUP", syscall.SIGHUP, leafBeats},
		{"SIGTERM, with a leaf that ignores SIGTERM", syscall.SIGTERM, leafIgnores},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nest := newStopNest(t, binary, 3, tc.leaf, "")
			var ledgers [][]byte
			for _, root := range nest.roots {
				ledgers = append(ledgers, ledgerOf(t, root))
			}
			command := exec.Command(binary, "verify", "ledger-demo", "--all")
			command.Dir, command.Env = nest.roots[0], fromFiveAbove()

			end := nest.interrupt(t, command, tc.sig)

			requireDeathBy(t, end, tc.sig)
			nest.requireNotBeating(t)
			if got := nest.chainLengths(t); !reflect.DeepEqual(got, []int{6, 7, 8}) {
				t.Errorf("the three levels were handed chains of %v entries, want [6 7 8]", got)
			}
			for level, root := range nest.roots {
				if ran := nest.laterProofs(t, level); len(ran) != 0 {
					t.Errorf("level %d started a proof after the stop: %v", level, ran)
				}
				if !bytes.Equal(ledgerOf(t, root), ledgers[level]) {
					t.Errorf("level %d: the interrupted run changed the ledger", level)
				}
			}
			t.Logf("stopped %s after the signal", end.held.Round(time.Millisecond))
		})
	}
}

func TestStopSignalForEachCommand(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	// single is one repository whose plan a case writes.
	single := func(t *testing.T) stopNest {
		t.Helper()
		nest := stopNest{binary: binary, out: t.TempDir(), roots: []string{fixtureRepo(t)}}
		writeFile(t, nest.out, "stop.sh", stopScript)
		nest.script = filepath.Join(nest.out, "stop.sh")
		return nest
	}
	run := func(nest stopNest, args ...string) *exec.Cmd {
		command := exec.Command(binary, args...)
		command.Dir = nest.roots[0]
		return command
	}
	second := func(nest stopNest) proofLeaf { return nest.laterProof(0, 2) }

	t.Run("task complete, with a step that leaves a file at SIGTERM", func(t *testing.T) {
		nest := single(t)
		writeProofPlan(t, binary, nest.roots[0], "ledger-demo",
			proofLeaf{done: true, argv: markerA},
			proofLeaf{argv: nest.step("0", leafLeavesFile)})
		ledger := ledgerOf(t, nest.roots[0])

		// Whatever stop signal reaches Walden, the step is asked with SIGTERM.
		end := nest.interrupt(t, run(nest, "task", "complete", "ledger-demo", "1.2", "--json"), syscall.SIGINT)

		requireDeathBy(t, end, syscall.SIGINT)
		nest.requireNotBeating(t)
		if !nest.exists("asked") {
			t.Error("the step was not asked to stop before it was killed")
		}
		if box := planBox(t, nest.roots[0], "ledger-demo", "1.2"); box != " " {
			t.Errorf("the interrupted task has the box [%s]", box)
		}
		if !bytes.Equal(ledgerOf(t, nest.roots[0]), ledger) {
			t.Error("the interrupted task changed the ledger")
		}
	})

	t.Run("task complete-all, in its second task", func(t *testing.T) {
		nest := single(t)
		writeProofPlan(t, binary, nest.roots[0], "ledger-demo",
			proofLeaf{argv: markerB},
			proofLeaf{argv: nest.step("0", leafBeats)})
		before := recordOf(t, nest.roots[0], "ledger-demo", "1.2")

		end := nest.interrupt(t, run(nest, "task", "complete-all", "ledger-demo", "--json"), syscall.SIGHUP)

		requireDeathBy(t, end, syscall.SIGHUP)
		nest.requireNotBeating(t)
		// The task completed before the stop is kept: its box, and the
		// record of the proof this run executed.
		if box := planBox(t, nest.roots[0], "ledger-demo", "1.1"); box != "x" {
			t.Errorf("the task completed before the stop has the box [%s]", box)
		}
		kept := recordOf(t, nest.roots[0], "ledger-demo", "1.1")
		if kept.Result != evidence.ResultPassed || len(kept.Steps) != 1 || !reflect.DeepEqual(kept.Steps[0].Command, markerB) {
			t.Errorf("the record of the task completed before the stop is not the one of this run: %+v", kept)
		}
		// The task the stop arrived in: no box, and the record it had.
		if box := planBox(t, nest.roots[0], "ledger-demo", "1.2"); box != " " {
			t.Errorf("the interrupted task has the box [%s]", box)
		}
		if after := recordOf(t, nest.roots[0], "ledger-demo", "1.2"); !reflect.DeepEqual(after, before) {
			t.Error("the interrupted task changed its record")
		}
	})

	t.Run("verify", func(t *testing.T) {
		nest := single(t)
		writeProofPlan(t, binary, nest.roots[0], "ledger-demo",
			proofLeaf{done: true, argv: nest.step("0", leafBeats)}, second(nest))
		ledger := ledgerOf(t, nest.roots[0])

		end := nest.interrupt(t, run(nest, "verify", "ledger-demo", "--all", "--json"), syscall.SIGTERM)

		requireDeathBy(t, end, syscall.SIGTERM)
		nest.requireNotBeating(t)
		if ran := nest.laterProofs(t, 0); len(ran) != 0 {
			t.Errorf("a proof started after the stop: %v", ran)
		}
		if !bytes.Equal(ledgerOf(t, nest.roots[0]), ledger) {
			t.Error("the interrupted run changed the ledger")
		}
	})

	t.Run("adopt --apply", func(t *testing.T) {
		nest := single(t)
		writeProofPlan(t, binary, nest.roots[0], "ledger-demo",
			proofLeaf{done: true, argv: nest.step("0", leafBeats)}, second(nest))
		ledger := ledgerOf(t, nest.roots[0])

		end := nest.interrupt(t, run(nest, "adopt", "--apply", "--json"), syscall.SIGINT)

		requireDeathBy(t, end, syscall.SIGINT)
		nest.requireNotBeating(t)
		if ran := nest.laterProofs(t, 0); len(ran) != 0 {
			t.Errorf("a proof started after the stop: %v", ran)
		}
		if !bytes.Equal(ledgerOf(t, nest.roots[0]), ledger) {
			t.Error("the interrupted adoption changed the ledger")
		}
	})

	t.Run("evidence status, with a probe that beats", func(t *testing.T) {
		nest := single(t)
		declared, err := json.Marshal(nest.step("probe", leafBeats))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, nest.roots[0], ".walden/environment.md", "# Probes\n- beating: "+string(declared)+"\n")

		end := nest.interrupt(t, run(nest, "evidence", "status", "ledger-demo", "--json"), syscall.SIGHUP)

		requireDeathBy(t, end, syscall.SIGHUP)
		nest.requireNotBeating(t)
	})
}

func TestTimeoutThroughNestedCommands(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	for _, tc := range []struct {
		name   string
		levels int
		leaf   string
	}{
		{"two commands", 2, leafBeats},
		{"three commands", 3, leafBeats},
		{"three commands, with a leaf that ignores SIGTERM", 3, leafIgnores},
		{"one command, with a leaf that leaves a file at SIGTERM", 1, leafLeavesFile},
		{"three commands, with a leaf that leaves a file at SIGTERM", 3, leafLeavesFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The step of the outermost level exceeds one second.
			nest := newStopNest(t, binary, tc.levels, tc.leaf, "1s")
			command := exec.Command(binary, "verify", "ledger-demo", "--all", "--json")
			command.Dir, command.Env = nest.roots[0], fromFiveAbove()

			started := time.Now()
			stdout, stderr := start(t, command, 0)
			end := finish(t, command, stdout, stderr, started)

			if end.signal != 0 || end.code != 1 {
				t.Fatalf("the command ended with signal %v and exit status %d, want exit status 1\nstdout=%s\nstderr=%s", end.signal, end.code, end.stdout, end.stderr)
			}
			// Nothing of any level is running once the command has returned.
			nest.requireNotBeating(t)
			if tc.leaf == leafLeavesFile && !nest.exists("asked") {
				t.Error("the innermost step was not asked to stop before it was killed")
			}
			// One second of timeout, then at most ten of stop.
			if end.held > 11*time.Second {
				t.Errorf("the command returned after %s, more than ten seconds after its timeout of one", end.held)
			}

			// The failure names the timeout, as today, and a failure is not
			// a stop: the other two proofs of the outermost plan run.
			var envelope output.Envelope
			if err := json.Unmarshal([]byte(end.stdout), &envelope); err != nil {
				t.Fatalf("the command printed no result: %v\n%s", err, end.stdout)
			}
			first := outcomeOf(t, envelope.Result, "1.1")
			if first.Passed == nil || *first.Passed || !strings.Contains(first.Failure, "exceeded timeout 1s") {
				t.Errorf("the failure of the step that timed out is %q, want it to name the timeout", first.Failure)
			}
			for _, id := range []string{"1.2", "1.3"} {
				if later := outcomeOf(t, envelope.Result, id); later.Passed == nil || !*later.Passed {
					t.Errorf("after the timeout the proof of task %s did not run and pass: %+v", id, later)
				}
			}
			if ran := nest.laterProofs(t, 0); !reflect.DeepEqual(ran, []string{"later.0.2", "later.0.3"}) {
				t.Errorf("after the timeout the outermost plan ran %v, want its other two proofs", ran)
			}
			// The commands under it were stopped, and a stop is not a
			// failure: none of them started another proof.
			for level := 1; level < tc.levels; level++ {
				if ran := nest.laterProofs(t, level); len(ran) != 0 {
					t.Errorf("level %d started a proof after it was stopped: %v", level, ran)
				}
			}
			t.Logf("returned after %s", end.held.Round(time.Millisecond))
		})
	}
}

func TestIgnoredSignalStaysIgnored(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)
	// ignoring starts the binary with a signal ignored, as nohup does for
	// SIGHUP and a shell for the SIGINT of its background jobs.
	ignoring := func(name string, nest stopNest, args ...string) *exec.Cmd {
		command := exec.Command("sh", append([]string{"-c", `trap "" ` + name + `; exec "$@"`, "sh", binary}, args...)...)
		command.Dir = nest.roots[0]
		return command
	}

	for _, tc := range []struct {
		name string
		sig  syscall.Signal
	}{{"HUP", syscall.SIGHUP}, {"INT", syscall.SIGINT}} {
		t.Run("a run started with SIG"+tc.name+" ignored finishes after SIG"+tc.name, func(t *testing.T) {
			nest := newStopNest(t, binary, 1, leafEnds, "")
			ledger := ledgerOf(t, nest.roots[0])

			end := nest.interrupt(t, ignoring(tc.name, nest, "verify", "ledger-demo", "--all"), tc.sig)

			// The run finishes as it does without the signal: both proofs
			// to their end, the result printed, the ledger written, exit 0.
			if end.signal != 0 || end.code != 0 {
				t.Fatalf("the command ended with signal %v and exit status %d, want exit status 0\nstdout=%s\nstderr=%s", end.signal, end.code, end.stdout, end.stderr)
			}
			if ran := nest.laterProofs(t, 0); !nest.exists("done") || len(ran) != 2 {
				t.Errorf("the proofs did not run to their end: the leaf ended %v, later proofs %v", nest.exists("done"), ran)
			}
			if !strings.Contains(end.stdout, "verification passed for ledger-demo") {
				t.Errorf("the command did not print its result: %s", end.stdout)
			}
			if bytes.Equal(ledgerOf(t, nest.roots[0]), ledger) {
				t.Error("the run did not write its ledger")
			}
		})
	}

	// The Go runtime keeps an inherited ignore only for the two signals
	// above: a run started with SIGTERM ignored ends at SIGTERM, as it did
	// before, and now stops its step first.
	t.Run("a run started with SIGTERM ignored ends by SIGTERM, its step stopped first", func(t *testing.T) {
		nest := newStopNest(t, binary, 1, leafBeats, "")
		ledger := ledgerOf(t, nest.roots[0])

		end := nest.interrupt(t, ignoring("TERM", nest, "verify", "ledger-demo", "--all"), syscall.SIGTERM)

		requireDeathBy(t, end, syscall.SIGTERM)
		nest.requireNotBeating(t)
		if !bytes.Equal(ledgerOf(t, nest.roots[0]), ledger) {
			t.Error("the interrupted run changed the ledger")
		}
	})
}
