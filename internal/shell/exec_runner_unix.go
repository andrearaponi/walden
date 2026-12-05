//go:build unix

package shell

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

// groupStop is the stop of one command's process group, when one started.
type groupStop struct {
	started bool
	done    chan struct{}
}

// wait blocks until a started stop is over. exec has returned from Cancel by
// the time Run returns, so started is settled when this is called.
func (s *groupStop) wait() {
	if s.started {
		<-s.done
	}
}

// stopPoll is the first pause of a stop that waits for its group to end. The
// pause doubles after every look, up to stopPollMax: a stop that ends at once
// is seen at once, and a wait of the whole grace period looks a few dozen
// times, not hundreds.
const (
	stopPoll    = 10 * time.Millisecond
	stopPollMax = 200 * time.Millisecond
)

// stopConfirm bounds the wait for the group to end after SIGKILL.
const stopConfirm = time.Second

// The states of a process group that is being stopped.
type groupState int

const (
	groupGone    groupState = iota // no process holds the group id
	groupEnded                     // only zombies hold it: nothing is running
	groupRunning                   // a process is running, or nothing tells
)

// configureProcessContainment places the command in its own process group and
// makes context cancellation stop the whole group in two stages: SIGTERM, so
// that a process which manages processes of its own, a nested Walden among
// them, can end them; then SIGKILL for what is still running when the grace
// period ends. Proof steps spawn children (sh -c pipelines, test binaries),
// and signaling only the direct child would leak them past a timeout.
func configureProcessContainment(cmd *exec.Cmd, grace time.Duration) *groupStop {
	stop := &groupStop{done: make(chan struct{})}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		pgid := cmd.Process.Pid
		if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil {
			if err == syscall.ESRCH {
				return os.ErrProcessDone
			}
			return err
		}
		stop.started = true
		go func() {
			defer close(stop.done)
			// SIGKILL goes only to a group in which something is still
			// running. A group whose id nobody holds is never signaled
			// again: the id may have passed to another group.
			if awaitGroup(pgid, grace) != groupRunning {
				return
			}
			if syscall.Kill(-pgid, syscall.SIGKILL) != nil {
				return
			}
			awaitGroup(pgid, stopConfirm)
		}()
		return nil
	}
	return stop
}

// awaitGroup looks at the group until nothing of it is running or the wait is
// over, and returns the last state it read.
func awaitGroup(pgid int, wait time.Duration) groupState {
	deadline := time.Now().Add(wait)
	pause := stopPoll
	for {
		state := readGroup(pgid)
		remaining := time.Until(deadline)
		if state != groupRunning || remaining <= 0 {
			return state
		}
		// The last pause ends at the deadline: the kill is not late.
		time.Sleep(min(pause, remaining))
		pause = min(2*pause, stopPollMax)
	}
}
