package shell

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestStopGraceAt(t *testing.T) {
	// Four seconds outside a chain, half a second less for each entry of
	// the chain, and never less than half a second.
	want := []time.Duration{4000, 3500, 3000, 2500, 2000, 1500, 1000, 500, 500, 500}
	for depth, milliseconds := range want {
		if got := StopGraceAt(depth); got != milliseconds*time.Millisecond {
			t.Errorf("StopGraceAt(%d) = %s, want %s", depth, got, milliseconds*time.Millisecond)
		}
	}
	if got := StopGraceAt(1000); got != 500*time.Millisecond {
		t.Errorf("StopGraceAt(1000) = %s, want 500ms", got)
	}

	t.Run("a nested command takes less than the command above it", func(t *testing.T) {
		// Up to the limit of a chain, eight entries, which leaves depth 7
		// as the deepest command that runs a step.
		for depth := 1; depth <= 7; depth++ {
			if above, below := StopGraceAt(depth-1), StopGraceAt(depth); below >= above {
				t.Errorf("depth %d has %s, the command above it %s", depth, below, above)
			}
		}
	})

	t.Run("the kill comes before the output pipes are given up", func(t *testing.T) {
		if DefaultStopGrace != 4*time.Second || DefaultStopGrace != StopGraceAt(0) {
			t.Errorf("DefaultStopGrace = %s, StopGraceAt(0) = %s, want 4s for both", DefaultStopGrace, StopGraceAt(0))
		}
		if DefaultStopGrace >= waitDelay {
			t.Errorf("DefaultStopGrace = %s is not below the %s the runner waits on the output", DefaultStopGrace, waitDelay)
		}
	})

	t.Run("the context carries the grace period", func(t *testing.T) {
		if got := StopGraceFrom(context.Background()); got != DefaultStopGrace || got == 0 {
			t.Errorf("without a grace period the context gives %s, want the default of %s", got, 4*time.Second)
		}
		ctx := WithStopGrace(context.Background(), 1500*time.Millisecond)
		if got := StopGraceFrom(ctx); got != 1500*time.Millisecond {
			t.Errorf("the context gives %s, want 1.5s", got)
		}
		// The environment entries and the grace period travel side by side.
		ctx = WithEnv(ctx, "WALDEN_TEST_KEY=value")
		if got := StopGraceFrom(ctx); got != 1500*time.Millisecond {
			t.Errorf("after WithEnv the context gives %s, want 1.5s", got)
		}
	})
}

func TestParseProcStat(t *testing.T) {
	cases := []struct {
		name  string
		line  string
		state byte
		pgrp  int
		ok    bool
	}{
		{"a sleeping process", "1234 (sleep) S 1 1230 1230 0 -1 4194304 97 0 0 0", 'S', 1230, true},
		{"a running process", "88 (go) R 80 80 71 34816 88 4194304", 'R', 80, true},
		{"a zombie", "77 (sh) Z 1 70 70 0 -1 4228172 0 0", 'Z', 70, true},
		{"a dead process", "78 (sh) X 1 70 70 0 -1", 'X', 70, true},
		{"a name with spaces", "4242 (tmux: server) S 1 4242 4242 0 -1", 'S', 4242, true},
		{"a name with parentheses", "4243 (a (b) c) R 1 4200 4200 0 -1", 'R', 4200, true},
		{"a name that looks like the fields after it", "5 (x) Z 1 9 9) S 1 6 6 0 -1", 'S', 6, true},
		{"the line of the kernel, with its newline", "9 (kthreadd) S 0 0 0 0 -1 2129984\n", 'S', 0, true},
		{"no name", "1234 S 1 1230 1230", 0, 0, false},
		{"nothing after the name", "1234 (sleep)", 0, 0, false},
		{"too few fields", "1234 (sleep) S 1", 0, 0, false},
		{"a state of two letters", "1234 (sleep) SS 1 1230 1230", 0, 0, false},
		{"a group that is not a number", "1234 (sleep) S 1 group 1230", 0, 0, false},
		{"an empty line", "", 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, pgrp, ok := parseProcStat(tc.line)
			if state != tc.state || pgrp != tc.pgrp || ok != tc.ok {
				t.Errorf("parseProcStat(%q) = %q, %d, %v; want %q, %d, %v", tc.line, state, pgrp, ok, tc.state, tc.pgrp, tc.ok)
			}
		})
	}
}

