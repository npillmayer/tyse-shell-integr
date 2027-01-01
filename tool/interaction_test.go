package tool_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

var (
	body     = tool.Prompt{Key: "font.body", Text: "Choose the body typeface", Subject: "book"}
	download = tool.Prompt{Key: "font.download", Text: "Download this face?", Subject: "face-2"}
)

// Only the descriptions cross the interaction boundary. The local resource
// stands in for something a picker could never reconstruct from a label.
type face struct {
	id, family, source string
	resource           *int
}

func faces() []*face {
	return []*face{
		{"face-1", "Example Serif", "System", new(int)},
		{"face-2", "Example Serif", "Project", new(int)},
	}
}

func describe(f *face) tool.Option {
	return tool.Option{ID: f.id, Label: f.family, Description: f.source}
}

// Each scripted reply must be used exactly once.
func once(t *testing.T, answer tool.Answer, err error) tool.Interactor {
	t.Helper()
	called := false
	t.Cleanup(func() {
		if !called {
			t.Error("expected an interaction")
		}
	})
	return tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
		if called {
			t.Fatal("unexpected second interaction")
		}
		called = true
		return answer, err
	})
}

func unexpected(t *testing.T) tool.Interactor {
	return tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		t.Fatalf("unexpected interaction for %q", req.Key())
		return nil, nil
	})
}

// D1.1
func TestDirectSelection(t *testing.T) {
	candidates := faces()
	ui := once(t, tool.Selected("face-2"), nil)
	got, err := tool.Choose(t.Context(), ui, body, candidates, describe)
	if err != nil || got != candidates[1] {
		t.Fatalf("Choose = (%p, %v), want original second face %p", got, err, candidates[1])
	}
}

// D1.2 and D1.3
func TestProjectPreference(t *testing.T) {
	for _, tc := range []struct {
		name, preferred string
		wantIndex       int
		wantCalls       []string
	}{
		{"available", "face-1", 0, []string{"policy"}},
		{"missing", "face-3", 1, []string{"policy", "picker"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			policy := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
				calls = append(calls, "policy")
				q, ok := req.Question.(tool.Selection)
				if ok && req.Key() == body.Key && q.Subject == body.Subject {
					for _, opt := range q.Options {
						if opt.ID == tc.preferred {
							return tool.Selected(opt.ID), nil
						}
					}
				}
				return nil, tool.ErrUnhandled
			})
			picker := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
				calls = append(calls, "picker")
				return tool.Selected("face-2"), nil
			})

			candidates := faces()
			got, err := tool.Choose(t.Context(), tool.Chain(policy, picker), body, candidates, describe)
			if err != nil || got != candidates[tc.wantIndex] || !slices.Equal(calls, tc.wantCalls) {
				t.Fatalf("Choose = (%p, %v), calls %v, want %p via %v", got, err, calls, candidates[tc.wantIndex], tc.wantCalls)
			}
		})
	}
}

// D1.4 and D1.5. Only an unhandled request may reach the fallback.
func TestConfirmationStopsDelegation(t *testing.T) {
	failure := errors.New("picker failed")
	for _, tc := range []struct {
		name   string
		answer tool.Answer
		err    error
		want   bool
	}{
		{"download prohibited", tool.Confirmed(false), nil, false},
		{"approved", tool.Confirmed(true), nil, true},
		{"dismissed", nil, tool.ErrDismissed, false},
		{"provider failure", nil, failure, false},
		{"joined failure", nil, errors.Join(failure, tool.ErrUnhandled), false},
		{"wrapped error", nil, fmt.Errorf("provider: %w", tool.ErrUnhandled), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui := tool.Chain(once(t, tc.answer, tc.err), unexpected(t))
			got, err := tool.Confirm(t.Context(), ui, download)
			if got != tc.want || err != tc.err {
				t.Fatalf("Confirm = (%v, %v), want (%v, %v)", got, err, tc.want, tc.err)
			}
		})
	}
}

