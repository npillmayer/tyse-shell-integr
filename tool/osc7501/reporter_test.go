package osc7501_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

func TestActivity(t *testing.T) {
	const start = "working:app=tyse Render"
	const paint = "working:app=tyse Painting pages"

	t.Run("O4.B1_start", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		check(t, &out, start)
		op.Finish(nil)
	})

	t.Run("O4.B2_phase_resets_progress", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Phase("paint", "Painting pages")
		op.Progress(1, 4, "pages")
		op.Phase("write", "Writing PDF")
		check(t, &out, start, paint, "working:app=tyse:progress=25 Painting pages", "working:app=tyse Writing PDF")
		op.Finish(nil)
	})

	t.Run("O4.B3_measured", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Phase("paint", "Painting pages")
		op.Progress(17, 84, "pages")
		op.Progress(18, 84, "pages")
		check(t, &out, start, paint, "working:app=tyse:progress=20 Painting pages", "working:app=tyse:progress=21 Painting pages")
		op.Finish(nil)
	})

	t.Run("O4.B4_unknown_total", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Phase("paint", "Painting pages")
		op.Progress(5, 10, "pages")
		op.Count(6, "pages")
		op.Count(7, "pages")
		op.Progress(8, 10, "pages")
		check(t, &out, start, paint, "working:app=tyse:progress=50 Painting pages",
			paint+" — 6 pages", paint+" — 7 pages", "working:app=tyse:progress=80 Painting pages")
		op.Finish(nil)
	})

	t.Run("O4.B5_invalid_and_large_quantities", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Progress(math.MaxInt64-1, math.MaxInt64, "bytes")
		op.Progress(3, 2, "pages")
		op.Progress(1, -2, "pages")
		op.Progress(-1, 2, "pages")
		op.Count(-1, "pages")
		op.Progress(math.MaxInt64, math.MaxInt64, "bytes")
		check(t, &out, start, "working:app=tyse:progress=99 Render", start, "working:app=tyse:progress=100 Render")
		op.Finish(nil)
	})

	t.Run("O4.B6_duplicate_reports", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Phase("paint", "Painting pages")
		op.Phase("paint", "Painting pages")
		op.Progress(101, 1000, "pages")
		op.Progress(109, 1000, "pages")
		op.Count(110, "pages")
		op.Count(110, "pages")
		check(t, &out, start, paint, "working:app=tyse:progress=10 Painting pages", paint+" — 110 pages")
		op.Finish(nil)
	})

	t.Run("O4.B7_full_phase_still_working", func(t *testing.T) {
		var out bytes.Buffer
		op := tool.Start(newReporter(t, &out, "tyse"), "Render")
		op.Progress(2, 2, "pages")
		check(t, &out, start, "working:app=tyse:progress=100 Render")
		op.Finish(nil)
	})
}

func TestOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"O4.B8_success", nil, "done:app=tyse Render completed"},
		{"O4.B9_failure", errors.New("private output path"), "error:app=tyse Render failed"},
		{"O4.B10_cancellation", context.Canceled, "idle:app=tyse Render cancelled"},
		{"O4.B11_timeout", context.DeadlineExceeded, "error:app=tyse Render timed out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := newReporter(t, &out, "tyse")
			op := tool.Start(r, "Render")
			op.Phase("paint", "Painting")
			op.Progress(1, 4, "pages")
			op.Finish(tc.err)
			check(t, &out, "working:app=tyse Render", "working:app=tyse Painting",
				"working:app=tyse:progress=25 Painting", tc.want)
			if err := r.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestObservationScope(t *testing.T) {
	const start = "working:app=tyse Build"
	const done = "done:app=tyse Build completed"
	const failed = "error:app=tyse Build failed"
	pdf := tool.Artifact{Role: "rendered-pdf", Path: "staging/book.pdf"}
	problem := tool.Diagnostic{Severity: tool.SeverityError, Message: "Private details"}
	preview := tool.Endpoint{Name: "preview", URL: "http://localhost/private"}

	t.Run("O4.C1_nested", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		build.Phase("render", "Rendering")
		child := build.Child("Typesetting")
		child.Phase("paint", "Painting pages")
		child.Progress(1, 4, "pages")
		child.Finish(nil)
		build.Progress(1, 2, "documents")
		build.Finish(nil)
		check(t, &out, start, "working:app=tyse Rendering", "working:app=tyse:progress=50 Rendering", done)
	})

	t.Run("O4.C2_rejected_child_output", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		child := build.Child("Typesetting")
		child.Published(pdf)
		child.Finish(nil)
		build.Finish(errors.New("validation failed"))
		check(t, &out, start, failed)
	})

	t.Run("O4.C3_late_child", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		child := build.Child("Typesetting")
		build.Finish(nil)
		child.Count(5, "pages")
		child.Finish(errors.New("too late"))
		check(t, &out, start, done)
	})

	t.Run("O4.C4_recovered_diagnostic", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		build.Diagnostic(problem)
		build.Finish(nil)
		check(t, &out, start, done)
	})

	t.Run("O4.C5_publication_then_failure", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		build.Published(pdf)
		build.Finish(errors.New("cleanup failed"))
		check(t, &out, start, failed)
	})

	t.Run("O4.C6_readiness", func(t *testing.T) {
		var out bytes.Buffer
		server := tool.Start(newReporter(t, &out, "preview"), "Serve")
		server.Ready(preview)
		check(t, &out, "working:app=preview Serve")
		server.Phase("load", "Loading PDF")
		server.Finish(context.Canceled)
		check(t, &out, "working:app=preview Serve", "working:app=preview Loading PDF", "idle:app=preview Serve cancelled")
	})

	t.Run("O4.C7_other_observers", func(t *testing.T) {
		var out bytes.Buffer
		var log []tool.EventData
		record := tool.ObserverFunc(func(e tool.Event) { log = append(log, e.Payload) })
		r := newReporter(t, &out, "tyse")
		op := tool.Start(tool.MultiObserver(r, record), "Build")
		op.Diagnostic(problem)
		op.Ready(preview)
		op.Published(pdf)
		op.Finish(nil)
		check(t, &out, start, done)
		want := []tool.EventData{tool.Started{Name: "Build"}, problem, tool.Ready{Endpoint: preview},
			tool.Published{Artifact: pdf}, tool.Finished{Outcome: tool.Succeeded}}
		if !slices.Equal(log, want) {
			t.Fatalf("observations = %#v, want %#v", log, want)
		}
	})

	t.Run("first_root_only", func(t *testing.T) {
		var out bytes.Buffer
		r := newReporter(t, &out, "tyse")
		r.Observe(tool.Event{Operation: 12, Parent: 11, Payload: tool.Started{Name: "Child"}})
		r.Observe(tool.Event{Operation: 11, Payload: tool.Progress{Done: 1}})
		root := tool.Start(r, "Build")
		r.Observe(tool.Event{Operation: root.ID(), Payload: tool.Finished{}})
		other := tool.Start(r, "Other")
		other.Phase("load", "Loading")
		other.Finish(errors.New("unrelated"))
		root.Finish(nil)
		tool.Start(r, "Later").Finish(nil)
		r.Observe(tool.Event{Operation: root.ID(), Payload: tool.Progress{Done: 2}})
		check(t, &out, start, done)
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestDelivery(t *testing.T) {
	failure := errors.New("terminal disconnected")
	broken := writerFunc(func([]byte) (int, error) { return 0, failure })

	t.Run("O4.D1_failed_write", func(t *testing.T) {
		r := newReporter(t, broken, "tyse")
		tool.Start(r, "Build").Finish(nil)
		if r.Err() != failure {
			t.Fatalf("Err = %v, want %v", r.Err(), failure)
		}
	})

	t.Run("O4.D2_short_write", func(t *testing.T) {
		short := writerFunc(func(p []byte) (int, error) { return len(p) - 1, nil })
		r := newReporter(t, short, "tyse")
		tool.Start(r, "Build").Finish(nil)
		if r.Err() != io.ErrShortWrite {
			t.Fatalf("Err = %v, want io.ErrShortWrite", r.Err())
		}
	})

	t.Run("O4.D3_stop_after_failure", func(t *testing.T) {
		writes := 0
		w := writerFunc(func(p []byte) (int, error) {
			writes++
			if writes == 2 {
				return 1, failure
			}
			return len(p), nil
		})
		r := newReporter(t, w, "tyse")
		op := tool.Start(r, "Build")
		op.Phase("paint", "Painting")
		op.Progress(1, 2, "pages")
		op.Finish(nil)
		if r.Err() != failure || writes != 2 {
			t.Fatalf("writes = %d, Err = %v", writes, r.Err())
		}
	})

	t.Run("O4.D4_independent_result", func(t *testing.T) {
		var outcome tool.Outcome
		record := tool.ObserverFunc(func(e tool.Event) {
			if f, ok := e.Payload.(tool.Finished); ok {
				outcome = f.Outcome
			}
		})
		r := newReporter(t, broken, "tyse")
		tool.Start(tool.MultiObserver(r, record), "Build").Finish(nil)
		if r.Err() != failure || outcome != tool.Succeeded {
			t.Fatalf("delivery = %v, outcome = %v", r.Err(), outcome)
		}
	})

	t.Run("O4.D5_output_isolation", func(t *testing.T) {
		var frames []string
		terminal := writerFunc(func(p []byte) (int, error) {
			frames = append(frames, string(p))
			return len(p), nil
		})
		render := func(pdf io.Writer, status tool.Observer) {
			op := tool.Start(status, "Build")
			_, err := io.WriteString(pdf, "%PDF-1.7\n")
			op.Finish(err)
		}
		var pdf bytes.Buffer
		render(&pdf, newReporter(t, terminal, "tyse"))
		if pdf.String() != "%PDF-1.7\n" || len(frames) != 2 {
			t.Fatalf("output = %q, writes = %d", pdf.String(), len(frames))
		}
		for _, frame := range frames {
			if len(reports(frame)) != 1 {
				t.Fatalf("expected one complete report per write, got %q", frame)
			}
		}
	})
}
