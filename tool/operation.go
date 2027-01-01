package tool

import (
	"context"
	"errors"
)

// Operation reports one execution to an [Observer]. Use [Start] to begin
// and [Operation.Finish] on every return path. Use the same pointer from
// one goroutine at a time. The zero value discards observations.
type Operation struct {
	observer Observer // nil when disabled or finished
	phase    string
}

// Start emits [Started] and returns a new operation. With a nil observer,
// all reporting calls are safe and have no effect.
func Start(observer Observer, name string) *Operation {
	op := &Operation{observer: observer}
	if observer != nil {
		observer.Observe(Started{Name: name})
	}
	return op
}

// Phase emits [PhaseChanged] and sets the key for subsequent progress.
func (op *Operation) Phase(key, message string) {
	if op.observer == nil {
		return
	}
	op.phase = key
	op.observer.Observe(PhaseChanged{Key: key, Message: message})
}

// Count reports completed work when the total is unknown.
func (op *Operation) Count(done int64, unit string) {
	op.Progress(done, 0, unit)
}

// Progress reports completed work in the current phase. Before the first
// call to Phase the phase key is empty. A zero total means unknown.
func (op *Operation) Progress(done, total int64, unit string) {
	if op.observer != nil {
		op.observer.Observe(Progress{Phase: op.phase, Done: done, Total: total, Unit: unit})
	}
}

// Finish emits [Finished] once and ignores all subsequent reports.
// A nil error means success. Wrapped context cancellation and deadline
// errors retain their meaning. All other errors indicate failure.
//
// With a named error result err, read it at return time in a closure.
//
//	op := tool.Start(observer, "typeset")
//	defer func() { op.Finish(err) }()
func (op *Operation) Finish(err error) {
	observer := op.observer
	if observer == nil {
		return
	}
	op.observer = nil
	outcome := Failed
	switch {
	case err == nil:
		outcome = Succeeded
	case errors.Is(err, context.Canceled):
		outcome = Cancelled
	case errors.Is(err, context.DeadlineExceeded):
		outcome = TimedOut
	}
	observer.Observe(Finished{Outcome: outcome})
}