// D1.6
func TestInputRequired(t *testing.T) {
	pass := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
		return nil, tool.ErrUnhandled
	})
	for _, tc := range []struct {
		name string
		ui   tool.Interactor
	}{
		{"no interactor", nil},
		{"empty chain", tool.Chain()},
		{"nil handlers", tool.Chain(nil, tool.InteractorFunc(nil))},
		{"exhausted", tool.Chain(pass, pass)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidates := faces()
			got, err := tool.Choose(t.Context(), tc.ui, body, candidates, describe)
			var pending *tool.InputRequired
			if got != nil || !errors.As(err, &pending) {
				t.Fatalf("Choose = (%v, %v), want nil and *InputRequired", got, err)
			}
			q, ok := pending.Request.Question.(tool.Selection)
			want := []tool.Option{describe(candidates[0]), describe(candidates[1])}
			if !ok || q.Prompt != body || !slices.Equal(q.Options, want) {
				t.Errorf("pending request lost the original selection: %#v", pending.Request)
			}
		})
	}

	req := tool.Request{Question: tool.Confirmation{Prompt: download}}
	answer, err := tool.Chain(once(t, nil, tool.ErrUnhandled)).Ask(t.Context(), req)
	if answer != nil || err != tool.ErrUnhandled {
		t.Errorf("raw chain returned (%v, %v), want (nil, ErrUnhandled)", answer, err)
	}
}

func TestPendingConfirmation(t *testing.T) {
	yes, err := tool.Confirm(t.Context(), nil, download)
	var pending *tool.InputRequired
	if yes || !errors.As(err, &pending) || pending.Request.Question != (tool.Confirmation{Prompt: download}) {
		t.Fatalf("Confirm = (%v, %#v), want false and the pending question", yes, err)
	}
	// A diagnostic may identify the decision without exposing its contents.
	msg := err.Error()
	if !strings.Contains(msg, download.Key) || strings.Contains(msg, download.Subject) || strings.Contains(msg, download.Text) {
		t.Errorf("unexpected diagnostic %q", msg)
	}
}

// D1.7 and D1.8
func TestInvalidAnswers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer tool.Answer
		err    error
	}{
		{"unknown ID", tool.Selected("face-3"), nil},
		{"label in place of ID", tool.Selected("Example Serif"), nil},
		{"confirmation in place of ID", tool.Confirmed(true), nil},
		{"missing answer", nil, nil},
		{"answer and pass", tool.Selected("face-1"), tool.ErrUnhandled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui := tool.Chain(once(t, tc.answer, tc.err), unexpected(t))
			got, err := tool.Choose(t.Context(), ui, body, faces(), describe)
			if got != nil || !errors.Is(err, tool.ErrInvalidAnswer) {
				t.Fatalf("Choose = (%v, %v), want nil and ErrInvalidAnswer", got, err)
			}
		})
	}

	ui := tool.Chain(once(t, tool.Selected("face-2"), nil), unexpected(t))
	if got, err := tool.Confirm(t.Context(), ui, download); got || !errors.Is(err, tool.ErrInvalidAnswer) {
		t.Fatalf("Confirm = (%v, %v), want false and ErrInvalidAnswer", got, err)
	}
}

// D1.9
func TestRejectInvalidSelectionBeforeAsking(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ids      []string
		describe func(string) tool.Option
	}{
		{"duplicate ID", []string{"a", "a"}, optionForID},
		{"empty ID", []string{"a", ""}, optionForID},
		{"no candidates", nil, optionForID},
		{"no description function", []string{"a"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tool.Choose(t.Context(), unexpected(t), body, tc.ids, tc.describe)
			if got != "" || !errors.Is(err, tool.ErrInvalidQuestion) {
				t.Fatalf("Choose = (%q, %v), want empty string and ErrInvalidQuestion", got, err)
			}
		})
	}
}

func optionForID(id string) tool.Option { return tool.Option{ID: id} }

// D1.10
func TestNestedChains(t *testing.T) {
	var calls []string
	step := func(name string, answer tool.Answer, err error) tool.Interactor {
		return tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
			calls = append(calls, name)
			return answer, err
		})
	}
	a := step("a", nil, tool.ErrUnhandled)
	b := step("b", nil, tool.ErrUnhandled)
	c := step("c", tool.Confirmed(true), nil)
	for _, tc := range []struct {
		name string
		ui   tool.Interactor
	}{
		{"flat", tool.Chain(a, b, c)},
		{"left", tool.Chain(tool.Chain(a, b), c)},
		{"right", tool.Chain(a, tool.Chain(b, c))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls = nil
			yes, err := tool.Confirm(t.Context(), tc.ui, download)
			if !yes || err != nil || !slices.Equal(calls, []string{"a", "b", "c"}) {
				t.Fatalf("Confirm = (%v, %v), calls %v, want (true, nil) via a, b, c", yes, err, calls)
			}
		})
	}
}

