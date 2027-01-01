package stream

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// The codecs share a vocabulary. An ask with an error is a recognizable
// request with invalid parameters. Reply to its ID without calling the UI.
type message struct {
	id     string
	ask    bool
	req    tool.Request
	answer tool.Answer
	err    error
}

type codec interface {
	encode(message) ([]byte, error)
	decode([]byte) (message, error)
}

type object = map[string]any

func encodeQuestion(req tool.Request) (object, error) {
	var p tool.Prompt
	obj := object{}
	switch q := req.Question.(type) {
	case tool.Confirmation:
		p = q.Prompt
		obj["kind"] = "confirm"
	case tool.Selection:
		p = q.Prompt
		if len(q.Options) > maxOptions {
			return nil, ErrLimit
		}
		if len(q.Options) == 0 {
			return nil, tool.ErrInvalidQuestion
		}
		seen := make(map[string]bool, len(q.Options))
		options := make([]object, len(q.Options))
		for i, opt := range q.Options {
			if opt.ID == "" || seen[opt.ID] || !validText(opt.ID, opt.Label, opt.Description) {
				return nil, tool.ErrInvalidQuestion
			}
			seen[opt.ID] = true
			options[i] = object{"id": opt.ID, "label": opt.Label, "description": opt.Description}
		}
		obj["kind"] = "select"
		obj["options"] = options
	default:
		return nil, tool.ErrInvalidQuestion
	}
	if !validText(p.Key, p.Text, p.Subject) {
		return nil, tool.ErrInvalidQuestion
	}
	obj["key"], obj["text"], obj["subject"] = p.Key, p.Text, p.Subject
	return obj, nil
}

func validText(values ...string) bool {
	for _, v := range values {
		if !utf8.ValidString(v) {
			return false
		}
	}
	return true
}

func decodeQuestion(raw any) (tool.Request, error) {
	q, _ := raw.(object)
	options, hasOptions := q["options"]
	delete(q, "options")
	if !stringFields(q, "kind", "key", "text", "subject") {
		return tool.Request{}, tool.ErrInvalidQuestion
	}
	p := tool.Prompt{Key: text(q, "key"), Text: text(q, "text"), Subject: text(q, "subject")}
	switch {
	case q["kind"] == "confirm" && !hasOptions:
		return tool.Request{Question: tool.Confirmation{Prompt: p}}, nil
	case q["kind"] == "select":
		rows, _ := options.([]any)
		if len(rows) > maxOptions {
			return tool.Request{}, ErrLimit
		}
		if len(rows) == 0 {
			return tool.Request{}, tool.ErrInvalidQuestion
		}
		opts := make([]tool.Option, len(rows))
		seen := make(map[string]bool, len(rows))
		for i, row := range rows {
			opt, _ := row.(object)
			id := text(opt, "id")
			if id == "" || seen[id] || !stringFields(opt, "id", "label", "description") {
				return tool.Request{}, tool.ErrInvalidQuestion
			}
			seen[id] = true
			opts[i] = tool.Option{ID: id, Label: text(opt, "label"), Description: text(opt, "description")}
		}
		return tool.Request{Question: tool.Selection{Prompt: p, Options: opts}}, nil
	default:
		return tool.Request{}, tool.ErrInvalidQuestion
	}
}

func text(o object, k string) string {
	s, _ := o[k].(string)
	return s
}

func stringFields(o object, keys ...string) bool {
	for key, v := range o {
		if _, ok := v.(string); !ok || !slices.Contains(keys, key) {
			return false
		}
	}
	return true
}

func validAnswer(req tool.Request, answer tool.Answer) bool {
	switch q := req.Question.(type) {
	case tool.Confirmation:
		_, ok := answer.(tool.Confirmed)
		return ok
	case tool.Selection:
		id, ok := answer.(tool.Selected)
		return ok && slices.ContainsFunc(q.Options, func(o tool.Option) bool { return o.ID == string(id) })
	}
	return false
}

// A deferred reply refers to the original request retained by the caller.
var deferred = errors.New("stream: decision deferred")

func encodeResult(m message) (object, *problem) {
	if m.answer != nil && m.err != nil {
		return nil, &invalidAnswer
	}
	var outcome string
	switch m.err {
	case nil:
		var a object
		switch v := m.answer.(type) {
		case tool.Selected:
			if v == "" || !utf8.ValidString(string(v)) {
				return nil, &invalidAnswer
			}
			a = object{"selected": string(v)}
		case tool.Confirmed:
			a = object{"confirmed": bool(v)}
		default:
			return nil, &invalidAnswer
		}
		return object{"outcome": "answered", "answer": a}, nil
	case tool.ErrUnhandled:
		outcome = "unhandled"
	case tool.ErrDismissed:
		outcome = "dismissed"
	case context.Canceled:
		outcome = "cancelled"
	case context.DeadlineExceeded:
		outcome = "deadline_exceeded"
	case tool.ErrInvalidAnswer:
		return nil, &invalidAnswer
	case tool.ErrInvalidQuestion:
		return nil, &invalidQuestion
	case ErrLimit:
		return nil, &overloaded
	case errMethod:
		return nil, &unknownMethod
	default:
		if _, ok := m.err.(*tool.InputRequired); !ok {
			return nil, &providerFailed
		}
		outcome = "deferred"
	}
	return object{"outcome": outcome}, nil
}

func decodeResult(raw any) (tool.Answer, error) {
	o, _ := raw.(object)
	if len(o) == 1 {
		switch o["outcome"] {
		case "unhandled":
			return nil, tool.ErrUnhandled
		case "dismissed":
			return nil, tool.ErrDismissed
		case "deferred":
			return nil, deferred
		case "cancelled":
			return nil, context.Canceled
		case "deadline_exceeded":
			return nil, context.DeadlineExceeded
		}
	}
	a, _ := o["answer"].(object)
	if len(o) == 2 && o["outcome"] == "answered" && len(a) == 1 {
		if id := text(a, "selected"); id != "" {
			return tool.Selected(id), nil
		}
		if yes, ok := a["confirmed"].(bool); ok {
			return tool.Confirmed(yes), nil
		}
	}
	return nil, tool.ErrInvalidAnswer
}

// RemoteError is a provider or invocation failure. Code is a plain JSON
// name or the decimal JSON-RPC code. Provider error details stay local.
type RemoteError struct {
	Code    string
	Message string
}

func (e *RemoteError) Error() string { return "stream: remote error " + e.Code + ": " + e.Message }

type problem struct {
	code    string
	number  int
	message string
	cause   error
}

var (
	errMethod       = errors.New("stream: unknown method")
	invalidQuestion = problem{"invalid_question", -32602, "Invalid question", tool.ErrInvalidQuestion}
	unknownMethod   = problem{"method_not_found", -32601, "Method not found", errMethod}
	providerFailed  = problem{"provider_failed", -32001, "Interaction provider unavailable", nil}
	invalidAnswer   = problem{"invalid_answer", -32002, "Invalid answer", tool.ErrInvalidAnswer}
	overloaded      = problem{"limit_exceeded", -32003, "Interaction limit exceeded", ErrLimit}
)

func remoteFailure(code any, msg string) error {
	for _, p := range []problem{invalidQuestion, invalidAnswer, overloaded} {
		if code == p.code || code == p.number {
			return p.cause
		}
	}
	return &RemoteError{Code: fmt.Sprint(code), Message: msg}
}
