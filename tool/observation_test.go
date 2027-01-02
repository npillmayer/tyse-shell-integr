package tool_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

type eventLog []tool.Event

func (log *eventLog) Observe(event tool.Event) {
	*log = append(*log, event)
}

func (log eventLog) check(t *testing.T, want ...tool.EventData) {
	t.Helper()
	if len(log) != len(want) {
		t.Fatalf("got %d events, want %d: %#v", len(log), len(want), log)
	}
	for i, event := range log {
		if event.Payload != want[i] {
			t.Fatalf("event %d = %#v, want %#v", i, event.Payload, want[i])
		}
	}
}

var errNoPages = errors.New("pagination produced no pages")

// A tiny file render. Only a successful write returns the page count.
// The observer sees completed work even when publication fails.
func renderProof(ctx context.Context, observer tool.Observer, pages int, writeErr error) (int, error) {
	return renderPages(ctx, tool.Start(observer, "typeset"), pages, writeErr)
}

func renderPages(ctx context.Context, op *tool.Operation, pages int, writeErr error) (written int, err error) {
	defer func() { op.Finish(err) }()

	op.Phase("paginate", "Computing page layout")
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if pages == 0 {
		return 0, errNoPages
	}
	op.Phase("paint", "Painting pages")
	for page := 1; page <= pages; page++ {
		op.Progress(int64(page), int64(pages), "pages")
	}
	op.Phase("write", "Writing PDF")
	if writeErr != nil {
		return 0, writeErr
	}
	return pages, nil
}

func TestOperationEvents(t *testing.T) {
	t.Run("O1.1_no_observer", func(t *testing.T) {
		for _, obs := range []tool.Observer{nil, tool.ObserverFunc(nil), tool.MultiObserver()} {
			if pages, err := renderProof(t.Context(), obs, 2, nil); pages != 2 || err != nil {
				t.Fatalf("renderProof = (%d, %v), want (2, nil)", pages, err)
			}
		}
	})

	t.Run("O1.2_success", func(t *testing.T) {
		var log eventLog
		pages, err := renderProof(t.Context(), &log, 2, nil)
		if pages != 2 || err != nil {
			t.Fatalf("renderProof = (%d, %v), want (2, nil)", pages, err)
		}
		log.check(t,
			tool.Started{Name: "typeset"},
			tool.PhaseChanged{Key: "paginate", Message: "Computing page layout"},
			tool.PhaseChanged{Key: "paint", Message: "Painting pages"},
			tool.Progress{Phase: "paint", Done: 1, Total: 2, Unit: "pages"},
			tool.Progress{Phase: "paint", Done: 2, Total: 2, Unit: "pages"},
			tool.PhaseChanged{Key: "write", Message: "Writing PDF"},
			tool.Finished{Outcome: tool.Succeeded},
		)
	})

	t.Run("O1.3_phase_order", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "prepare")
		op.Phase("input", "Reading publication")
		op.Phase("fonts", "Loading fonts")
		op.Finish(nil)
		log.check(t,
			tool.Started{Name: "prepare"},
			tool.PhaseChanged{Key: "input", Message: "Reading publication"},
			tool.PhaseChanged{Key: "fonts", Message: "Loading fonts"},
			tool.Finished{Outcome: tool.Succeeded},
		)
	})

	t.Run("O1.4_unknown_total", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "find")
		op.Count(3, "catalogs")
		op.Finish(nil)
		log.check(t, tool.Started{Name: "find"},
			tool.Progress{Done: 3, Unit: "catalogs"},
			tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O1.5_absolute_counts", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "typeset")
		op.Progress(10, 84, "pages")
		op.Progress(17, 84, "pages")
		op.Finish(nil)
		log.check(t, tool.Started{Name: "typeset"},
			tool.Progress{Done: 10, Total: 84, Unit: "pages"},
			tool.Progress{Done: 17, Total: 84, Unit: "pages"},
			tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O1.6_phase_change", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "typeset")
		op.Phase("input", "Loading fonts")
		op.Progress(4, 4, "fonts")
		op.Phase("paint", "Painting pages")
		op.Count(1, "pages")
		op.Finish(nil)
		log.check(t, tool.Started{Name: "typeset"},
			tool.PhaseChanged{Key: "input", Message: "Loading fonts"},
			tool.Progress{Phase: "input", Done: 4, Total: 4, Unit: "fonts"},
			tool.PhaseChanged{Key: "paint", Message: "Painting pages"},
			tool.Progress{Phase: "paint", Done: 1, Unit: "pages"},
			tool.Finished{Outcome: tool.Succeeded})
	})
}

