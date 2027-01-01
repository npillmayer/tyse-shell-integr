package stream_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/stream"
)

const timeout = 5 * time.Second

func both(t *testing.T, test func(*testing.T, stream.Format)) {
	t.Helper()
	for _, f := range []struct {
		name   string
		format stream.Format
	}{{"plain", stream.PlainJSON}, {"rpc", stream.JSONRPC}} {
		t.Run(f.name, func(t *testing.T) { test(t, f.format) })
	}
}

func pipe(t *testing.T) (net.Conn, net.Conn) {
	a, b := net.Pipe()
	deadline := time.Now().Add(timeout)
	for _, c := range []net.Conn{a, b} {
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
	}
	return a, b
}

func pair(t *testing.T, f stream.Format, child, parent tool.Interactor) (*stream.Peer, *stream.Peer) {
	a, b := pipe(t)
	left, right := stream.NewPeer(a, child, f), stream.NewPeer(b, parent, f)
	t.Cleanup(func() { left.Close(); right.Close() })
	return left, right
}

func reply(a tool.Answer, err error) tool.Interactor {
	return tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) { return a, err })
}

var body = tool.Prompt{Key: "font.body", Text: "Choose the body typeface", Subject: "book"}
var download = tool.Prompt{Key: "font.download", Text: "Download this face?", Subject: "face-2"}

// Like D1, two equally labelled resources. Their functions cannot travel in JSON.
type face struct {
	opt  tool.Option
	open func() string
}

func faces() []*face {
	return []*face{
		{tool.Option{ID: "face-1", Label: "Example Serif", Description: "System"}, func() string { return "system" }},
		{tool.Option{ID: "face-2", Label: "Example Serif", Description: "Project"}, func() string { return "project" }},
	}
}

func describe(f *face) tool.Option { return f.opt }

func TestSelection(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		for _, tc := range []struct {
			name, preferred string
			wantPick        int32
		}{
			{"D2.1_remote_picker", "", 1},
			{"D2.2_project_preference", "face-2", 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fonts := faces()
				var picks atomic.Int32
				policy := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
					q, ok := r.Question.(tool.Selection)
					want := []tool.Option{fonts[0].opt, fonts[1].opt}
					if !ok || q.Prompt != body || !slices.Equal(q.Options, want) {
						t.Errorf("wrong remote question: %#v", r)
						return nil, tool.ErrInvalidQuestion
					}
					for _, opt := range q.Options {
						if opt.ID == tc.preferred {
							return tool.Selected(opt.ID), nil
						}
					}
					return nil, tool.ErrUnhandled
				})
				picker := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
					picks.Add(1)
					return tool.Selected("face-2"), nil
				})
				child, _ := pair(t, f, nil, tool.Chain(policy, picker))
				got, err := tool.Choose(t.Context(), child, body, fonts, describe)
				if err != nil || got != fonts[1] || got.open() != "project" || picks.Load() != tc.wantPick {
					t.Fatalf("got %p, %v, %d picks, want %p, nil, %d picks", got, err, picks.Load(), fonts[1], tc.wantPick)
				}
			})
		}

		t.Run("D2.7_unknown_ID", func(t *testing.T) {
			child, _ := pair(t, f, nil, reply(tool.Selected("face-3"), nil))
			got, err := tool.Choose(t.Context(), child, body, faces(), describe)
			if got != nil || !errors.Is(err, tool.ErrInvalidAnswer) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	})
}

