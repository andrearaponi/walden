//go:build unix

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// armedStep is a step that leaves its line and, while the file armed exists
// in the directory of the nest, becomes the leaf that beats. Without the file
// it is pure and ends at once, so that its task can be proven before the run
// that is interrupted and after it: the step, and so the proof, is the same.
func (n stopNest) armedStep(line string) []string {
	return []string{"sh", "-c", `echo "$4" >> "$2/log"; if [ -e "$2/armed" ]; then exec sh "$1" "$2" "$3" 0 ` + leafBeats + `; fi`,
		"sh", n.script, n.out, n.binary, line}
}

// stopPortfolio is a stale portfolio of three features around one nest: the
// first proof of the second feature is the leaf that beats.
func stopPortfolio(t *testing.T, binary string) (stopNest, string) {
	t.Helper()
	nest := stopNest{binary: binary, out: t.TempDir()}
	writeFile(t, nest.out, "stop.sh", stopScript)
	nest.script = filepath.Join(nest.out, "stop.sh")
	root := stalePortfolio(t, binary, nest.out, map[string][]proofLeaf{
		"ledger-demo": {{done: true, argv: nest.armedStep("ledger-demo-1")}, {done: true, argv: lineStep(nest.out, "ledger-demo-2")}},
	})
	writeFile(t, nest.out, "armed", "")
	return nest, root
}

func TestPortfolioStopSignal(t *testing.T) {
	outsideAChain(t)
	binary := diagnosticsNativeCLI(t)

	// stopped reads what an interrupted run leaves: no process of the step
	// it was interrupted in, no later proof, the ledger of the feature it had
	// finished refreshed and the other two as they were.
	stopped := func(t *testing.T, nest stopNest, root string, before map[string]string) {
		t.Helper()
		nest.requireNotBeating(t)
		if got, want := logLines(t, nest.out), []string{"aaa-1", "aaa-2", "ledger-demo-1"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the proofs ran as %v, want %v", got, want)
		}
		after := ledgersOf(t, root)
		if after["aaa"] == before["aaa"] {
			t.Errorf("the ledger of the feature the run had finished was not saved")
		}
		for _, id := range []string{"1.1", "1.2"} {
			if record := recordOf(t, root, "aaa", id); record.Result != "passed" {
				t.Errorf("the record of task %s of aaa reads %s", id, record.Result)
			}
		}
		for _, name := range []string{"ledger-demo", "zzz"} {
			if after[name] != before[name] {
				t.Errorf("the interrupted run changed the ledger of %s", name)
			}
		}
	}

	t.Run("with --json", func(t *testing.T) {
		nest, root := stopPortfolio(t, binary)
		before := ledgersOf(t, root)
		command := exec.Command(binary, "verify", "--json")
		command.Dir = root

		end := nest.interrupt(t, command, syscall.SIGTERM)

		// Walden ends by the signal, without a result.
		requireDeathBy(t, end, syscall.SIGTERM)
		stopped(t, nest, root, before)

		// The next run skips the tasks of the first feature as verified and
		// proves the rest.
		if err := os.Remove(filepath.Join(nest.out, "armed")); err != nil {
			t.Fatalf("disarm the step: %v", err)
		}
		forgetLines(t, nest.out)
		next := diagnosticsNativeJSON(t, binary, root, 0, "verify")
		requireOutcomes(t, next, "aaa=nothing-to-verify", "ledger-demo=proven", "zzz=proven")
		if aaa := portfolioFeature(t, next, "aaa"); aaa.Skipped != 2 {
			t.Errorf("the next run skipped %d task(s) of aaa, want two", aaa.Skipped)
		}
		if got, want := logLines(t, nest.out), []string{"ledger-demo-1", "ledger-demo-2", "zzz-1", "zzz-2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("the next run proved %v, want %v", got, want)
		}
	})

	t.Run("in text mode", func(t *testing.T) {
		nest, root := stopPortfolio(t, binary)
		before := ledgersOf(t, root)
		command := exec.Command(binary, "verify")
		command.Dir = root

		end := nest.interrupt(t, command, syscall.SIGTERM)

		// The run has printed its progress up to the proof it was
		// interrupted in, and no result.
		if end.signal != syscall.SIGTERM {
			t.Errorf("the command ended with signal %v and exit status %d, want a death by %v\nstderr=%s", end.signal, end.code, syscall.SIGTERM, end.stderr)
		}
		if progress := "verifying ledger-demo (2/3) task 1.1 (1/2): starting proof\n"; !strings.HasSuffix(end.stdout, progress) {
			t.Errorf("standard output does not end with the start of the interrupted proof:\n%s", end.stdout)
		}
		for _, heading := range []string{"Summary:", "Verification:"} {
			if strings.Contains(end.stdout+end.stderr, heading) {
				t.Errorf("the interrupted run printed a result:\nstdout=%s\nstderr=%s", end.stdout, end.stderr)
			}
		}
		stopped(t, nest, root, before)
	})
}
