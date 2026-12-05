//go:build unix

package app

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// stopSignals are the signals that tell a command to stop: the three whose
// default ends a Go program and that a terminal, a supervisor or a closed
// session sends.
var stopSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// stopWatch turns the first stop signal into the cancellation of a context,
// so that the runner stops what the command started before the command ends.
type stopWatch struct {
	ctx    context.Context
	cancel context.CancelFunc
	ch     chan os.Signal
	quit   chan struct{}
	done   chan struct{}
	got    os.Signal // written by the goroutine, read once it has ended
}

// watchStops listens for the stop signals this process is not ignoring: a
// run under nohup keeps ignoring SIGHUP, and a background job of a script
// keeps ignoring SIGINT.
func watchStops() *stopWatch {
	ctx, cancel := context.WithCancel(context.Background())
	watch := &stopWatch{ctx: ctx, cancel: cancel, ch: make(chan os.Signal, 1), quit: make(chan struct{}), done: make(chan struct{})}
	var watched []os.Signal
	for _, sig := range stopSignals {
		if !signal.Ignored(sig) {
			watched = append(watched, sig)
		}
	}
	if len(watched) > 0 {
		signal.Notify(watch.ch, watched...)
	}
	go func() {
		defer close(watch.done)
		select {
		case sig := <-watch.ch:
			watch.got = sig
			cancel()
		case <-watch.quit:
		}
	}()
	return watch
}

// close ends the watch and returns the stop signal that reached the process
// during it, or nil. Once signal.Stop has returned, a stop signal is either
// in the channel or takes its default action: none is lost, and from here on
// a stop signal ends the process at once, as it does outside a watch.
func (w *stopWatch) close() os.Signal {
	signal.Stop(w.ch)
	close(w.quit)
	<-w.done
	if w.got == nil {
		select {
		case sig := <-w.ch:
			w.got = sig
		default:
		}
	}
	w.cancel()
	return w.got
}

// endBySignal ends the process by the signal it received, as it would have
// ended without a watch: the parent sees a death by signal. The status is
// what a shell reports for it, returned only if the signal does not end the
// process.
func endBySignal(sig os.Signal) int {
	number, _ := sig.(syscall.Signal)
	signal.Reset(number)
	_ = syscall.Kill(os.Getpid(), number)
	time.Sleep(time.Second)
	return 128 + int(number)
}
