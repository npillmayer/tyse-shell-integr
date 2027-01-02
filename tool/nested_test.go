package tool_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// Extract one operation from an interleaved stream and check every envelope.
func (log eventLog) history(t *testing.T, id, parent tool.OperationID) eventLog {
	t.Helper()
	if id == 0 || id == parent {
		t.Fatalf("invalid operation %d with parent %d", id, parent)
	}
	var events eventLog
	for _, event := range log {
		if event.Operation != id {
			continue
		}
		want := uint64(len(events) + 1)
		if event.Parent != parent || event.Sequence != want {
			t.Fatalf("event %#v, want parent %d and sequence %d", event, parent, want)
		}
		events = append(events, event)
	}
	return events
}

func TestNestedIdentity(t *testing.T) {
	t.Run("O2.1_root", func(t *testing.T) {
		var log eventLog
		root := tool.Start(&log, "build")
		id := root.ID()
		root.Finish(nil)
		if root.ID() != id {
			t.Fatal("Finish changed the operation ID")
		}
		log.history(t, id, 0).check(t, tool.Started{Name: "build"}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O2.2_independent_roots", func(t *testing.T) {
		var log eventLog
		seen := make(map[tool.OperationID]bool)
		for range 3 {
			root := tool.Start(&log, "build")
			if id := root.ID(); id == 0 || seen[id] {
				t.Fatalf("invalid or reused root ID %d", id)
			}
			seen[root.ID()] = true
			root.Finish(nil)
		}
	})

	t.Run("O2.3_child", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		render := build.Child("typeset")
		render.Finish(nil)
		build.Finish(nil)
		log.history(t, render.ID(), build.ID()).check(t,
			tool.Started{Name: "typeset"}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O2.4_grandchild", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		prepare := build.Child("prepare")
		hugo := prepare.Child("hugo")
		hugo.Finish(nil)
		prepare.Finish(nil)
		build.Finish(nil)
		log.history(t, hugo.ID(), prepare.ID()).check(t,
			tool.Started{Name: "hugo"}, tool.Finished{Outcome: tool.Succeeded})
		log.history(t, prepare.ID(), build.ID()).check(t,
			tool.Started{Name: "prepare"}, tool.Finished{Outcome: tool.Succeeded})
	})
}

func TestNestedObservation(t *testing.T) {
	t.Run("O2.5_inherit_observer", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		build.Child("prepare").Finish(nil)
		build.Finish(nil)
		log.check(t, tool.Started{Name: "build"}, tool.Started{Name: "prepare"},
			tool.Finished{Outcome: tool.Succeeded}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O2.6_inherit_multi_observer", func(t *testing.T) {
		var first, second eventLog
		build := tool.Start(tool.MultiObserver(&first, &second), "build")
		render := build.Child("typeset")
		render.Count(3, "pages")
		render.Finish(nil)
		build.Finish(nil)
		if len(first) != 5 || !slices.Equal(first, second) {
			t.Fatalf("expected the same five events, got %#v and %#v", first, second)
		}
	})

	t.Run("O2.7_independent_progress", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		build.Phase("render", "Rendering publication")
		build.Progress(1, 3, "stages")
		render := build.Child("typeset")
		render.Count(4, "fonts")
		render.Phase("paint", "Painting pages")
		render.Progress(17, 84, "pages")
		render.Finish(nil)
		build.Progress(2, 3, "stages")
		build.Finish(nil)

		log.history(t, build.ID(), 0).check(t, tool.Started{Name: "build"},
			tool.PhaseChanged{Key: "render", Message: "Rendering publication"},
			tool.Progress{Phase: "render", Done: 1, Total: 3, Unit: "stages"},
			tool.Progress{Phase: "render", Done: 2, Total: 3, Unit: "stages"},
			tool.Finished{Outcome: tool.Succeeded})
		log.history(t, render.ID(), build.ID()).check(t, tool.Started{Name: "typeset"},
			tool.Progress{Done: 4, Unit: "fonts"},
			tool.PhaseChanged{Key: "paint", Message: "Painting pages"},
			tool.Progress{Phase: "paint", Done: 17, Total: 84, Unit: "pages"},
			tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O2.8_interleaved_siblings", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		a := build.Child("typeset")
		b := build.Child("typeset")
		a.Count(5, "pages")
		b.Count(2, "pages")
		a.Finish(nil) // The first to start is also the first to finish.
		b.Count(3, "pages")
		b.Finish(context.Canceled)
		build.Finish(nil)

		log.history(t, a.ID(), build.ID()).check(t, tool.Started{Name: "typeset"},
			tool.Progress{Done: 5, Unit: "pages"}, tool.Finished{Outcome: tool.Succeeded})
		log.history(t, b.ID(), build.ID()).check(t, tool.Started{Name: "typeset"},
			tool.Progress{Done: 2, Unit: "pages"}, tool.Progress{Done: 3, Unit: "pages"},
			tool.Finished{Outcome: tool.Cancelled})
	})

	t.Run("O2.9_independent_sequences", func(t *testing.T) {
		var log eventLog
		build := tool.Start(&log, "build")
		render := build.Child("typeset")
		build.Count(1, "stages")
		render.Count(3, "pages")
		render.Finish(nil)
		build.Finish(nil)
		root, child := build.ID(), render.ID()
		want := []tool.Event{
			{Operation: root, Sequence: 1, Payload: tool.Started{Name: "build"}},
			{Operation: child, Parent: root, Sequence: 1, Payload: tool.Started{Name: "typeset"}},
			{Operation: root, Sequence: 2, Payload: tool.Progress{Done: 1, Unit: "stages"}},
			{Operation: child, Parent: root, Sequence: 2, Payload: tool.Progress{Done: 3, Unit: "pages"}},
			{Operation: child, Parent: root, Sequence: 3, Payload: tool.Finished{Outcome: tool.Succeeded}},
			{Operation: root, Sequence: 3, Payload: tool.Finished{Outcome: tool.Succeeded}},
		}
		if !slices.Equal([]tool.Event(log), want) {
			t.Fatalf("events = %#v, want %#v", log, want)
		}
	})
}

func TestNestedFinish(t *testing.T) {
	failure := errors.New("unavailable")
	for _, tc := range []struct {
		name                        string
		childErr, parentErr         error
		childOutcome, parentOutcome tool.Outcome
	}{
		{"O2.10_recovered", failure, nil, tool.Failed, tool.Succeeded},
		{"O2.11_parent_failure", nil, failure, tool.Succeeded, tool.Failed},
		{"O2.12_child_cancelled", context.Canceled, nil, tool.Cancelled, tool.Succeeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			root := tool.Start(&log, "resolve")
			source := root.Child("catalog")
			source.Finish(tc.childErr)
			root.Phase("collect", "Collecting fonts")
			root.Finish(tc.parentErr)
			log.history(t, source.ID(), root.ID()).check(t,
				tool.Started{Name: "catalog"}, tool.Finished{Outcome: tc.childOutcome})
			log.history(t, root.ID(), 0).check(t, tool.Started{Name: "resolve"},
				tool.PhaseChanged{Key: "collect", Message: "Collecting fonts"},
				tool.Finished{Outcome: tc.parentOutcome})
		})
	}

	t.Run("O2.13_child_finishes_once", func(t *testing.T) {
		var log eventLog
		root := tool.Start(&log, "build")
		child := root.Child("validate")
		child.Finish(failure)
		child.Finish(nil)
		child.Count(1, "files")
		root.Finish(failure)
		log.history(t, child.ID(), root.ID()).check(t,
			tool.Started{Name: "validate"}, tool.Finished{Outcome: tool.Failed})
	})

	t.Run("O2.14_parent_finished_early", func(t *testing.T) {
		var log eventLog
		root := tool.Start(&log, "build")
		active := root.Child("typeset")
		root.Finish(failure)

		late := root.Child("validate")
		late.Phase("check", "Checking PDF")
		late.Child("qpdf").Finish(nil)
		late.Finish(nil)
		if late.ID() != 0 || len(log) != 3 {
			t.Fatalf("late child ID %d, events %#v", late.ID(), log)
		}
		active.Finish(nil)
		log.history(t, active.ID(), root.ID()).check(t,
			tool.Started{Name: "typeset"}, tool.Finished{Outcome: tool.Succeeded})
	})
}

