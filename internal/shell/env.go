package shell

import (
	"context"
	"time"
)

type envKey struct{}

// WithEnv returns a context whose commands receive the given KEY=value
// entries on top of the environment of this process. Entries added later win
// over earlier ones with the same key, as in exec.Cmd.Env.
func WithEnv(ctx context.Context, entries ...string) context.Context {
	merged := append(append([]string(nil), EnvFrom(ctx)...), entries...)
	return context.WithValue(ctx, envKey{}, merged)
}

// EnvFrom returns the entries a context adds to the environment of the
// commands started under it. A runner double reads them to see what a step
// was handed.
func EnvFrom(ctx context.Context) []string {
	entries, _ := ctx.Value(envKey{}).([]string)
	return entries
}

type graceKey struct{}

// WithStopGrace returns a context whose commands, when they are stopped, get
// the given time between SIGTERM and SIGKILL. A Walden command nested in a
// proof takes less than the command above it, so that it finishes its own
// stop before that command kills it.
func WithStopGrace(ctx context.Context, grace time.Duration) context.Context {
	return context.WithValue(ctx, graceKey{}, grace)
}

// StopGraceFrom returns the grace period of the commands started under a
// context: DefaultStopGrace unless WithStopGrace set another.
func StopGraceFrom(ctx context.Context) time.Duration {
	if grace, ok := ctx.Value(graceKey{}).(time.Duration); ok {
		return grace
	}
	return DefaultStopGrace
}
