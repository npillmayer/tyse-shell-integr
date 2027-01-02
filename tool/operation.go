package tool

import (
	"context"
	"errors"
	"sync/atomic"
)

var nextOperationID atomic.Uint64

// Operation reports one execution to an [Observer]. Use [Start] to begin
// a root or [Operation.Child] to begin nested work. Call [Operation.Finish]
// on every return path. Keep the same pointer and report from one goroutine
// at a time. The zero value discards observations.
type Operation struct {
	observer Observer // nil when disabled or finished
	id       OperationID
	parent   OperationID
	sequence uint64
	phase    string
}

// Start emits [Started] and returns a root operation. With a nil observer,
// the operation and its descendants silently discard all reports.
func Start(observer Observer, name string) *Operation {
	return start(observer, 0, name)
}

func start(observer Observer, parent OperationID, name string) *Operation {
	if observer == nil {
		return &Operation{}
	}
	op := &Operation{
		observer: observer,
		id:       OperationID(nextOperationID.Add(1)),
		parent:   parent,
	}
	observer.Observe(op.event(Started{Name: name}))
	return op
}

// ID returns the operation's identity, which remains valid after Finish.
// An operation started without an observer has ID zero.
func (op *Operation) ID() OperationID { return op.id }

// Child starts a new operation with the same observer and independent
// phase, progress and outcome. Finish children before their parent.
// Finishing a parent leaves existing children active. A child created
// after its parent finishes is inert and has ID zero.
func (op *Operation) Child(name string) *Operation {
	return start(op.observer, op.id, name)
}

func (op *Operation) event(payload EventData) Event {
	op.sequence++
	return Event{Operation: op.id, Parent: op.parent, Sequence: op.sequence, Payload: payload}
}

// Phase emits [PhaseChanged] and sets the key for progress and diagnostics.
func (op *Operation) Phase(key, message string) {
	if op.observer == nil {
		return
	}
	op.phase = key
	op.observer.Observe(op.event(PhaseChanged{Key: key, Message: message}))
}

// Count reports completed work when the total is unknown.
func (op *Operation) Count(done int64, unit string) {
	op.Progress(done, 0, unit)
}

// Progress reports completed work in the current phase. Before the first
// call to Phase the phase key is empty. A zero total means unknown.
func (op *Operation) Progress(done, total int64, unit string) {
	if op.observer != nil {
		op.observer.Observe(op.event(Progress{Phase: op.phase, Done: done, Total: total, Unit: unit}))
	}
}

// Diagnostic reports a finding with the operation's current phase.
// It replaces the phase on a copy of d, using an empty key before the
// first call to Phase. Severity has no effect on the operation's outcome.
func (op *Operation) Diagnostic(d Diagnostic) {
	if op.observer != nil {
		d.Phase = op.phase
		op.observer.Observe(op.event(d))
	}
}

// Published emits [Published] for one completed artifact. Call it after
// committing each output, even if later steps can still fail.
func (op *Operation) Published(a Artifact) {
	if op.observer != nil {
		op.observer.Observe(op.event(Published{Artifact: a}))
	}
}

// Ready emits [Ready] when a service can accept requests. Call it for
// each available endpoint and call Finish when the service stops.
func (op *Operation) Ready(e Endpoint) {
	if op.observer != nil {
		op.observer.Observe(op.event(Ready{Endpoint: e}))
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
	observer.Observe(op.event(Finished{Outcome: outcome}))
}
