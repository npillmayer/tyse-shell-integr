package tool

import (
	"context"
	"fmt"
	"slices"
)

// Prompt describes a decision. Key identifies its meaning across invocations,
// Text is for display, and Subject identifies the specific object under review.
type Prompt struct {
	Key     string
	Text    string
	Subject string
}

// Option describes one candidate. ID must be nonempty and unique within
// the selection. Different candidates may have identical labels.
type Option struct {
	ID          string
	Label       string
	Description string
}

// Question is a [Selection] or [Confirmation] value.
type Question interface {
	key() string
}

// Selection asks for exactly one of the offered option IDs.
type Selection struct {
	Prompt
	Options []Option
}

func (q Selection) key() string { return q.Key }

// Confirmation asks for an explicit Yes or No.
type Confirmation struct {
	Prompt
}

func (q Confirmation) key() string { return q.Key }

// Request carries a question to an [Interactor].
type Request struct {
	Question Question
}

// Key returns the question's prompt key, or "" for a zero Request.
func (r Request) Key() string {
	if r.Question == nil {
		return ""
	}
	return r.Question.key()
}

// Isolate each handler's option list from subsequent handlers and from
// the request returned to the caller if the chain is exhausted.
func (r Request) clone() Request {
	if q, ok := r.Question.(Selection); ok {
		q.Options = slices.Clone(q.Options)
		r.Question = q
	}
	return r
}

// Answer is a [Selected] or [Confirmed] value.
type Answer interface {
	isAnswer()
}

// Selected names one offered option by ID.
type Selected string

// Confirmed is the user's or policy's explicit answer to a confirmation.
type Confirmed bool

func (Selected) isAnswer()  {}
func (Confirmed) isAnswer() {}

// Choose offers the candidates in order and returns the original value
// corresponding to the selected ID. Only the descriptions reach ui. The
// caller must keep any resources referenced by the candidates valid until
// Choose returns. An empty list, a nil describe function or missing or
// duplicate IDs cause [ErrInvalidQuestion] before ui is called.
// On error the result is the zero value of T.
func Choose[T any](ctx context.Context, ui Interactor, prompt Prompt,
	candidates []T, describe func(T) Option) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if len(candidates) == 0 || describe == nil {
		return zero, fmt.Errorf("%w: selection requires candidates and a description function", ErrInvalidQuestion)
	}

	options := make([]Option, len(candidates))
	byID := make(map[string]T, len(candidates))
	for i, candidate := range candidates {
		option := describe(candidate)
		if option.ID == "" {
			return zero, fmt.Errorf("%w: empty option ID at index %d", ErrInvalidQuestion, i)
		}
		if _, exists := byID[option.ID]; exists {
			return zero, fmt.Errorf("%w: duplicate option ID at index %d", ErrInvalidQuestion, i)
		}
		options[i] = option
		byID[option.ID] = candidate
	}

	answer, err := resolve(ctx, ui, Selection{Prompt: prompt, Options: options})
	if err != nil {
		return zero, err
	}
	id, ok := answer.(Selected)
	if !ok {
		return zero, fmt.Errorf("%w: expected Selected, got %T", ErrInvalidAnswer, answer)
	}
	candidate, ok := byID[string(id)]
	if !ok {
		return zero, fmt.Errorf("%w: selection ID was not offered", ErrInvalidAnswer)
	}
	return candidate, nil
}

// Confirm asks ui for a Yes or No. Only (false, nil) means No.
// Dismissal, missing input and provider failures return an error.
func Confirm(ctx context.Context, ui Interactor, prompt Prompt) (bool, error) {
	answer, err := resolve(ctx, ui, Confirmation{Prompt: prompt})
	if err != nil {
		return false, err
	}
	yes, ok := answer.(Confirmed)
	if !ok {
		return false, fmt.Errorf("%w: expected Confirmed, got %T", ErrInvalidAnswer, answer)
	}
	return bool(yes), nil
}
