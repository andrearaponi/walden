//go:build !unix

package shell

import (
	"os/exec"
	"time"
)

// groupStop is the stop of a process group: outside unix there is none.
type groupStop struct{}

func (*groupStop) wait() {}

// configureProcessContainment is a no-op outside unix: context cancellation
// falls back to killing the direct process only. Released binaries target
// linux and darwin, both unix.
func configureProcessContainment(cmd *exec.Cmd, grace time.Duration) *groupStop {
	return &groupStop{}
}