func TestDelegation(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		deferDecision := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
			return nil, &tool.InputRequired{Request: r}
		})
		provider := errors.New("private provider details")
		for _, tc := range []struct {
			name     string
			parent   tool.Interactor
			wantErr  error
			fallback bool
		}{
			{"D2.3_explicit_no", reply(tool.Confirmed(false), nil), nil, false},
			{"D2.4_dismissed", reply(nil, tool.ErrDismissed), tool.ErrDismissed, false},
			{"D2.5_remote_exhaustion", tool.Chain(reply(nil, tool.ErrUnhandled), nil), nil, true},
			{"no_parent_handler", nil, nil, true},
			{"D2.6_deferred", deferDecision, new(tool.InputRequired), false},
			{"D2.8_provider_failure", reply(nil, provider), new(stream.RemoteError), false},
			{"wrapped_unhandled", reply(nil, fmt.Errorf("%w: %w", provider, tool.ErrUnhandled)), new(stream.RemoteError), false},
			{"cancelled", reply(nil, context.Canceled), context.Canceled, false},
			{"deadline", reply(nil, context.DeadlineExceeded), context.DeadlineExceeded, false},
			{"nil_answer", reply(nil, nil), tool.ErrInvalidAnswer, false},
			{"answer_and_pass", reply(tool.Confirmed(true), tool.ErrUnhandled), tool.ErrInvalidAnswer, false},
			{"wrong_kind", reply(tool.Selected("face-1"), nil), tool.ErrInvalidAnswer, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				child, _ := pair(t, f, nil, tc.parent)
				calls := 0
				fallback := tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
					calls++
					return tool.Confirmed(true), nil
				})
				yes, err := tool.Confirm(t.Context(), tool.Chain(child, fallback), download)
				if yes != tc.fallback || (calls == 1) != tc.fallback || calls > 1 {
					t.Fatalf("yes=%v, fallback calls=%d, err=%v", yes, calls, err)
				}
				switch tc.wantErr.(type) {
				case *tool.InputRequired:
					var pending *tool.InputRequired
					if !errors.As(err, &pending) || pending.Request.Question != (tool.Confirmation{Prompt: download}) {
						t.Fatalf("lost original request: %#v", err)
					}
				case *stream.RemoteError:
					var remote *stream.RemoteError
					if !errors.As(err, &remote) || remote.Message != "Interaction provider unavailable" {
						t.Fatalf("want sanitized provider error, got %#v", err)
					}
				default:
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("got %v, want %v", err, tc.wantErr)
					}
				}
			})
		}
	})
}

type result struct {
	yes bool
	err error
}

func ask(ctx context.Context, p *stream.Peer, subject string) <-chan result {
	out := make(chan result, 1)
	go func() {
		prompt := download
		prompt.Subject = subject
		yes, err := tool.Confirm(ctx, p, prompt)
		out <- result{yes, err}
	}()
	return out
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(timeout):
		t.Fatal("timed out waiting for exchange")
		var zero T
		return zero
	}
}

func check(t *testing.T, ch <-chan result, yes bool, want error) {
	t.Helper()
	if got := receive(t, ch); got.yes != yes || !errors.Is(got.err, want) {
		t.Fatalf("got (%v, %v), want (%v, %v)", got.yes, got.err, yes, want)
	}
}

func TestDuplex(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		t.Run("D2.13_simultaneous_q1", func(t *testing.T) {
			entered := make(chan string, 2)
			release := make(chan struct{})
			handler := func(yes bool) tool.Interactor {
				return tool.InteractorFunc(func(ctx context.Context, req tool.Request) (tool.Answer, error) {
					entered <- req.Question.(tool.Confirmation).Subject
					select {
					case <-release:
						return tool.Confirmed(yes), nil
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				})
			}
			left, right := pair(t, f, handler(true), handler(false))
			a, b := ask(t.Context(), left, "a"), ask(t.Context(), right, "b")
			if receive(t, entered) == receive(t, entered) {
				t.Fatal("expected both requests")
			}
			close(release)
			check(t, a, false, nil)
			check(t, b, true, nil)
		})

		t.Run("D2.14_reverse_question", func(t *testing.T) {
			back := make(chan *stream.Peer, 1)
			parentUI := tool.InteractorFunc(func(ctx context.Context, _ tool.Request) (tool.Answer, error) {
				yes, err := tool.Confirm(ctx, <-back, tool.Prompt{Key: "project.offline"})
				if err != nil {
					return nil, err
				}
				return tool.Confirmed(!yes), nil
			})
			child, parent := pair(t, f, reply(tool.Confirmed(true), nil), parentUI)
			back <- parent
			check(t, ask(t.Context(), child, "request"), false, nil)
		})
	})
}
