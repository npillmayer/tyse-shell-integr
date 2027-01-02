package osc7501_test

import (
	"errors"
	"fmt"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

// The Hugo adapter owns the book branch. Here a simulated terminal receives
// the OSC bytes and prints snapshots of the records it would retain.
func ExampleNewTreeReporter() {
	var term terminal
	status, err := osc7501.NewTreeReporter(&term, "tyse-hugo", "book")
	if err != nil {
		panic(err)
	}
	build := tool.Start(status, "Building book")
	build.Child("Preparing HTML").Finish(nil)

	render := build.Child("Typesetting")
	render.Child("Resolving fonts").Finish(nil)
	render.Phase("paint", "Painting pages")
	render.Progress(17, 84, "pages")
	fmt.Println(&term)

	render.Published(tool.Artifact{Role: "rendered-pdf", Path: "staging/book.pdf"})
	render.Finish(nil) // Retires the font lookup.
	validate := build.Child("Validating PDF")
	fmt.Println()
	fmt.Println(&term)

	validate.Finish(nil)
	build.Published(tool.Artifact{Role: "publication-pdf", ID: "revision-42"})
	build.Finish(nil) // Only the final build record remains.
	fmt.Println()
	fmt.Println(&term)
	// Output:
	// book  working  Building book
	// book/1  done  Preparing HTML completed
	// book/2  working  Painting pages  20%
	// book/2/1  done  Resolving fonts completed
	//
	// book  working  Building book
	// book/1  done  Preparing HTML completed
	// book/2  done  Typesetting completed
	// book/3  working  Validating PDF
	//
	// book  done  Building book completed
}

// Two documents can be in progress at once. Deliver their observations
// serially. Even identical names and phase messages have independent IDs.
func ExampleNewTreeReporter_documents() {
	var term terminal
	status, err := osc7501.NewTreeReporter(&term, "tyse", "proofs")
	if err != nil {
		panic(err)
	}
	proofs := tool.Start(status, "Rendering proofs")
	left := proofs.Child("Typesetting")
	right := proofs.Child("Typesetting")
	left.Progress(1, 4, "pages")
	right.Progress(6, 8, "pages")
	fmt.Println(&term)

	right.Finish(nil)
	left.Progress(2, 4, "pages")
	fmt.Println()
	fmt.Println(&term)
	left.Finish(nil)
	proofs.Finish(nil)
	// Output:
	// proofs  working  Rendering proofs
	// proofs/1  working  Typesetting  25%
	// proofs/2  working  Typesetting  75%
	//
	// proofs  working  Rendering proofs
	// proofs/1  working  Typesetting  50%
	// proofs/2  done  Typesetting completed
}

// A failed lookup can be followed by a successful fallback. The parent
// supplies the result of the overall search.
func ExampleNewTreeReporter_fontFallback() {
	var term terminal
	status, err := osc7501.NewTreeReporter(&term, "fontfind", "fonts")
	if err != nil {
		panic(err)
	}
	search := tool.Start(status, "Resolving fonts")
	lookup := func(catalog string, matches int) error {
		op := search.Child(catalog)
		var err error
		if matches == 0 {
			err = errors.New("no matching font")
		}
		op.Finish(err)
		return err
	}

	err = lookup("Project fonts", 0)
	if err != nil {
		err = lookup("System fonts", 1)
	}
	fmt.Println(&term)
	search.Finish(err)
	fmt.Println()
	fmt.Println(&term)
	// Output:
	// fonts  working  Resolving fonts
	// fonts/1  error  Project fonts failed
	// fonts/2  done  System fonts completed
	//
	// fonts  done  Resolving fonts completed
}

// Send the same observations to two simulated terminals. The application
// needs no changes to switch between the two views.
func ExampleNewTreeReporter_flatAndTree() {
	var flatTerm, treeTerm terminal
	flat, err := osc7501.NewReporter(&flatTerm, "tyse-hugo")
	if err != nil {
		panic(err)
	}
	tree, err := osc7501.NewTreeReporter(&treeTerm, "tyse-hugo", "book")
	if err != nil {
		panic(err)
	}
	build := tool.Start(tool.MultiObserver(flat, tree), "Building book")
	render := build.Child("Typesetting")
	render.Progress(1, 4, "pages")

	fmt.Println("Flat")
	fmt.Println(&flatTerm)
	fmt.Println("Tree")
	fmt.Println(&treeTerm)
	render.Finish(nil)
	build.Finish(nil)
	// Output:
	// Flat
	// (default)  working  Building book
	// Tree
	// book  working  Building book
	// book/1  working  Typesetting  25%
}
