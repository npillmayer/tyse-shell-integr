package tool_test

import (
	"errors"
	"fmt"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// A font finder publishes a usable mapping before cleanup fails.
// The caller retains the cleanup error and the observer sees both facts.
func ExampleDiagnostic_fontCollection() {
	collect := func(observer tool.Observer) (err error) {
		op := tool.Start(observer, "collect")
		defer func() { op.Finish(err) }()

		op.Phase("resolve", "Resolving fonts")
		op.Diagnostic(tool.Diagnostic{
			Severity: tool.SeverityWarning,
			Code:     "font.substitution",
			Message:  "Using the approved substitute for the body font.",
		})
		// Simulate a successful replacement of the mapping file.
		op.Published(tool.Artifact{
			Role: "font-mapping", MediaType: "application/yaml", Path: "fonts.yaml",
		})
		op.Phase("cleanup", "Removing obsolete files")
		return errors.New("could not remove an obsolete font")
	}

	var mapping string
	report := tool.ObserverFunc(func(e tool.Event) {
		switch p := e.Payload.(type) {
		case tool.Diagnostic:
			fmt.Printf("[%s] %s\n", p.Code, p.Message)
		case tool.Published:
			if p.Artifact.Role == "font-mapping" {
				mapping = p.Artifact.Path
			}
		case tool.Finished:
			fmt.Println("Collection failed:", p.Outcome == tool.Failed)
		}
	})
	err := collect(report)
	fmt.Println("Cause:", err)
	fmt.Println("Published mapping:", mapping)
	// Output:
	// [font.substitution] Using the approved substitute for the body font.
	// Collection failed: true
	// Cause: could not remove an obsolete font
	// Published mapping: fonts.yaml
}

// A simulated TySE render combines phase-aware diagnostics with measured
// progress. The console chooses how to display the source reference.
func ExampleOperation_Diagnostic() {
	console := tool.ObserverFunc(func(e tool.Event) {
		switch p := e.Payload.(type) {
		case tool.Diagnostic:
			loc := p.Location
			fmt.Printf("%s:%d:%d [%s] %s\n", loc.Source, loc.Line, loc.Column, p.Phase, p.Message)
			fmt.Println(p.Advice)
		case tool.Progress:
			fmt.Printf("Painted %d of %d %s\n", p.Done, p.Total, p.Unit)
		case tool.Published:
			fmt.Println("Wrote", p.Artifact.Path)
		}
	})

	render := tool.Start(console, "typeset")
	render.Phase("paginate", "Computing page layout")
	render.Diagnostic(tool.Diagnostic{
		Severity: tool.SeverityWarning,
		Code:     "layout.overflow",
		Message:  "The heading extends beyond the frame.",
		Location: tool.Location{Source: "chapter.html", Line: 42, Column: 5},
		Advice:   "Check the heading width.",
	})
	render.Phase("paint", "Painting pages")
	render.Progress(1, 2, "pages")
	render.Progress(2, 2, "pages")
	render.Phase("write", "Writing PDF")
	// Announce the PDF only after the output file has been replaced.
	render.Published(tool.Artifact{
		Role: "rendered-pdf", MediaType: "application/pdf", Path: "book.pdf",
	})
	render.Finish(nil)
	// Output:
	// chapter.html:42:5 [paginate] The heading extends beyond the frame.
	// Check the heading width.
	// Painted 1 of 2 pages
	// Painted 2 of 2 pages
	// Wrote book.pdf
}

// A Hugo adapter can reject a rendered PDF. Only a successful validation
// and commit allow the parent to announce a new publication revision.
func ExampleOperation_Published() {
	publish := func(build *tool.Operation, validationErr error) (err error) {
		defer func() { build.Finish(err) }()

		render := build.Child("typeset")
		render.Published(tool.Artifact{
			Role: "rendered-pdf", MediaType: "application/pdf", Path: "staging/book.pdf",
		})
		render.Finish(nil)

		build.Child("validate").Finish(validationErr)
		if validationErr != nil {
			return validationErr
		}
		// Simulate committing the validated PDF as revision 42.
		build.Published(tool.Artifact{
			Role: "publication-pdf", MediaType: "application/pdf", ID: "revision-42",
		})
		return nil
	}

	selected := "revision-41"
	report := tool.ObserverFunc(func(e tool.Event) {
		if p, ok := e.Payload.(tool.Published); ok && p.Artifact.Role == "publication-pdf" {
			selected = p.Artifact.ID
		}
	})
	for _, failure := range []error{errors.New("validation failed"), nil} {
		if err := publish(tool.Start(report, "build"), failure); err != nil {
			fmt.Println(err)
		}
		fmt.Println("Selected proof:", selected)
	}
	// Output:
	// validation failed
	// Selected proof: revision-41
	// Selected proof: revision-42
}

// A simulated preview service stays available across a separate build.
// Its endpoint expires on shutdown while the selected revision survives.
func ExampleOperation_Ready() {
	var service tool.OperationID
	var url, revision string
	workspace := tool.ObserverFunc(func(e tool.Event) {
		switch p := e.Payload.(type) {
		case tool.Ready:
			if p.Endpoint.Name == "preview" {
				service, url = e.Operation, p.Endpoint.URL
			}
		case tool.Published:
			if p.Artifact.Role == "publication-pdf" {
				revision = p.Artifact.ID
			}
		case tool.Finished:
			if e.Operation == service {
				url = ""
			}
		}
	})

	server := tool.Start(workspace, "serve")
	server.Ready(tool.Endpoint{Name: "preview", URL: "http://127.0.0.1:49173/preview"})
	fmt.Printf("Ready at %s, proof available: %t\n", url, revision != "")

	build := tool.Start(workspace, "build")
	build.Published(tool.Artifact{
		Role: "publication-pdf", MediaType: "application/pdf", ID: "revision-42",
	})
	build.Finish(nil)
	fmt.Println("Viewing", revision, "at", url)

	server.Finish(nil)
	fmt.Printf("Service stopped: %t, selected proof: %s\n", url == "", revision)
	// Output:
	// Ready at http://127.0.0.1:49173/preview, proof available: false
	// Viewing revision-42 at http://127.0.0.1:49173/preview
	// Service stopped: true, selected proof: revision-42
}
