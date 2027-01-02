// Command statusdemo drives the O4 observers with a simulated publication.
// Status goes only to stderr. Plain stdout markers let an observer take a
// snapshot after the terminal has processed the preceding status bytes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

func main() {
	mode := flag.String("mode", "off", "reporting: off, flat or tree")
	outcome := flag.String("outcome", "success", "success, failed, cancelled or timeout")
	scenario := flag.String("scenario", "publication", "publication or siblings")
	delay := flag.Duration("delay", 5*time.Second, "pause after each checkpoint")
	gate := flag.String("gate", "", "check.sh only: wait for release files here instead of sleeping")
	flag.Parse()
	if flag.NArg() != 0 || *delay < 0 || (*scenario != "publication" && *scenario != "siblings") {
		flag.Usage()
		os.Exit(2)
	}
	result, code := outcomeFor(*outcome)
	if code == 2 {
		fmt.Fprintln(os.Stderr, result)
		os.Exit(code)
	}

	r, err := reporter(*mode, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var observer tool.Observer
	if r != nil {
		info, err := os.Stderr.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			fmt.Fprintln(os.Stderr, "statusdemo: run flat or tree with stderr connected to a terminal")
			os.Exit(2)
		}
		observer = r
	}

	pause := func(id, label string) error {
		if r != nil && r.Err() != nil {
			return r.Err()
		}
		fmt.Printf("O5 %s  %s\n", id, label)
		if *gate != "" {
			return waitForRelease(filepath.Join(*gate, id+".release"), 30*time.Second)
		}
		time.Sleep(*delay)
		return nil
	}
	if err := demonstrate(observer, *scenario, result, pause); err != nil {
		fmt.Fprintln(os.Stderr, "statusdemo:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func reporter(mode string, w io.Writer) (*osc7501.Reporter, error) {
	switch mode {
	case "off":
		return nil, nil
	case "flat":
		return osc7501.NewReporter(w, "tyse-hugo")
	case "tree":
		return osc7501.NewTreeReporter(w, "tyse-hugo", "book")
	default:
		return nil, fmt.Errorf("unknown mode %q", mode)
	}
}

// Use a different exit status for a deliberately unsuccessful build and
// for a harness error (2). Cancellation and timeout are simulated.
func outcomeFor(name string) (error, int) {
	switch name {
	case "success":
		return nil, 0
	case "failed":
		return errors.New("validation failed"), 1
	case "cancelled":
		return context.Canceled, 130
	case "timeout":
		return context.DeadlineExceeded, 124
	default:
		return fmt.Errorf("unknown outcome %q", name), 2
	}
}

// The driver releases the demo without typing into its terminal, which
// could acknowledge a completed status. Bound the wait if the driver dies.
func waitForRelease(path string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		if _, err := os.Stat(path); err == nil || !os.IsNotExist(err) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for %s", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type checkpoint func(id, label string) error

func demonstrate(observer tool.Observer, scenario string, result error, pause checkpoint) error {
	if err := pause("A0", "Before reporting"); err != nil {
		return err
	}
	build := tool.Start(observer, "Building book")
	if err := pause("A1", "Build started"); err != nil {
		return err
	}
	if scenario == "siblings" {
		return siblings(build, result, pause)
	}
	return publication(build, result, pause)
}

func publication(build *tool.Operation, result error, pause checkpoint) error {
	build.Phase("prepare", "Preparing HTML")
	if err := pause("A2", "Preparing input"); err != nil {
		return err
	}
	build.Progress(1, 4, "documents")
	if err := pause("A3", "One document"); err != nil {
		return err
	}
	build.Progress(2, 4, "documents")
	if err := pause("A4", "Two documents"); err != nil {
		return err
	}
	build.Child("Preparing HTML").Finish(nil)
	if err := pause("B2", "Preparation completed"); err != nil {
		return err
	}

	build.Phase("fonts", "Discovering fonts")
	if err := pause("A5", "Unknown total"); err != nil {
		return err
	}
	render := build.Child("Typesetting")
	fonts := render.Child("Resolving fonts")
	if err := pause("B3", "Nested lookup"); err != nil {
		return err
	}
	fonts.Child("Project fonts").Finish(errors.New("no project match"))
	system := fonts.Child("System fonts")
	if err := pause("B4", "Recoverable failure"); err != nil {
		return err
	}
	system.Finish(nil)
	fonts.Finish(nil)
	if err := pause("B5", "Fallback succeeded"); err != nil {
		return err
	}
	build.Count(147, "fonts")
	if err := pause("A6", "Font count"); err != nil {
		return err
	}

	build.Phase("paint", "Painting pages")
	if err := pause("A7", "Beginning painting"); err != nil {
		return err
	}
	render.Phase("paint", "Painting pages")
	render.Progress(36, 84, "pages")
	if err := pause("B6", "Only the renderer has a percentage"); err != nil {
		return err
	}
	render.Progress(84, 84, "pages")
	build.Progress(84, 84, "pages")
	if err := pause("A8", "All pages painted"); err != nil {
		return err
	}
	render.Phase("write", "Writing PDF")
	build.Phase("write", "Writing PDF")
	if err := pause("A9", "Writing output"); err != nil {
		return err
	}
	render.Published(tool.Artifact{Role: "rendered-pdf", Path: "staging/book.pdf"})
	render.Finish(nil)
	validate := build.Child("Validating PDF")
	if err := pause("B7", "Validating the staged PDF"); err != nil {
		return err
	}
	validate.Finish(result)
	build.Finish(result)
	return pause("A10", "Final result before process exit")
}

func siblings(build *tool.Operation, result error, pause checkpoint) error {
	left, right := build.Child("Typesetting"), build.Child("Typesetting")
	left.Progress(25, 100, "pages")
	right.Progress(75, 100, "pages")
	if err := pause("S1", "Two documents"); err != nil {
		return err
	}
	left.Progress(35, 100, "pages")
	if err := pause("S2", "First document advanced"); err != nil {
		return err
	}
	right.Progress(80, 100, "pages")
	if err := pause("S3", "Second document advanced"); err != nil {
		return err
	}
	build.Phase("compare", "Comparing proofs")
	if err := pause("S4", "Parent updated last"); err != nil {
		return err
	}
	build.Finish(result)
	if err := pause("S5", "Parent finished early"); err != nil {
		return err
	}
	left.Progress(45, 100, "pages")
	right.Finish(nil)
	left.Finish(nil)
	return pause("A10", "Late child reports after parent finish")
}