// Reuse the O1 renderer under a parent. Validation can reject a complete PDF.
func buildProof(ctx context.Context, obs tool.Observer, validationErr error) (pages int, err error) {
	build := tool.Start(obs, "build")
	defer func() { build.Finish(err) }()

	prepare := build.Child("prepare")
	prepare.Child("hugo").Finish(nil)
	prepare.Finish(nil)
	pages, err = renderPages(ctx, build.Child("typeset"), 2, nil)
	if err != nil {
		return 0, err
	}
	build.Child("validate").Finish(validationErr)
	return pages, validationErr
}

func TestNestedWorkflow(t *testing.T) {
	t.Run("O2.15_no_observer", func(t *testing.T) {
		for _, failure := range []error{nil, errors.New("invalid PDF")} {
			var log eventLog
			got, err := buildProof(t.Context(), nil, failure)
			want, wantErr := buildProof(t.Context(), &log, failure)
			if got != 2 || err != failure || got != want || err != wantErr {
				t.Fatalf("unobserved = (%d, %v), observed = (%d, %v)", got, err, want, wantErr)
			}
		}
		if op := tool.Start(nil, "build"); op.ID() != 0 || op.Child("prepare").ID() != 0 {
			t.Fatal("unobserved work received an ID")
		}
	})

	t.Run("O2.16_reconstruct_tree", func(t *testing.T) {
		var log eventLog
		failure := errors.New("invalid PDF")
		if _, err := buildProof(t.Context(), &log, failure); err != failure {
			t.Fatalf("buildProof returned %v, want %v", err, failure)
		}

		// Replay the log without any Operation handles. Keep progress in
		// the history even as the renderer moves on to its write phase.
		type record struct {
			path     string
			phases   []string
			progress []tool.Progress
			outcome  tool.Outcome
		}
		nodes := make(map[tool.OperationID]*record)
		var order []tool.OperationID
		for _, e := range log {
			node := nodes[e.Operation]
			switch p := e.Payload.(type) {
			case tool.Started:
				path := p.Name
				if e.Parent != 0 {
					parent := nodes[e.Parent]
					if parent == nil {
						t.Fatalf("unknown parent %d", e.Parent)
					}
					path = parent.path + "/" + path
				}
				nodes[e.Operation] = &record{path: path}
				order = append(order, e.Operation)
			case tool.PhaseChanged:
				node.phases = append(node.phases, p.Key)
			case tool.Progress:
				node.progress = append(node.progress, p)
			case tool.Finished:
				node.outcome = p.Outcome
			}
		}
		want := []record{
			{path: "build", outcome: tool.Failed},
			{path: "build/prepare", outcome: tool.Succeeded},
			{path: "build/prepare/hugo", outcome: tool.Succeeded},
			{path: "build/typeset", phases: []string{"paginate", "paint", "write"},
				progress: []tool.Progress{
					{Phase: "paint", Done: 1, Total: 2, Unit: "pages"},
					{Phase: "paint", Done: 2, Total: 2, Unit: "pages"},
				}, outcome: tool.Succeeded},
			{path: "build/validate", outcome: tool.Failed},
		}
		if len(order) != len(want) || len(nodes) != len(want) {
			t.Fatalf("operation IDs = %v, want %d distinct nodes", order, len(want))
		}
		for i, id := range order {
			got, w := *nodes[id], want[i]
			if got.path != w.path || got.outcome != w.outcome ||
				!slices.Equal(got.phases, w.phases) || !slices.Equal(got.progress, w.progress) {
				t.Errorf("node %d = %#v, want %#v", id, got, w)
			}
		}
	})
}
