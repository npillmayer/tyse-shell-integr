package osc7501_test

import (
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// terminal accepts one complete OSC 7501 frame per Write. It knows only the
// subset emitted by the two reporters and has no access to the Go events.
type terminal struct {
	records map[string]status
	history []status
}

type status struct {
	id, state, app, title, message, progress string
}

func (term *terminal) Write(p []byte) (int, error) {
	s, err := decodeStatus(p)
	if err != nil {
		return 0, err
	}
	term.history = append(term.history, s)
	if term.records == nil {
		term.records = make(map[string]status)
	}
	if s.state == "clear" {
		for id := range term.records {
			if id == s.id || strings.HasPrefix(id, s.id+"/") {
				delete(term.records, id)
			}
		}
	} else {
		term.records[s.id] = s // Replace the whole record, including omitted fields.
	}
	return len(p), nil
}

func decodeStatus(p []byte) (status, error) {
	body, start := strings.CutPrefix(string(p), "\x1b]7501;")
	body, end := strings.CutSuffix(body, "\x1b\\")
	if !start || !end || len(p) > 4096 {
		return status{}, fmt.Errorf("invalid frame %q", p)
	}
	fields := make(map[string]string)
	for pair := range strings.SplitSeq(body, ":") {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || value == "" || fields[key] != "" {
			return status{}, fmt.Errorf("invalid or duplicate field %q", pair)
		}
		fields[key] = value
	}
	s := status{id: fields["id"], state: fields["state"], app: fields["app"], progress: fields["progress"]}
	if s.state == "clear" {
		if s.id == "" || len(fields) != 2 {
			return status{}, fmt.Errorf("expected a scoped clear, got %q", body)
		}
		return s, nil
	}
	if s.app == "" || (s.id == "") != (fields["title"] == "") {
		return status{}, fmt.Errorf("incomplete record %q", body)
	}
	if s.progress != "" {
		n, err := strconv.Atoi(s.progress)
		if s.state != "working" || err != nil || n < 0 || n > 100 {
			return status{}, fmt.Errorf("invalid progress %q", body)
		}
	}
	var err error
	if s.id != "" {
		if s.title, err = decodeText(fields["title"], 192); err != nil {
			return status{}, err
		}
	}
	s.message, err = decodeText(fields["msg"], 2048)
	return s, err
}

func decodeText(encoded string, limit int) (string, error) {
	text, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(text) == 0 || len(text) > limit || !utf8.Valid(text) ||
		strings.ContainsAny(encoded, "\r\n") || strings.IndexFunc(string(text), unicode.IsControl) >= 0 {
		return "", fmt.Errorf("invalid encoded text %q", encoded)
	}
	return string(text), nil
}

// A deterministic view of the records currently on the simulated terminal.
func (term *terminal) String() string {
	var lines []string
	for _, id := range slices.Sorted(maps.Keys(term.records)) {
		s := term.records[id]
		label := id
		if label == "" {
			label = "(default)"
		}
		line := label + "  " + s.state + "  " + s.message
		if s.progress != "" {
			line += "  " + s.progress + "%"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
