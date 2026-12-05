package app

import (
	"context"
	"os"

	"github.com/andrearaponi/walden/internal/proofchain"
	"github.com/andrearaponi/walden/internal/shell"
	"github.com/andrearaponi/walden/internal/spec"
)

// enterChain reads the chain this command starts from and refuses the command
// when it would run a proof or a probe that is already running above it. It
// comes before the first effect of the command: no process, no write.
func enterChain(target proofchain.Target) (proofchain.Chain, error) {
	return proofchain.Enter(os.Getenv(proofchain.EnvVar), target)
}

// chainFeature spells a feature as the entries of a chain do: normalized, the
// way the commands look a feature up. A name that cannot be normalized stays
// as written: it names no feature, and its command fails on that.
func chainFeature(name string) string {
	if normalized, err := spec.NormalizeFeatureName(name); name != "" && err == nil {
		return normalized
	}
	return name
}

// chainContext is the context of a command that runs proofs or probes: it
// carries the chain the command started from and the grace period of its
// depth. A command under a proof gives what it stops less time than the
// command above gives it, so that it has ended its own stop before it is
// killed.
func chainContext(ctx context.Context, chain proofchain.Chain) context.Context {
	return proofchain.NewContext(shell.WithStopGrace(ctx, shell.StopGraceAt(len(chain))), chain)
}
