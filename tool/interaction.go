// Package tool lets callers observe work and supply answers to questions.
// Use [Start] and [Operation.Child] with an optional [Observer] to report
// phases, progress, diagnostics, published artifacts and service readiness.
// Each [Event] identifies the operation and its parent. Use [MultiObserver]
// to share events with several observers.
//
// For [Choose] and [Confirm], supply an [Interactor] directly, combine policies
// and a user interface with [Chain], or pass nil to surface [InputRequired].
//
// Calls are synchronous. An interactor that waits for input must respect
// context cancellation. The package starts no goroutines and performs no I/O.
package tool

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrUnhandled asks the next interactor to try. Return it directly with
	// a nil answer. Wrapped or joined errors stop delegation.
	ErrUnhandled = errors.New("tool: question unhandled")

	// ErrDismissed means the user closed a prompt without answering.
	// An explicit No is a successful Confirmed(false) answer.
	ErrDismissed = errors.New("tool: prompt dismissed")

	// ErrInvalidQuestion indicates that a selection cannot be offered.
	ErrInvalidQuestion = errors.New("tool: invalid question")

	// ErrInvalidAnswer indicates a reply of the wrong kind or an unknown ID.
	ErrInvalidAnswer = errors.New("tool: invalid answer")
)

// InputRequired carries an unanswered request. Choose and Confirm return it
// when no interactor handles the question. An interactor can also return it
// explicitly to defer a decision and stop the chain. Use [errors.As] to
// recover the request. The application owns any later resumption.
type InputRequired struct {
	Request Request
}

func (e *InputRequired) Error() string {
	if key := e.Request.Key(); key != "" {
		return fmt.Sprintf("tool: input required for %q", key)
	}
	return "tool: input required"
}

// Interactor answers a [Selection] with a [Selected] ID or a [Confirmation]
// with a [Confirmed] value. Return nil and [ErrUnhandled] to pass the
// request along. Other errors, including [ErrDismissed], are final.
// Ask must stop waiting when its context is canceled. [Choose], [Confirm]
// and [Chain] discard replies received after cancellation.
type Interactor interface {
	Ask(context.Context, Request) (Answer, error)
}

// InteractorFunc adapts a function to [Interactor].
type InteractorFunc func(context.Context, Request) (Answer, error)

// Ask calls f. A nil function leaves the request unhandled.
func (f InteractorFunc) Ask(ctx context.Context, req Request) (Answer, error) {
	if f == nil {
		return nil, ErrUnhandled
	}
	return f(ctx, req)
}

type chain []Interactor

// Chain tries non-nil interactors in order. Only (nil, ErrUnhandled)
// continues the search. An empty or exhausted chain returns that same pair,
// so a chain can serve as one member of a larger chain.
func Chain(interactors ...Interactor) Interactor {
	return chain(slices.Clone(interactors))
}

func (c chain) Ask(ctx context.Context, req Request) (Answer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, next := range c {
		if next == nil {
			continue
		}
		answer, err := next.Ask(ctx, req.clone())
		if cancelled := ctx.Err(); cancelled != nil {
			return nil, cancelled
		}
		if err != ErrUnhandled {
			return answer, err
		}
		if answer != nil {
			return nil, fmt.Errorf("%w: answer accompanied by ErrUnhandled", ErrInvalidAnswer)
		}
	}
	return nil, ErrUnhandled
}

// Only the application-facing call knows that there are no more handlers.
// Use the same dispatch rules for a standalone interactor and a chain.
func resolve(ctx context.Context, ui Interactor, q Question) (Answer, error) {
	req := Request{Question: q}
	answer, err := chain{ui}.Ask(ctx, req)
	if err == ErrUnhandled {
		return nil, &InputRequired{Request: req}
	}
	return answer, err
}
