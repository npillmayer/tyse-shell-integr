package tool

import "slices"

// Observer receives events synchronously. Observe should return promptly,
// handle its own delivery errors and avoid calling back into the reporting
// operation. The application owns the work result.
type Observer interface {
	Observe(Event)
}

// ObserverFunc adapts a function to [Observer].
type ObserverFunc func(Event)

// Observe calls f. A nil function discards the event.
func (f ObserverFunc) Observe(event Event) {
	if f != nil {
		f(event)
	}
}

// MultiObserver sends each event to every non-nil observer in the supplied
// order. It retains a copy of the list. An empty list discards events.
func MultiObserver(observers ...Observer) Observer {
	observers = slices.Clone(observers)
	return ObserverFunc(func(event Event) {
		for _, observer := range observers {
			if observer != nil {
				observer.Observe(event)
			}
		}
	})
}

// OperationID identifies one observed execution within this process.
// Zero means no operation. Treat nonzero IDs as opaque.
type OperationID uint64

// Event pairs one observation with its position in the operation tree.
// An observer may retain the value after Observe returns.
type Event struct {
	Operation OperationID // operation that emitted this event
	Parent    OperationID // immediate parent, or zero for a root
	Sequence  uint64      // consecutive within Operation, starting at 1
	Payload   EventData
}

// EventData is a [Started], [PhaseChanged], [Progress], [Diagnostic],
// [Published], [Ready] or [Finished] value.
type EventData interface {
	isEvent()
}

// Started names the operation that has just begun.
type Started struct {
	Name string
}

// PhaseChanged introduces an application-defined phase. Key identifies
// the phase across runs. Message describes the activity for people.
type PhaseChanged struct {
	Key     string
	Message string
}

// Progress reports an absolute count for the current phase and unit.
// Total is zero when the amount of work is unknown.
type Progress struct {
	Phase string
	Done  int64
	Total int64
	Unit  string
}

// Finished reports the operation's terminal outcome.
type Finished struct {
	Outcome Outcome
}

func (Started) isEvent()      {}
func (PhaseChanged) isEvent() {}
func (Progress) isEvent()     {}
func (Finished) isEvent()     {}

// Outcome classifies the error supplied to [Operation.Finish].
type Outcome uint8

const (
	// Succeeded means the operation returned nil.
	Succeeded Outcome = iota + 1
	// Failed indicates an error other than cancellation or timeout.
	Failed
	// Cancelled indicates context cancellation.
	Cancelled
	// TimedOut indicates that the context deadline expired.
	TimedOut
)
