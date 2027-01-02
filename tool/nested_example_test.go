package tool_test

import (
	"errors"
	"fmt"
	"strings"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// The function doing each job finishes its own operation. The same renderer
// can also run independently with an operation supplied by tool.Start.
func ExampleOperation_Child() {
	typeset := func(op *tool.Operation, pages int) (err error) {
		defer func() { op.Finish(err) }()
		op.Phase("paginate", "Computing page layout")
		if pages == 0 {
			return errors.New("no pages")
		}
		op.Phase("paint", "Painting pages")
		for i := 1; i <= pages; i++ {
			op.Progress(int64(i), int64(pages), "pages")
		}
		return nil
	}

	build := func(observer tool.Observer) (err error) {
		book := tool.Start(observer, "build")
		defer func() { book.Finish(err) }()

		// Simulate preparation and validation around the render.
		book.Child("prepare").Finish(nil)
		book.Phase("render", "Rendering publication")
		if err := typeset(book.Child("typeset"), 2); err != nil {
			return err
		}
		book.Child("validate").Finish(nil)
		return nil
	}

	names := make(map[tool.OperationID]string)
	console := tool.ObserverFunc(func(e tool.Event) {
		switch p := e.Payload.(type) {
		case tool.Started:
			names[e.Operation] = p.Name
			fmt.Println("Starting", p.Name)
		case tool.Progress:
			fmt.Printf("%s painted %d of %d pages\n", names[e.Operation], p.Done, p.Total)
		}
	})
	if err := build(console); err != nil {
		fmt.Println(err)
	}
	// Output:
	// Starting build
	// Starting prepare
	// Starting typeset
	// typeset painted 1 of 2 pages
	// typeset painted 2 of 2 pages
	// Starting validate
}

// Reconstruct the tree from recorded events alone. Keep each parent's
// children in start order, even when siblings overlap or share a name.
func ExampleObserver_hierarchy() {
	var events []tool.Event
	record := tool.ObserverFunc(func(e tool.Event) {
		events = append(events, e)
	})

	build := tool.Start(record, "build")
	prepare := build.Child("prepare")
	prepare.Child("hugo").Finish(nil)
	prepare.Finish(nil)
	left := build.Child("typeset")
	right := build.Child("typeset")
	left.Count(12, "pages")
	left.Finish(nil)
	right.Count(8, "pages")
	right.Finish(nil)
	build.Finish(nil)

	type node struct {
		name     string
		children []*node
		progress tool.Progress
	}
	// ID zero collects the roots of the recorded operations.
	nodes := map[tool.OperationID]*node{0: {}}
	for _, e := range events {
		switch p := e.Payload.(type) {
		case tool.Started:
			n := &node{name: p.Name}
			nodes[e.Operation] = n
			parent := nodes[e.Parent]
			parent.children = append(parent.children, n)
		case tool.Progress:
			nodes[e.Operation].progress = p
		}
	}

	var show func(*node, int)
	show = func(parent *node, depth int) {
		for _, child := range parent.children {
			fmt.Print(strings.Repeat("  ", depth), child.name)
			if p := child.progress; p.Unit != "" {
				fmt.Printf(" (%d %s)", p.Done, p.Unit)
			}
			fmt.Println()
			show(child, depth+1)
		}
	}
	show(nodes[0], 0)
	// Output:
	// build
	//   prepare
	//     hugo
	//   typeset (12 pages)
	//   typeset (8 pages)
}

// An optional catalog can fail while the parent succeeds with local fonts.
func ExampleOperation_recovery() {
	names := make(map[tool.OperationID]string)
	report := tool.ObserverFunc(func(e tool.Event) {
		switch p := e.Payload.(type) {
		case tool.Started:
			names[e.Operation] = p.Name
		case tool.Finished:
			fmt.Println(names[e.Operation], "succeeded:", p.Outcome == tool.Succeeded)
		}
	})

	checkCatalog := func(op *tool.Operation, matches int) (err error) {
		defer func() { op.Finish(err) }()
		if matches == 0 {
			return errors.New("no match")
		}
		return nil
	}

	resolve := tool.Start(report, "resolve")
	err := checkCatalog(resolve.Child("project"), 0)
	if err != nil {
		err = checkCatalog(resolve.Child("system"), 1)
	}
	resolve.Finish(err)
	// Output:
	// project succeeded: false
	// system succeeded: true
	// resolve succeeded: true
}
