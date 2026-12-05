//go:build linux

package shell

import "syscall"

// procDir is the proc filesystem readGroup reads. A seam for tests.
var procDir = "/proc"

// readGroup tells a group that is running from one that only zombies hold.
// Where nothing collects orphans, as in a container whose process 1 is not
// an init, the dead stay in their group and a signal still finds them: only
// the proc filesystem shows that nothing is running. It is read only while
// the group id still answers.
func readGroup(pgid int) groupState {
	if syscall.Kill(-pgid, 0) == syscall.ESRCH {
		return groupGone
	}
	if running, known := scanGroup(procDir, pgid); known && !running {
		return groupEnded
	}
	return groupRunning
}
