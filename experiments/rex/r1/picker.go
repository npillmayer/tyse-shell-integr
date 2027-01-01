package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// RexPicker calls a configured server action or a running supervisor via rex do.
type RexPicker struct {
	Executable string
	Server     string
	ClientID   string
	Action     string
}

const fontAction = "tyse.font.select"

var (
	errProvider = errors.New("Rex picker failed")
	// rex do also accepts scripts and inline code. Only invoke named actions.
	actionName = regexp.MustCompile(`^[a-z0-9_]+$`)
)

// These are the Lua action arguments, shared with the embedded R1.A fixture.
type question struct {
	Key     string   `json:"key"`
	Text    string   `json:"text"`
	Subject string   `json:"subject,omitempty"`
	Options []option `json:"options"`
}

type option struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

func (picker RexPicker) Ask(ctx context.Context, req tool.Request) (tool.Answer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q, ok := req.Question.(tool.Selection)
	if !ok {
		return nil, tool.ErrUnhandled
	}
	// Only the R2.B client action may contain dots. In particular, never
	// interpret a .lua file as a configured picker.
	if (picker.ClientID == "" && !actionName.MatchString(picker.Action)) ||
		(picker.ClientID != "" && picker.Action != fontAction) {
		return nil, fmt.Errorf("%w: invalid action name %q", errProvider, picker.Action)
	}

	args := question{Key: q.Key, Text: q.Text, Subject: q.Subject, Options: make([]option, len(q.Options))}
	for i, opt := range q.Options {
		args.Options[i] = option(opt)
	}
	input, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", tool.ErrInvalidQuestion, err)
	}

	// The native action waits 45s. Bound each CLI call by the caller's
	// context and an outer deadline, even if the CLI stalls.
	ctx, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	argv := []string{"--timeout", "60s"}
	if picker.Server != "" || picker.ClientID != "" {
		argv = append(argv, "--autostart=false")
	}
	if picker.Server != "" {
		argv = append(argv, "-S", picker.Server)
	}
	if picker.ClientID != "" {
		argv = append(argv, "-C", picker.ClientID)
	}
	argv = append(argv, "do", picker.Action, "--args", "-", "--json")
	cmd := exec.CommandContext(ctx, picker.Executable, argv...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("%w: %s: %w", errProvider, picker.Action, err)
	}
	return decodeReply(output)
}

func decodeReply(data []byte) (tool.Answer, error) {
	var outcome, reason, detail string
	var answer json.RawMessage
	unused := map[string]any{
		"outcome": &outcome, "answer": &answer, "reason": &reason, "detail": &detail,
	}
	if !decodeFields(data, unused) {
		return nil, tool.ErrInvalidAnswer
	}
	if outcome == "answered" {
		var id string
		if !decodeFields(answer, map[string]any{"selected": &id}) || id == "" || reason != "" || detail != "" {
			return nil, tool.ErrInvalidAnswer
		}
		// tool.Choose checks membership and retrieves the original Go value.
		return tool.Selected(id), nil
	}
	if answer != nil {
		return nil, tool.ErrInvalidAnswer
	}
	switch outcome {
	case "unhandled":
		// Only the bare outcome may pass control to another provider.
		// decodeFields removes every present key, including null values.
		if unused["reason"] == nil || unused["detail"] == nil {
			return nil, tool.ErrInvalidAnswer
		}
		return nil, tool.ErrUnhandled
	case "dismissed":
		return nil, tool.ErrDismissed
	case "timeout":
		return nil, fmt.Errorf("Rex picker timeout: %w", context.DeadlineExceeded)
	case "unavailable", "busy", "unsupported", "failed":
		// Rex's inability to present a selection is terminal for this chain.
		return nil, fmt.Errorf("%w: %s", errProvider, strings.TrimSpace(outcome+" "+reason+" "+detail))
	default:
		return nil, tool.ErrInvalidAnswer
	}
}

// Decode one action result or its nested answer. Consume each allowed key
// once so a second outcome or selected ID can't overwrite the first.
func decodeFields(data []byte, fields map[string]any) bool {
	if !utf8.Valid(data) || !json.Valid(data) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return false
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil || d.Decode(fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	return true
}
