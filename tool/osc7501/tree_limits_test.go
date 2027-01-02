package osc7501_test

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/osc7501"
)

func TestTreeEncoding(t *testing.T) {
	t.Run("O4.B.26_root_identifier", func(t *testing.T) {
		var out bytes.Buffer
		for _, id := range []string{"", "a/b", "/build", "a:b", "a=b", "本", "x ", "x\n", strings.Repeat("x", 33)} {
			if _, err := osc7501.NewTreeReporter(&out, "tyse", id); err == nil {
				t.Errorf("accepted root %q", id)
			}
		}
		if _, err := osc7501.NewTreeReporter(&out, "bad app", "book"); err == nil {
			t.Error("accepted invalid app")
		}
		if _, err := osc7501.NewTreeReporter(nil, "tyse", "book"); err == nil {
			t.Error("accepted nil writer")
		}
		if _, err := osc7501.NewTreeReporter(&out, "tyse", "A_z.0+-"); err != nil {
			t.Fatal(err)
		}
		if out.Len() != 0 {
			t.Fatalf("constructor emitted %q", out.String())
		}
	})

	t.Run("O4.B.27_stable_unicode_title", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		before := len(term.history)
		const title = "Bücher / 本: 📖"
		child := build.Child(title)
		child.Phase("paint", "Painting")
		child.Progress(0, 4, "pages")
		child.Finish(nil)
		term.expectChanges(t, before, "working book/1", "working book/1", "working book/1", "done book/1")
		for _, s := range term.history[before:] {
			if s.title != title || s.app != "tyse-hugo" {
				t.Fatalf("lost title or app: %+v", s)
			}
		}
		build.Finish(nil)
	})

	t.Run("O4.B.28_title_limit", func(t *testing.T) {
		var term terminal
		id := strings.Repeat("x", 32)
		r, err := osc7501.NewTreeReporter(&term, strings.Repeat("a", 32), id)
		if err != nil {
			t.Fatal(err)
		}
		prefix := strings.Repeat("x", 190)
		build := tool.Start(r, prefix+"é")
		build.Phase("paint", strings.Repeat("z", 2048))
		build.Progress(1, 1, "pages")
		if s := term.records[id]; s.title != prefix+"é" || len(s.message) != 2048 {
			t.Fatalf("exact limit: title %q, message length %d", s.title, len(s.message))
		}
		name := prefix + "本 and more"
		child := build.Child(name)
		if s := term.records[id+"/1"]; s.title != prefix || s.message != name {
			t.Fatalf("expected just the title to be clipped, got %+v", s)
		}
		child.Finish(nil)
		build.Finish(nil)
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("O4.B.29_control_characters", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		child := build.Child("A\nB\tC\x1bD\x07E\u009cF\u2028G\xff")
		if got := term.records["book/1"].title; got != "A B C D E F G�" {
			t.Fatalf("title = %q", got)
		}
		child.Finish(nil)
		build.Finish(nil)
	})
}

func TestTreeLimits(t *testing.T) {
	t.Run("O4.B.30_depth", func(t *testing.T) {
		var term terminal
		op := term.build(t)
		path := "book"
		for range 7 {
			op = op.Child("Level")
			path += "/1"
		}
		op.Progress(1, 2, "pages")
		before := len(term.history)
		hidden := op.Child("Too deep")
		hidden.Child("Deeper").Finish(nil)
		hidden.Progress(1, 1, "pages")
		hidden.Finish(nil)
		term.expectChanges(t, before)
		term.expect(t, path, "working", "Level", "50")
		if len(term.records) != 8 {
			t.Fatalf("retained %d levels", len(term.records))
		}
		op.Finish(nil)
	})

	t.Run("O4.B.31_budget", func(t *testing.T) {
		var term terminal
		build := term.build(t)
		section := build.Child("Section")
		for range 62 {
			section.Child("Page").Finish(nil)
		}
		if len(term.records) != 64 {
			t.Fatalf("retained %d records, want 64", len(term.records))
		}
		before := len(term.history)
		hidden := build.Child("No room")
		hidden.Count(3, "pages")
		term.expectChanges(t, before)
		term.expect(t, "book", "working", "Build", "")
		section.Finish(nil)
		term.expectIDs(t, "book", "book/1")

		// Once space is available a new sibling can appear. The omitted
		// operation and its children remain outside the displayed tree.
		before = len(term.history)
		hidden.Child("Still hidden").Finish(nil)
		hidden.Finish(nil)
		term.expectChanges(t, before)
		build.Child("Validate").Finish(nil)
		term.expect(t, "book/2", "done", "Validate completed", "")
		build.Finish(nil)
		term.expectIDs(t, "book")
	})

	t.Run("O4.B.32_scoped_clears", func(t *testing.T) {
		var out bytes.Buffer
		r, err := osc7501.NewTreeReporter(&out, "tyse", "book")
		if err != nil {
			t.Fatal(err)
		}
		build := tool.Start(r, "Build")
		build.Child("Render").Finish(nil)
		build.Finish(nil)
		var clears []string
		for frame := range strings.SplitSeq(out.String(), "\x1b\\") {
			if strings.Contains(frame, "state=clear") {
				clears = append(clears, frame)
			}
		}
		want := []string{"\x1b]7501;state=clear:id=book", "\x1b]7501;state=clear:id=book/1"}
		if !slices.Equal(clears, want) {
			t.Fatalf("clears = %q, want %q", clears, want)
		}
	})

	t.Run("O4.B.33_other_owners", func(t *testing.T) {
		var term terminal
		flat := tool.Start(newReporter(t, &term, "shell"), "Shell")
		other, err := osc7501.NewTreeReporter(&term, "preview", "bookcase")
		if err != nil {
			t.Fatal(err)
		}
		server := tool.Start(other, "Preview")
		worker := server.Child("Worker")
		build := term.build(t)
		build.Child("Render").Finish(nil)
		build.Finish(nil)
		term.expectIDs(t, "", "book", "bookcase", "bookcase/1")
		term.expect(t, "", "working", "Shell", "")
		term.expect(t, "bookcase/1", "working", "Worker", "")
		worker.Finish(nil)
		server.Finish(nil)
		flat.Finish(nil)
	})
}

