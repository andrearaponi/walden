//go:build linux

package shell

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// prSetChildSubreaper is PR_SET_CHILD_SUBREAPER of prctl(2).
const prSetChildSubreaper = 36

// zombieChildren lists the zombies whose parent is this process. It reads the
// proc filesystem by itself, not through the functions under test.
func zombieChildren(t *testing.T) map[int]bool {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	self := strconv.Itoa(os.Getpid())
	zombies := map[int]bool{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		// "pid (name) state parent ...": the name may hold parentheses.
		line := string(data)
		fields := strings.Fields(line[strings.LastIndexByte(line, ')')+1:])
		if len(fields) > 1 && fields[0] == "Z" && fields[1] == self {
			zombies[pid] = true
		}
	}
	return zombies
}

// stopOfAZombieGroup stops a step whose process group ends up held by a
// zombie alone, and returns how long Run took. The test process makes itself
// the subreaper of its orphans and collects them only when the test ends, as
// a container does whose process 1 is not an init: the background sleep of
// the step is orphaned when the step ends, and stays a zombie in the group
// of the step whichever of the two dies first. The zombies adopted are
// counted, so a run that provoked nothing fails.
func stopOfAZombieGroup(t *testing.T, timeout, grace time.Duration) time.Duration {
	t.Helper()
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); errno != 0 {
		t.Fatalf("cannot become the subreaper of the orphans: %v", errno)
	}
	before := zombieChildren(t)
	t.Cleanup(func() {
		_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 0, 0)
		for pid := range zombieChildren(t) {
			if !before[pid] {
				_, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
			}
		}
	})

	ctx, cancel := context.WithTimeout(WithStopGrace(context.Background(), grace), timeout)
	defer cancel()
	started := time.Now()
	_, _ = NewExecRunner().Run(ctx, "sh", "-c", "sleep 60 & exec sleep 61")
	elapsed := time.Since(started)

	adopted := 0
	for pid := range zombieChildren(t) {
		if !before[pid] {
			adopted++
		}
	}
	if adopted == 0 {
		t.Fatal("the condition was not provoked: the stop left no zombie in the group of the step")
	}
	return elapsed
}

func TestStopReturnsWhenOnlyZombiesHoldTheGroup(t *testing.T) {
	// A grace period of three seconds and a bound of two.
	const timeout, grace, bound = 300 * time.Millisecond, 3 * time.Second, 2 * time.Second
	if elapsed := stopOfAZombieGroup(t, timeout, grace); elapsed >= bound {
		t.Errorf("a group that only a zombie holds kept the command %s, with a grace period of %s", elapsed, grace)
	}
}

// The control of the test above: where the proc filesystem tells nothing the
// stop cannot know that only a zombie holds the group, and waits the whole
// grace period. The two tests differ in the reading alone.
func TestStopWithoutProcWaitsTheGrace(t *testing.T) {
	const timeout, grace = 300 * time.Millisecond, 3 * time.Second
	previous := procDir
	procDir = t.TempDir()
	t.Cleanup(func() { procDir = previous })

	if elapsed := stopOfAZombieGroup(t, timeout, grace); elapsed < timeout+grace {
		t.Errorf("without the proc filesystem the command returned after %s, before the end of the grace period at %s", elapsed, timeout+grace)
	}
}
