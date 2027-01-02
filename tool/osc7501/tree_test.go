package osc7501_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

func (term *terminal) reporter(t *testing.T) *osc7501.Reporter {
	t.Helper()
	r, err := osc7501.NewTreeReporter(term, "tyse-hugo", "book")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Err(); err != nil {
			t.Errorf("terminal delivery failed: %v", err)
		}
	})
	return r
}

func (term *terminal) build(t *testing.T) *tool.Operation {
	t.Helper()
	return tool.Start(term.reporter(t), "Build")
}

func (term *terminal) expect(t *testing.T, id, state, message, progress string) {
	t.Helper()
	s := term.records[id]
	if s.state != state || s.message != message || s.progress != progress {
		t.Fatalf("%q = %+v, want state %q, message %q, progress %q", id, s, state, message, progress)
	}
}

func (term *terminal) expectIDs(t *testing.T, ids ...string) {
	t.Helper()
	if len(term.records) != len(ids) {
		t.Fatalf("want IDs %v, got\n%s", ids, term)
	}
	for _, id := range ids {
		if _, ok := term.records[id]; !ok {
			t.Fatalf("missing %q in\n%s", id, term)
		}
	}
}

// Check delivery order as well as the resulting collection of records.
func (term *terminal) expectChanges(t *testing.T, since int, want ...string) {
	t.Helper()
	var got []string
	for _, s := range term.history[since:] {
		got = append(got, s.state+" "+s.id)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("changes = %q, want %q", got, want)
	}
}

func TestTreeConstruction(t *testing.T) {
	t.Run("O4.B.1_named_root", func(t *testing.T) {
		var term terminal
		r := term.reporter(t)
		term.expectChanges(t, 0)
		build := tool.Start(r, "Build")
		term.expectChanges(t, 0, "clear book", "working book")
		term.expectIDs(t, "book")
		term.expect(t, "book", "working", "Build", "")
		build.Finish(nil)
	})

	t.Run("O4.B.2_child", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Typesetting")
		term.expectIDs(t, "book", "book/1")
		term.expect(t, "book/1", "working", "Typesetting", "")
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.3_grandchild", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Typesetting")
		fonts := render.Child("Fonts")
		term.expectIDs(t, "book", "book/1", "book/1/1")
		term.expect(t, "book/1/1", "working", "Fonts", "")
		fonts.Finish(nil)
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.4_local_numbering", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		build.Child("Prepare").Finish(nil)
		render := build.Child("Render")
		render.Child("Fonts").Finish(nil)
		render.Child("Layout").Finish(nil)
		build.Child("Validate").Finish(nil)
		term.expectIDs(t, "book", "book/1", "book/2", "book/2/1", "book/2/2", "book/3")
		term.expect(t, "book/2/2", "done", "Layout completed", "")
		term.expect(t, "book/3", "done", "Validate completed", "")
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.5_repeated_names", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		a, b := build.Child("PDF"), build.Child("PDF")
		a.Finish(nil)
		term.expect(t, "book/1", "done", "PDF completed", "")
		term.expect(t, "book/2", "working", "PDF", "")
		b.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.6_unrelated_root", func(t *testing.T) {
		var term terminal
		r := term.reporter(t)
		build := tool.Start(r, "Build")
		before := len(term.history)
		other := tool.Start(r, "Other")
		other.Child("Render").Finish(nil)
		other.Finish(nil)
		term.expectChanges(t, before)
		build.Finish(nil)
	})

	t.Run("O4.B.7_orphans", func(t *testing.T) {
		var term terminal
		r := term.reporter(t)
		orphan := tool.Event{Operation: 12, Parent: 11, Payload: tool.Started{Name: "Orphan"}}
		r.Observe(orphan)
		term.expectChanges(t, 0)
		r.Observe(tool.Event{Operation: 1, Payload: tool.Started{Name: "Build"}})
		r.Observe(orphan)
		r.Observe(tool.Event{Operation: 1, Parent: 11, Payload: tool.PhaseChanged{Message: "Wrong parent"}})
		term.expectChanges(t, 0, "clear book", "working book")
	})
}

func TestTreeActivity(t *testing.T) {
	t.Run("O4.B.8_interleaved_siblings", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		a, b := build.Child("Render"), build.Child("Render")
		a.Progress(1, 4, "pages")
		b.Progress(3, 4, "pages")
		a.Progress(2, 4, "pages")
		term.expect(t, "book/1", "working", "Render", "50")
		term.expect(t, "book/2", "working", "Render", "75")
		a.Finish(nil)
		b.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.9_independent_phases", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		build.Phase("publish", "Publishing")
		build.Progress(1, 2, "documents")
		render := build.Child("Render")
		render.Progress(1, 4, "pages")
		render.Phase("write", "Writing PDF")
		term.expect(t, "book/1", "working", "Writing PDF", "")
		term.expect(t, "book", "working", "Publishing", "50")
		render.Count(12, "bytes")
		term.expect(t, "book/1", "working", "Writing PDF — 12 bytes", "")
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.10_identical_sibling_progress", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		a, b := build.Child("Render"), build.Child("Render")
		before := len(term.history)
		a.Progress(1, 4, "pages")
		b.Progress(1, 4, "pages")
		term.expectChanges(t, before, "working book/1", "working book/2")
		a.Finish(nil)
		b.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.11_per_node_deduplication", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Render")
		render.Progress(101, 1000, "pages")
		build.Count(1, "documents")
		before := len(term.history)
		render.Progress(109, 1000, "pages")
		term.expectChanges(t, before)
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.12_full_progress", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Render")
		render.Progress(2, 2, "pages")
		term.expect(t, "book/1", "working", "Render", "100")
		term.expect(t, "book", "working", "Build", "")
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.13_publication", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Render")
		before := len(term.history)
		render.Published(tool.Artifact{Role: "rendered-pdf", Path: "staging/book.pdf"})
		term.expectChanges(t, before)
		render.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.14_diagnostics_and_readiness", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		server := build.Child("Preview")
		before := len(term.history)
		server.Diagnostic(tool.Diagnostic{Severity: tool.SeverityError, Message: "Private details"})
		server.Ready(tool.Endpoint{Name: "preview", URL: "http://localhost/private"})
		term.expectChanges(t, before)
		server.Finish(nil)
		build.Finish(nil)
	})
}

