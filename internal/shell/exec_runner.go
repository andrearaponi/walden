package shell

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

type execRunner struct{}

// NewExecRunner creates the default local process runner for proof commands.
func NewExecRunner() Runner {
	return execRunner{}
}

// waitDelay bounds how long Run waits for the output pipes after the process
// exits or the context is canceled: a proof that leaves an orphan holding
// stdout must surface as an explicit error, never as a hang.
var waitDelay = 5 * time.Second

// DefaultStopGrace is how long a stopped command has, after SIGTERM, before
// SIGKILL reaches what is still running in its process group. It stays below
// waitDelay, so that the kill comes before the output pipes are given up.
const DefaultStopGrace = 4 * time.Second

// stopGraceStep is what a Walden command nested in a proof gives up for each
// proof or probe running above it.
const stopGraceStep = 500 * time.Millisecond

// StopGraceAt returns the grace period of a command that starts from a chain
// of depth entries. A nested command takes less than the command above it,
// so that it finishes its own stop before that command kills it; no command
// takes less than half a second.
func StopGraceAt(depth int) time.Duration {
	grace := DefaultStopGrace - time.Duration(depth)*stopGraceStep
	if grace < stopGraceStep {
		grace = stopGraceStep
	}
	return grace
}

func (execRunner) Run(ctx context.Context, name string, args ...string) (Response, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	stop := configureProcessContainment(cmd, StopGraceFrom(ctx))
	cmd.WaitDelay = waitDelay
	// The entries of the context go on top of the environment of this
	// process. Without entries the command inherits it, as before.
	if extra := EnvFrom(ctx); len(extra) > 0 {
		cmd.Env = append(os.Environ(), extra...)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	// The stop of the group, when the context started one, is over before
	// Run returns: nothing of a stopped command is running afterwards.
	stop.wait()
	response := Response{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}

	if err == nil {
		response.ExitCode = 0
		return response, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		response.ExitCode = exitErr.ExitCode()
		return response, nil
	}

	response.ExitCode = 1
	response.Err = err
	return response, err
}