// procEntry is one process of a proc filesystem a test writes: its stat
// line, or what stands in its place.
type procEntry struct {
	pid  int
	stat string // the content of its stat file
	kind string // "", "no stat file" or "stat is a directory"
}

func process(pid int, state string, pgrp int) procEntry {
	id := strconv.Itoa(pid)
	return procEntry{pid: pid, stat: id + " (step " + id + ") " + state + " 1 " + strconv.Itoa(pgrp) + " " + strconv.Itoa(pgrp) + " 0 -1\n"}
}

// writeProc writes a directory shaped as a proc filesystem: one directory
// for each process and, beside them, entries that are not processes.
func writeProc(t *testing.T, entries ...procEntry) string {
	t.Helper()
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("write the proc directory: %v", err)
		}
	}
	for _, entry := range entries {
		home := filepath.Join(dir, strconv.Itoa(entry.pid))
		must(os.Mkdir(home, 0o755))
		switch entry.kind {
		case "no stat file":
		case "stat is a directory":
			must(os.Mkdir(filepath.Join(home, "stat"), 0o755))
		default:
			must(os.WriteFile(filepath.Join(home, "stat"), []byte(entry.stat), 0o644))
		}
	}
	// What a proc filesystem holds beside its processes: files, and
	// directories whose name is no number, one of them with a stat file
	// that names the group under test as running.
	must(os.WriteFile(filepath.Join(dir, "uptime"), []byte("1.00 1.00\n"), 0o644))
	must(os.Mkdir(filepath.Join(dir, "self"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "self", "stat"), []byte("1 (self) R 1 70 70 0 -1\n"), 0o644))
	return dir
}

func TestScanGroup(t *testing.T) {
	const group = 70
	bystander := process(500, "S", 500) // a running process of another group
	cases := []struct {
		name    string
		entries []procEntry
		running bool
		known   bool
	}{
		{"a process of the group is sleeping", []procEntry{bystander, process(70, "S", group)}, true, true},
		{"a process of the group is running", []procEntry{bystander, process(71, "R", group)}, true, true},
		{"a process of the group is stopped", []procEntry{bystander, process(71, "T", group)}, true, true},
		{"one zombie and one running process", []procEntry{process(70, "Z", group), process(71, "S", group), bystander}, true, true},
		{"only zombies hold the group", []procEntry{bystander, process(70, "Z", group), process(71, "Z", group)}, false, true},
		{"only a dead process holds the group", []procEntry{bystander, process(70, "X", group)}, false, true},
		{"nobody holds the group", []procEntry{bystander}, false, true},
		{"a process ended between the listing and the read", []procEntry{bystander, {pid: 71, kind: "no stat file"}, process(70, "Z", group)}, false, true},

		// A process that cannot be read may be in the group: the answer is
		// unknown, unless a running process of the group was read.
		{"a stat line that cannot be parsed", []procEntry{bystander, process(70, "Z", group), {pid: 71, stat: "71 sleep S 1 70\n"}}, false, false},
		{"a stat file that cannot be read", []procEntry{bystander, process(70, "Z", group), {pid: 71, kind: "stat is a directory"}}, false, false},
		{"one unreadable and one running process", []procEntry{{pid: 60, stat: "garbage"}, process(71, "S", group)}, true, true},

		// Nothing was read: nothing is known.
		{"no process at all", nil, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			running, known := scanGroup(writeProc(t, tc.entries...), group)
			if running != tc.running || known != tc.known {
				t.Errorf("scanGroup = running %v, known %v; want running %v, known %v", running, known, tc.running, tc.known)
			}
		})
	}

	t.Run("a directory that does not exist", func(t *testing.T) {
		running, known := scanGroup(filepath.Join(t.TempDir(), "absent"), group)
		if running || known {
			t.Errorf("scanGroup = running %v, known %v; want neither", running, known)
		}
	})
	t.Run("an empty directory", func(t *testing.T) {
		running, known := scanGroup(t.TempDir(), group)
		if running || known {
			t.Errorf("scanGroup = running %v, known %v; want neither", running, known)
		}
	})
}
