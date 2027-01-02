package osc7501

import (
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var validSegment = regexp.MustCompile(`^[A-Za-z0-9_.+-]{1,32}$`)

const (
	maxTitle      = 192  // decoded UTF-8 bytes
	maxMessage    = 2048 // decoded UTF-8 bytes
	indeterminate = -1   // zero is a measured percentage
)

type record struct {
	id       string
	title    string
	state    string
	message  string
	progress int
}

// Each report replaces the entire addressed record, including its title.
// With 256 bytes of encoded title and 2732 of message the complete frame
// still fits the 4096-byte protocol cap.
func (s record) encode(app string) []byte {
	frame := []byte("\x1b]7501;state=" + s.state + ":app=" + app)
	if s.id != "" {
		frame = append(frame, ":id="...)
		frame = append(frame, s.id...)
		frame = append(frame, ":title="...)
		frame = base64.StdEncoding.AppendEncode(frame, []byte(s.title))
	}
	if s.progress != indeterminate {
		frame = append(frame, ":progress="...)
		frame = strconv.AppendInt(frame, int64(s.progress), 10)
	}
	frame = append(frame, ":msg="...)
	frame = base64.StdEncoding.AppendEncode(frame, []byte(s.message))
	return append(frame, '\x1b', '\\')
}

// Only named branches are cleared. An unqualified clear would remove
// every record on the terminal, including those owned by other programs.
func clearFrame(id string) []byte {
	return []byte("\x1b]7501;state=clear:id=" + id + "\x1b\\")
}

// Bound both the retained text and the encoded report. Ranging over a string
// also replaces malformed UTF-8 with the Unicode replacement character.
func singleLine(s string) string {
	var b strings.Builder
	b.Grow(min(len(s), maxMessage))
	for _, ch := range s {
		if unicode.IsControl(ch) || ch == '\u2028' || ch == '\u2029' {
			ch = ' '
		}
		if b.Len()+utf8.RuneLen(ch) > maxMessage {
			break
		}
		b.WriteRune(ch)
	}
	return strings.TrimSpace(b.String())
}

// Clip already normalized text at a UTF-8 boundary.
func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return strings.TrimSpace(text[:limit])
}

// Shorten the label first so a changing count or outcome remains visible.
func withDetail(label, detail string) string {
	room := maxMessage - len(detail) - 1
	if room <= 0 {
		return detail
	}
	return strings.TrimSpace(clip(label, room) + " " + detail)
}
