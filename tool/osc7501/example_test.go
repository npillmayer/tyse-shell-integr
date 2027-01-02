package osc7501_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

// Capture a TySE render in memory. Decode the messages to show the
// transition from painting pages to writing the PDF.
func ExampleReporter_typesetting() {
	var terminal bytes.Buffer
	status, err := osc7501.NewReporter(&terminal, "tyse")
	if err != nil {
		panic(err)
	}
	op := tool.Start(status, "Typesetting")
	op.Phase("paginate", "Computing page layout")
	op.Phase("paint", "Painting pages")
	for page := int64(1); page <= 4; page++ {
		op.Progress(page, 4, "pages")
	}
	op.Phase("write", "Writing PDF")
	op.Published(tool.Artifact{
		Role: "rendered-pdf", MediaType: "application/pdf", Path: "book.pdf",
	})
	op.Finish(nil)

	for _, line := range reports(terminal.String()) {
		fmt.Println(line)
	}
	// Output:
	// working:app=tyse Typesetting
	// working:app=tyse Computing page layout
	// working:app=tyse Painting pages
	// working:app=tyse:progress=25 Painting pages
	// working:app=tyse:progress=50 Painting pages
	// working:app=tyse:progress=75 Painting pages
	// working:app=tyse:progress=100 Painting pages
	// working:app=tyse Writing PDF
	// done:app=tyse Typesetting completed
}

// Font discovery can report a count before it knows the total. Skipping an
// invalid font leaves the scan running.
func ExampleReporter_fontDiscovery() {
	var terminal bytes.Buffer
	status, err := osc7501.NewReporter(&terminal, "fontfind")
	if err != nil {
		panic(err)
	}
	op := tool.Start(status, "Font discovery")
	op.Phase("scan", "Scanning system fonts")
	op.Count(127, "fonts")
	op.Diagnostic(tool.Diagnostic{
		Severity: tool.SeverityWarning,
		Code:     "font.invalid",
		Message:  "An invalid font file was skipped.",
	})
	op.Count(284, "fonts")
	op.Finish(nil)

	for _, line := range reports(terminal.String()) {
		fmt.Println(line)
	}
	// Output:
	// working:app=fontfind Font discovery
	// working:app=fontfind Scanning system fonts
	// working:app=fontfind Scanning system fonts — 127 fonts
	// working:app=fontfind Scanning system fonts — 284 fonts
	// done:app=fontfind Font discovery completed
}

// The command selects an optional terminal writer. The typesetter receives
// the same Observer interface whether or not terminal reporting is enabled.
func ExampleNewReporter() {
	observers := func(terminal io.Writer) tool.Observer {
		console := tool.ObserverFunc(func(e tool.Event) {
			if d, ok := e.Payload.(tool.Diagnostic); ok {
				fmt.Println(d.Code, d.Message)
			}
		})
		if terminal == nil {
			return console
		}
		status, err := osc7501.NewReporter(terminal, "tyse")
		if err != nil {
			return console
		}
		return tool.MultiObserver(console, status)
	}

	typeset := func(observer tool.Observer) (err error) {
		op := tool.Start(observer, "Typesetting")
		defer func() { op.Finish(err) }()
		op.Diagnostic(tool.Diagnostic{
			Severity: tool.SeverityWarning,
			Code:     "layout.overflow",
			Message:  "Heading exceeds the frame.",
		})
		return nil
	}

	fmt.Println("Console only")
	typeset(observers(nil))

	fmt.Println("Console and terminal status")
	var terminal bytes.Buffer
	typeset(observers(&terminal))
	for _, line := range reports(terminal.String()) {
		fmt.Println(line)
	}
	// Output:
	// Console only
	// layout.overflow Heading exceeds the frame.
	// Console and terminal status
	// layout.overflow Heading exceeds the frame.
	// working:app=tyse Typesetting
	// done:app=tyse Typesetting completed
}

// Inspect one complete report without writing control bytes to a terminal.
func ExampleReporter_wireFormat() {
	var output bytes.Buffer
	status, err := osc7501.NewReporter(&output, "tyse")
	if err != nil {
		panic(err)
	}
	op := tool.Start(status, "Typesetting")
	op.Phase("paint", "Painting pages")
	before := output.Len()
	op.Progress(3, 4, "pages")
	fmt.Printf("%q\n", output.Bytes()[before:])
	op.Finish(nil)
	fmt.Println("Delivery error:", status.Err())
	// Output:
	// "\x1b]7501;state=working:app=tyse:progress=75:msg=UGFpbnRpbmcgcGFnZXM=\x1b\\"
	// Delivery error: <nil>
}

// Read the reporter's wire format for the tests and examples only. Keep the
// complete header visible and decode just the human-readable message.
func reports(wire string) []string {
	var lines []string
	for wire != "" {
		frame, rest, end := strings.Cut(wire, "\x1b\\")
		body, start := strings.CutPrefix(frame, "\x1b]7501;state=")
		header, encoded, msg := strings.Cut(body, ":msg=")
		text, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if !start || !end || !msg || err != nil || len(frame)+2 > 4096 ||
			len(text) > 2048 || strings.ContainsAny(encoded, "\r\n") {
			panic(fmt.Sprintf("invalid OSC 7501 report %q", frame))
		}
		lines = append(lines, header+" "+string(text))
		wire = rest
	}
	return lines
}
