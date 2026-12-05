//go:build unix && !linux

package shell

import "syscall"

// readGroup asks the kernel whether a process holds the group id. Outside
// Linux nothing tells a zombie from a running process without a process
// listing, and the init of these systems collects orphans.
func readGroup(pgid int) groupState {
	if syscall.Kill(-pgid, 0) == syscall.ESRCH {
		return groupGone
	}
	return groupRunning
}