func TestTreeOutcomes(t *testing.T) {
	failure := errors.New("validation failed")
	for _, tc := range []struct {
		name, state, message string
		err                  error
	}{
		{"O4.B.15_success", "done", "Render completed", nil},
		{"O4.B.16_failure", "error", "Render failed", failure},
		{"O4.B.17_cancelled", "idle", "Render cancelled", context.Canceled},
		{"O4.B.18_timeout", "error", "Render timed out", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var term terminal
			build := term.build(t)
			render := build.Child("Render")
			render.Progress(1, 2, "pages")
			render.Finish(tc.err)
			build.Phase("verify", "Checking result")
			term.expect(t, "book/1", tc.state, tc.message, "")
			term.expect(t, "book", "working", "Checking result", "")
			build.Finish(tc.err)
			term.expectIDs(t, "book")
		})
	}

	t.Run("O4.B.19_recovery", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		build.Child("Project fonts").Finish(errors.New("no match"))
		build.Child("System fonts").Finish(nil)
		term.expect(t, "book/1", "error", "Project fonts failed", "")
		build.Finish(nil)
		term.expectIDs(t, "book")
		term.expect(t, "book", "done", "Build completed", "")
	})

	t.Run("O4.B.20_rejected_output", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		build.Child("Render").Finish(nil)
		build.Finish(failure)
		term.expectIDs(t, "book")
		term.expect(t, "book", "error", "Build failed", "")
	})
}

func TestTreeCleanup(t *testing.T) {
	t.Run("O4.B.21_intermediate_finish", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		left, right := build.Child("Left"), build.Child("Right")
		left.Child("Fonts").Finish(nil)
		right.Child("Layout").Finish(nil)
		before := len(term.history)
		left.Finish(nil)
		term.expectChanges(t, before, "clear book/1/1", "done book/1")
		term.expectIDs(t, "book", "book/1", "book/2", "book/2/1")
		right.Finish(nil)
		build.Finish(nil)
	})

	t.Run("O4.B.22_root_finish", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		build.Child("Prepare").Finish(nil)
		build.Child("Render").Finish(nil)
		before := len(term.history)
		build.Finish(nil)
		term.expectChanges(t, before, "clear book/1", "clear book/2", "done book")
		term.expectIDs(t, "book")
	})

	t.Run("O4.B.23_early_finish", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		render := build.Child("Render")
		layout := render.Child("Layout")
		before := len(term.history)
		build.Finish(context.Canceled)
		term.expectChanges(t, before, "clear book/1", "idle book")
		term.expectIDs(t, "book")
		layout.Finish(nil)
		render.Finish(nil)
		term.expectChanges(t, before, "clear book/1", "idle book")
	})

	t.Run("O4.B.24_late_descendants", func(t *testing.T) {
		var term terminal
		r := term.reporter(t)
		build := tool.Start(r, "Build")
		render := build.Child("Render")
		layout := render.Child("Layout")
		page := layout.Child("Page")
		render.Finish(nil)
		before := len(term.history)
		page.Count(5, "lines")
		page.Child("Line").Finish(nil)
		page.Finish(nil)
		layout.Finish(nil)
		r.Observe(tool.Event{Operation: render.ID(), Parent: build.ID(), Payload: tool.Progress{Done: 1}})
		term.expectChanges(t, before)
		term.expectIDs(t, "book", "book/1")
		build.Child("Validate").Finish(nil)
		term.expect(t, "book/2", "done", "Validate completed", "")
		build.Finish(nil)
	})

	t.Run("O4.B.25_repeated_invocation", func(t *testing.T) {
		var term terminal
		previous := term.build(t)
		previous.Child("Stale").Child("Old").Finish(nil)
		// Simulate a command exiting without a final report.
		before := len(term.history)
		next := term.reporter(t)
		term.expectChanges(t, before)
		build := tool.Start(next, "Rebuild")
		term.expectChanges(t, before, "clear book", "working book")
		term.expectIDs(t, "book")
		build.Child("Fresh").Finish(nil)
		term.expect(t, "book/1", "done", "Fresh completed", "")
		build.Finish(nil)
	})
}
