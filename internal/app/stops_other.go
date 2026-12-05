//go:build !unix

package app

import (
	"context"
	"os"
)

// Outside unix no process control exists: a command runs under a context that
// nothing cancels, and signals keep their default.
type stopWatch struct{ ctx context.Context }

func watchStops() *stopWatch          { return &stopWatch{ctx: context.Background()} }
func (w *stopWatch) close() os.Signal { return nil }
func endBySignal(os.Signal) int       { return 1 }