func TestTreeDelivery(t *testing.T) {
	t.Run("O4.B.34_flat_wire_compatibility", func(t *testing.T) {
		var out bytes.Buffer
		build := tool.Start(newReporter(t, &out, "tyse"), "Build")
		build.Child("Render").Finish(nil)
		build.Finish(nil)
		const want = "\x1b]7501;state=working:app=tyse:msg=QnVpbGQ=\x1b\\" +
			"\x1b]7501;state=done:app=tyse:msg=QnVpbGQgY29tcGxldGVk\x1b\\"
		if out.String() != want {
			t.Fatalf("wire = %q, want %q", out.String(), want)
		}
	})

	failure := errors.New("terminal disconnected")
	t.Run("O4.B.35_child_update_failure", func(t *testing.T) {
		var term terminal
		writes := 0
		w := writerFunc(func(p []byte) (int, error) {
			writes++
			if bytes.Contains(p, []byte(":progress=")) {
				return 1, failure
			}
			return term.Write(p)
		})
		r, err := osc7501.NewTreeReporter(w, "tyse", "book")
		if err != nil {
			t.Fatal(err)
		}
		build := tool.Start(r, "Build")
		render := build.Child("Render")
		render.Progress(1, 2, "pages")
		render.Finish(nil)
		build.Finish(nil)
		if r.Err() != failure || writes != 4 {
			t.Fatalf("writes = %d, Err = %v", writes, r.Err())
		}
		term.expect(t, "book/1", "working", "Render", "")
	})

	t.Run("O4.B.36_cleanup_failure", func(t *testing.T) {
		for _, id := range []string{"book", "book/1", "book/2"} {
			t.Run(id, func(t *testing.T) {
				var term terminal
				failed := false
				w := writerFunc(func(p []byte) (int, error) {
					if failed {
						t.Fatalf("unexpected write after short clear: %q", p)
					}
					if string(p) == "\x1b]7501;state=clear:id="+id+"\x1b\\" {
						failed = true
						return len(p) - 1, nil
					}
					return term.Write(p)
				})
				r, err := osc7501.NewTreeReporter(w, "tyse", "book")
				if err != nil {
					t.Fatal(err)
				}
				build := tool.Start(r, "Build")
				build.Child("Prepare").Finish(nil)
				build.Child("Render").Finish(nil)
				build.Finish(nil)
				if r.Err() != io.ErrShortWrite {
					t.Fatalf("Err = %v, want io.ErrShortWrite", r.Err())
				}
			})
		}
	})

	t.Run("O4.B.37_full_history", func(t *testing.T) {
		var term terminal
		var log []tool.Event
		record := tool.ObserverFunc(func(e tool.Event) { log = append(log, e) })
		build := tool.Start(tool.MultiObserver(term.reporter(t), record), "Build")
		child := build.Child("Render")
		child.Progress(1, 4, "pages")
		child.Progress(1, 4, "pages")
		build.Finish(nil)
		child.Diagnostic(tool.Diagnostic{Message: "Late warning"})
		child.Finish(nil)
		term.expectIDs(t, "book")
		term.expectChanges(t, 0, "clear book", "working book", "working book/1",
			"working book/1", "clear book/1", "done book")
		if len(log) != 7 || log[6].Operation != child.ID() || log[6].Sequence != 5 ||
			log[6].Payload != (tool.Finished{Outcome: tool.Succeeded}) {
			t.Fatalf("incomplete observations: %#v", log)
		}
	})

	t.Run("O4.B.38_retired_reporter", func(t *testing.T) {
		var term terminal
		r := term.reporter(t)
		tool.Start(r, "Build").Finish(nil)
		before := len(term.history)
		tool.Start(r, "Other").Finish(errors.New("failed"))
		term.expectChanges(t, before)
		term.expect(t, "book", "done", "Build completed", "")
	})
}