// D1.11
func TestCancellation(t *testing.T) {
	t.Run("before asking", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		got, err := tool.Choose(ctx, unexpected(t), body, faces(), describe)
		if got != nil || err != context.Canceled {
			t.Fatalf("Choose = (%v, %v), want nil and context.Canceled", got, err)
		}
	})
	t.Run("expired deadline", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
		defer cancel()
		yes, err := tool.Confirm(ctx, unexpected(t), download)
		if yes || err != context.DeadlineExceeded {
			t.Fatalf("Confirm = (%v, %v), want false and context.DeadlineExceeded", yes, err)
		}
	})
	t.Run("while waiting", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		waiting := tool.InteractorFunc(func(ctx context.Context, _ tool.Request) (tool.Answer, error) {
			go cancel()
			select {
			case <-ctx.Done():
				// Even if the picker tries to pass, there must be no second prompt.
				return nil, tool.ErrUnhandled
			case <-time.After(2 * time.Second):
				t.Fatal("picker did not observe cancellation")
				return nil, nil
			}
		})
		yes, err := tool.Confirm(ctx, tool.Chain(waiting, unexpected(t)), download)
		if yes || err != context.Canceled {
			t.Fatalf("Confirm = (%v, %v), want false and context.Canceled", yes, err)
		}
	})
	t.Run("late approval", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		late := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
			cancel()
			return tool.Confirmed(true), nil
		})
		yes, err := tool.Confirm(ctx, late, download)
		if yes || err != context.Canceled {
			t.Fatalf("Confirm = (%v, %v), want false and context.Canceled", yes, err)
		}
	})
}

// D1.12
func TestSameLabelPreservesLocalResource(t *testing.T) {
	candidates := faces()
	want := candidates[1]
	picker := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		q := req.Question.(tool.Selection)
		if len(q.Options) != 2 || q.Options[0].Label != q.Options[1].Label {
			t.Fatalf("expected two identically labelled options, got %v", q.Options)
		}
		// A refresh of the caller's list cannot change what was offered.
		slices.Reverse(candidates)
		for _, opt := range q.Options {
			if opt.Description == "Project" {
				return tool.Selected(opt.ID), nil
			}
		}
		return nil, tool.ErrUnhandled
	})
	got, err := tool.Choose(t.Context(), picker, body, candidates, describe)
	if err != nil || got != want || got.resource != want.resource {
		t.Fatalf("Choose = (%p, %v), want original project resource on %p", got, err, want)
	}
}

// D1.13
func TestExplicitDeferral(t *testing.T) {
	pending := new(tool.InputRequired)
	deferToOwner := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		pending.Request = req
		return nil, pending
	})
	ui := tool.Chain(once(t, nil, tool.ErrUnhandled), deferToOwner, unexpected(t))
	yes, err := tool.Confirm(t.Context(), ui, download)
	if yes || err != pending || pending.Request.Question != (tool.Confirmation{Prompt: download}) {
		t.Fatalf("Confirm = (%v, %v), want original deferred confirmation", yes, err)
	}
}

// D1.14
func TestRecordingWrapper(t *testing.T) {
	type observation struct {
		key    string
		answer tool.Answer
		err    error
	}
	var log []observation
	record := func(next tool.Interactor) tool.Interactor {
		return tool.InteractorFunc(func(ctx context.Context, req tool.Request) (tool.Answer, error) {
			answer, err := next.Ask(ctx, req)
			log = append(log, observation{req.Key(), answer, err})
			return answer, err
		})
	}

	candidates := faces()
	ui := tool.Chain(record(once(t, nil, tool.ErrUnhandled)), record(once(t, tool.Selected("face-2"), nil)))
	got, err := tool.Choose(t.Context(), ui, body, candidates, describe)
	want := []observation{
		{"font.body", nil, tool.ErrUnhandled},
		{"font.body", tool.Selected("face-2"), nil},
	}
	if got != candidates[1] || err != nil || !slices.Equal(log, want) {
		t.Fatalf("Choose = (%p, %v), log %v, want %p and log %v", got, err, log, candidates[1], want)
	}
}

func TestUnhandledInteractorCannotAlterOptions(t *testing.T) {
	candidates := faces()
	want := []tool.Option{describe(candidates[0]), describe(candidates[1])}
	first := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		req.Question.(tool.Selection).Options[0].ID = "changed"
		return nil, tool.ErrUnhandled
	})
	second := tool.InteractorFunc(func(_ context.Context, req tool.Request) (tool.Answer, error) {
		if got := req.Question.(tool.Selection).Options; !slices.Equal(got, want) {
			t.Errorf("second handler saw %v, want %v", got, want)
		}
		return nil, tool.ErrUnhandled
	})
	_, err := tool.Choose(t.Context(), tool.Chain(first, second), body, candidates, describe)
	var pending *tool.InputRequired
	if !errors.As(err, &pending) || !slices.Equal(pending.Request.Question.(tool.Selection).Options, want) {
		t.Errorf("expected unmodified options in pending request, got %#v", err)
	}
}