func TestOperationFailures(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithDeadline(t.Context(), time.Time{})
	defer stop()

	for _, tc := range []struct {
		name    string
		ctx     context.Context
		err     error
		outcome tool.Outcome
	}{
		{"O1.7_pagination_failed", t.Context(), errNoPages, tool.Failed},
		{"O1.9_cancelled", cancelled, context.Canceled, tool.Cancelled},
		{"O1.10_timed_out", expired, context.DeadlineExceeded, tool.TimedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			pages, err := renderProof(tc.ctx, &log, 0, nil)
			if pages != 0 || err != tc.err {
				t.Fatalf("renderProof = (%d, %v), want (0, %v)", pages, err, tc.err)
			}
			log.check(t, tool.Started{Name: "typeset"},
				tool.PhaseChanged{Key: "paginate", Message: "Computing page layout"},
				tool.Finished{Outcome: tc.outcome})
		})
	}

	t.Run("O1.8_write_failed_after_last_page", func(t *testing.T) {
		var log eventLog
		failure := errors.New("rename failed")
		pages, err := renderProof(t.Context(), &log, 1, failure)
		if pages != 0 || err != failure {
			t.Fatalf("renderProof = (%d, %v), want (0, %v)", pages, err, failure)
		}
		log.check(t, tool.Started{Name: "typeset"},
			tool.PhaseChanged{Key: "paginate", Message: "Computing page layout"},
			tool.PhaseChanged{Key: "paint", Message: "Painting pages"},
			tool.Progress{Phase: "paint", Done: 1, Total: 1, Unit: "pages"},
			tool.PhaseChanged{Key: "write", Message: "Writing PDF"},
			tool.Finished{Outcome: tool.Failed})
	})
}

func TestMultiObserver(t *testing.T) {
	t.Run("O1.11_ordered_delivery", func(t *testing.T) {
		var first, second eventLog
		var calls []string
		record := func(name string, log *eventLog) tool.Observer {
			return tool.ObserverFunc(func(e tool.Event) {
				calls = append(calls, name)
				log.Observe(e)
			})
		}
		list := []tool.Observer{record("A", &first), nil, record("B", &second)}
		obs := tool.MultiObserver(list...)
		list[0] = nil // The observer owns its registration list.
		op := tool.Start(obs, "find")
		op.Count(2, "catalogs")
		op.Finish(nil)

		first.check(t, tool.Started{Name: "find"}, tool.Progress{Done: 2, Unit: "catalogs"},
			tool.Finished{Outcome: tool.Succeeded})
		if !slices.Equal(first, second) {
			t.Fatalf("observers disagree: %#v and %#v", first, second)
		}
		if !slices.Equal(calls, []string{"A", "B", "A", "B", "A", "B"}) {
			t.Fatalf("observer calls = %v", calls)
		}
	})
}

func TestOperationFinish(t *testing.T) {
	t.Run("O1.12_first_finish_wins", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "build")
		op.Finish(fmt.Errorf("render: %w", context.Canceled))
		op.Finish(nil)
		log.check(t, tool.Started{Name: "build"}, tool.Finished{Outcome: tool.Cancelled})
	})

	t.Run("O1.13_ignore_late_reports", func(t *testing.T) {
		var log eventLog
		op := tool.Start(&log, "build")
		op.Finish(nil)
		op.Phase("late", "Too late")
		op.Count(1, "pages")
		op.Progress(1, 2, "pages")
		log.check(t, tool.Started{Name: "build"}, tool.Finished{Outcome: tool.Succeeded})
	})

	t.Run("O1.14_preserve_results", func(t *testing.T) {
		for _, tc := range []struct {
			writeErr error
			outcome  tool.Outcome
		}{
			{nil, tool.Succeeded},
			{errors.New("write failed"), tool.Failed},
			{fmt.Errorf("write: %w", context.DeadlineExceeded), tool.TimedOut},
		} {
			var log eventLog
			want, wantErr := renderProof(t.Context(), nil, 2, tc.writeErr)
			got, err := renderProof(t.Context(), &log, 2, tc.writeErr)
			if got != want || err != wantErr {
				t.Fatalf("observed = (%d, %v), unobserved = (%d, %v)", got, err, want, wantErr)
			}
			if len(log) == 0 || log[len(log)-1].Payload != (tool.Finished{Outcome: tc.outcome}) {
				t.Fatalf("expected outcome %v for %v, got %v", tc.outcome, tc.writeErr, log)
			}
		}
	})
}
