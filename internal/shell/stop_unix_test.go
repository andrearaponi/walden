//go:build unix

package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// beatLoop is a step that appends a line every 50 ms to the file named by
// its first argument. It ends by itself after 30 s, so a test that fails
// leaves nothing running for long.
const beatLoop = `i=0; while [ "$i" -lt 600 ]; do echo x >> "$1"; sleep 0.05; i=$((i + 1)); done`

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// requireNotBeating fails when the file is still growing, or never grew.
func requireNotBeating(t *testing.T, path string) {
	t.Helper()
	first := fileSize(t, path)
	time.Sleep(300 * time.Millisecond)
	second := fileSize(t, path)
	if first == 0 {
		t.Fatal("the step left no beat: it never ran")
	}
	if second != first {
		t.Errorf("the step is still running after Run returned: %d then %d bytes", first, second)
	}
}

func TestStopAsksBeforeKilling(t *testing.T) {
	// A grace period of three seconds and a bound of two: a step that ends
	// when it is asked does not hold the command for the grace period.
	const timeout, grace, bound = 300 * time.Millisecond, 3 * time.Second, 2 * time.Second
	asked := filepath.Join(t.TempDir(), "asked")
	ctx, cancel := context.WithTimeout(WithStopGrace(context.Background(), grace), timeout)
	defer cancel()

	started := time.Now()
	response, _ := NewExecRunner().Run(ctx, "sh", "-c", `trap 'echo asked > "$1"; echo leaving; exit 0' TERM; sleep 30 & wait`, "sh", asked)
	elapsed := time.Since(started)

	if _, err := os.Stat(asked); err != nil {
		t.Fatalf("the step was not asked to stop before it was killed: %v", err)
	}
	if elapsed >= bound {
		t.Errorf("a step that ends at SIGTERM held the command %s, with a grace period of %s", elapsed, grace)
	}
	if elapsed < timeout {
		t.Errorf("the command returned after %s, before its timeout of %s", elapsed, timeout)
	}
	// What the step prints after SIGTERM is part of its output.
	if !strings.Contains(response.Stdout, "leaving") {
		t.Errorf("the output of the step lacks what it printed after SIGTERM: %q", response.Stdout)
	}
	if ctx.Err() != context.DeadlineExceeded {
		t.Errorf("the context reports %v, want the deadline: the caller names the timeout from it", ctx.Err())
	}
}

func TestStopKillsWhatIgnoresTheRequest(t *testing.T) {
	// The kill is asserted at the end of the grace period, within a window
	// of two seconds after it.
	const timeout, grace, window = 300 * time.Millisecond, time.Second, 2 * time.Second
	beat := filepath.Join(t.TempDir(), "beat")
	ctx, cancel := context.WithTimeout(WithStopGrace(context.Background(), grace), timeout)
	defer cancel()

	started := time.Now()
	_, _ = NewExecRunner().Run(ctx, "sh", "-c", `trap '' TERM; `+beatLoop, "sh", beat)
	elapsed := time.Since(started)

	// Nothing of the step is running when Run returns.
	requireNotBeating(t, beat)

	// It was not killed before the grace period ended: it went on beating
	// well into it, and Run did not return before its end.
	info, err := os.Stat(beat)
	if err != nil {
		t.Fatal(err)
	}
	if last := info.ModTime().Sub(started); last < timeout+grace/2 {
		t.Errorf("the last beat came %s after the start: the step was killed before its grace period of %s, which starts at %s, was over", last, grace, timeout)
	}
	if elapsed < timeout+grace {
		t.Errorf("Run returned after %s, before the end of the grace period at %s", elapsed, timeout+grace)
	}
	if elapsed > timeout+grace+window {
		t.Errorf("Run returned after %s, more than %s after the end of the grace period at %s", elapsed, window, timeout+grace)
	}
}
