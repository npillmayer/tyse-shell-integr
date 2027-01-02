package tool_test

import (
	"fmt"
	"strings"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// A console observer can show activity before a total is available.
// A command can direct these messages to stderr to keep stdout for results.
func ExampleObserverFunc() {
	console := tool.ObserverFunc(func(event tool.Event) {
		switch e := event.Payload.(type) {
		case tool.PhaseChanged:
			fmt.Println(e.Message)
		case tool.Progress:
			if e.Total == 0 {
				fmt.Printf("%d %s\n", e.Done, e.Unit)
			} else {
				fmt.Printf("%d of %d %s\n", e.Done, e.Total, e.Unit)
			}
		}
	})

	op := tool.Start(console, "fontfind")
	op.Phase("search", "Searching catalogs")
	op.Count(3, "catalogs")
	op.Phase("collect", "Collecting fonts")
	op.Progress(2, 4, "fonts")
	op.Progress(4, 4, "fonts")
	op.Finish(nil)
	// Output:
	// Searching catalogs
	// 3 catalogs
	// Collecting fonts
	// 2 of 4 fonts
	// 4 of 4 fonts
}

// Record events for later inspection while a second observer tracks progress.
func ExampleMultiObserver() {
	var events []tool.Event
	record := tool.ObserverFunc(func(event tool.Event) {
		events = append(events, event)
	})
	var painted int64
	track := tool.ObserverFunc(func(event tool.Event) {
		if p, ok := event.Payload.(tool.Progress); ok && p.Phase == "paint" {
			painted = p.Done
		}
	})

	op := tool.Start(tool.MultiObserver(record, track), "typeset")
	op.Phase("paint", "Painting pages")
	op.Count(2, "pages")
	op.Finish(nil)

	fmt.Println("Events recorded:", len(events))
	fmt.Println("Pages painted:", painted)
	// Output:
	// Events recorded: 4
	// Pages painted: 2
}

// A simulated typesetter reports success only after the PDF is written.
// Deferring a closure lets Finish see the final error, even on an early return.
func ExampleOperation() {
	typeset := func(observer tool.Observer, writePDF func() error) (err error) {
		op := tool.Start(observer, "typeset")
		defer func() { op.Finish(err) }()

		op.Phase("paginate", "Computing page layout")
		pages := []string{"Title", "Chapter one"} // selected pages
		op.Phase("paint", "Painting pages")
		for i := range pages {
			// Report each page after painting it successfully.
			op.Progress(int64(i+1), int64(len(pages)), "pages")
		}
		op.Phase("write", "Writing PDF")
		return writePDF()
	}

	var phases []string
	observer := tool.ObserverFunc(func(event tool.Event) {
		switch e := event.Payload.(type) {
		case tool.PhaseChanged:
			phases = append(phases, e.Key)
		case tool.Finished:
			fmt.Println(strings.Join(phases, " -> "))
			fmt.Println("Succeeded:", e.Outcome == tool.Succeeded)
		}
	})
	err := typeset(observer, func() error { return fmt.Errorf("disk full") })
	fmt.Println("Application error:", err)
	// Output:
	// paginate -> paint -> write
	// Succeeded: false
	// Application error: disk full
}
