package stream_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/npillmayer/tyse-shell-integr/tool"
	"github.com/npillmayer/tyse-shell-integr/tool/stream"
)

// Speak the protocol independently on one end of the pipe. A successful
// round trip between two copies of the same codec could hide a wire bug.
type script struct {
	conn    net.Conn
	decoder *json.Decoder
	format  stream.Format
}

func scripted(t *testing.T, f stream.Format, ui tool.Interactor) (*stream.Peer, script) {
	a, b := pipe(t)
	p := stream.NewPeer(a, ui, f)
	t.Cleanup(func() { p.Close() })
	return p, script{b, json.NewDecoder(b), f}
}

func (s script) write(t *testing.T, data string) {
	t.Helper()
	if _, err := io.WriteString(s.conn, data); err != nil {
		t.Fatal(err)
	}
}

func (s script) read(t *testing.T) (string, map[string]any) {
	t.Helper()
	var m map[string]any
	if err := s.decoder.Decode(&m); err != nil {
		t.Fatal(err)
	}
	id, _ := m["id"].(string)
	if id == "" {
		t.Fatalf("missing ID in %v", m)
	}
	if s.format == stream.JSONRPC && m["jsonrpc"] != "2.0" {
		t.Fatalf("wrong RPC version %v", m)
	}
	return id, m
}

func (s script) request(t *testing.T) (id, subject string) {
	t.Helper()
	id, m := s.read(t)
	if s.format == stream.JSONRPC {
		if m["method"] != "interaction.ask" {
			t.Fatalf("unexpected method %v", m)
		}
		m = m["params"].(map[string]any)
	} else if m["type"] != "ask" {
		t.Fatalf("unexpected message %v", m)
	}
	q := m["question"].(map[string]any)
	if q["kind"] != "confirm" || q["key"] != "font.download" {
		t.Fatalf("unexpected question %v", q)
	}
	return id, q["subject"].(string)
}

func (s script) question(id, q string) string {
	if s.format == stream.JSONRPC {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"method":"interaction.ask","params":{"question":%s}}`, id, q) + "\n"
	}
	return fmt.Sprintf(`{"type":"ask","id":%q,"question":%s}`, id, q) + "\n"
}

func (s script) answer(id, a string) string {
	if s.format == stream.JSONRPC {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{"outcome":"answered","answer":%s}}`, id, a) + "\n"
	}
	return fmt.Sprintf(`{"type":"reply","id":%q,"outcome":"answered","answer":%s}`, id, a) + "\n"
}

const (
	yes     = `{"confirmed":true}`
	no      = `{"confirmed":false}`
	confirm = `{"kind":"confirm","key":"font.download","subject":"face-2","text":"Download this face?"}`
)

func TestWire(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		t.Run("D2.9_invalid_answers", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			for _, a := range []string{"null", "{}", `{"confirmed":null}`, `{"confirmed":0}`, `{"confirmed":"false"}`, `{"selected":"x"}`, `{"confirmed":false,"selected":"x"}`} {
				pending := ask(t.Context(), p, "book")
				id, _ := s.request(t)
				s.write(t, s.answer(id, a))
				check(t, pending, false, tool.ErrInvalidAnswer)
			}
			// An invalid answer fails only its own call.
			pending := ask(t.Context(), p, "book")
			id, _ := s.request(t)
			s.write(t, s.answer(id, no))
			check(t, pending, false, nil)
		})
		t.Run("D2.10_fragmented", func(t *testing.T) {
			prompt := tool.Prompt{Key: "proof", Subject: "café", Text: "Open?\nReally?"}
			ui := tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
				if r.Question != (tool.Confirmation{Prompt: prompt}) {
					t.Errorf("question changed: %#v", r)
				}
				return tool.Confirmed(false), nil
			})
			_, s := scripted(t, f, ui)
			line := s.question("x", `{"kind":"confirm","key":"proof","subject":"café","text":"Open?\nReally?"}`)
			for i := 0; i < len(line); i++ {
				s.write(t, line[i:i+1])
			}
			id, m := s.read(t)
			if f == stream.JSONRPC {
				m = m["result"].(map[string]any)
			} else if m["type"] != "reply" {
				t.Fatal(m)
			}
			if id != "x" || m["outcome"] != "answered" || m["answer"].(map[string]any)["confirmed"] != false {
				t.Fatalf("bad reply %s %v", id, m)
			}
		})
		t.Run("D2.11_joined", func(t *testing.T) {
			_, s := scripted(t, f, reply(tool.Confirmed(true), nil))
			s.write(t, s.question("a", confirm)+s.question("b", confirm))
			ids := map[string]bool{}
			for range 2 {
				id, _ := s.read(t)
				ids[id] = true
			}
			if !ids["a"] || !ids["b"] {
				t.Fatal(ids)
			}
		})
		t.Run("D2.12_reverse_order", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			first := ask(t.Context(), p, "a")
			a, subjectA := s.request(t)
			second := ask(t.Context(), p, "b")
			b, subjectB := s.request(t)
			if a == b || subjectA != "a" || subjectB != "b" {
				t.Fatal("request identities lost")
			}
			s.write(t, s.answer(b, yes))
			check(t, second, true, nil)
			s.write(t, s.answer(a, no))
			check(t, first, false, nil)
		})
		t.Run("D2.15_duplicate_and_D2.16_unknown", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			first := ask(t.Context(), p, "a")
			a, _ := s.request(t)
			s.write(t, s.answer(a, no))
			check(t, first, false, nil)
			second := ask(t.Context(), p, "b")
			b, _ := s.request(t)
			s.write(t, s.answer(a, no)+s.answer("unknown", no)+s.answer(b, yes))
			check(t, second, true, nil)
		})
	})
}

func TestBadQuestionDoesNotReachHandler(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		_, s := scripted(t, f, tool.InteractorFunc(func(_ context.Context, r tool.Request) (tool.Answer, error) {
			if r.Question != (tool.Confirmation{Prompt: download}) {
				t.Errorf("unexpected request %#v", r)
			}
			return tool.Confirmed(true), nil
		}))
		for _, q := range []string{
			`{"kind":"confirm","key":null}`,
			`{"kind":"confirm","options":[]}`,
			`{"kind":"select","options":[]}`,
			`{"kind":"select","options":[{"id":"a"},{"id":"a"}]}`,
			`{"kind":"select","options":[{"label":"no ID"}]}`,
			`{"kind":"other"}`,
		} {
			s.write(t, s.question("bad", q))
			id, m := s.read(t)
			code := m["error"].(map[string]any)["code"]
			if id != "bad" || (f == stream.JSONRPC && code != float64(-32602)) || (f == stream.PlainJSON && code != "invalid_question") {
				t.Fatal(m)
			}
		}
		if f == stream.JSONRPC {
			s.write(t, `{"jsonrpc":"2.0","method":"other","id":"unknown"}`+"\n")
			id, m := s.read(t)
			if id != "unknown" || m["error"].(map[string]any)["code"] != float64(-32601) {
				t.Fatal(m)
			}
		}
		s.write(t, s.question("ok", confirm))
		if id, m := s.read(t); id != "ok" || m["error"] != nil {
			t.Fatal(m)
		}
	})
}

type shortWriter struct{ net.Conn }

func (w shortWriter) Write(p []byte) (int, error) {
	return w.Conn.Write(p[:min(3, len(p))])
}

func TestShortWrites(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		a, b := pipe(t)
		p := stream.NewPeer(shortWriter{a}, nil, f)
		defer p.Close()
		q := stream.NewPeer(shortWriter{b}, reply(tool.Confirmed(true), nil), f)
		defer q.Close()
		check(t, ask(t.Context(), p, "å"), true, nil)
	})
}

func TestCancelDuringWrite(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		p, s := scripted(t, f, nil)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		wait := ask(ctx, p, "book")
		// Read a single byte. The unbuffered pipe now holds the writer
		// inside Write until Close interrupts it.
		if _, err := io.ReadFull(s.conn, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		cancel()
		check(t, wait, false, context.Canceled)
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		check(t, ask(t.Context(), p, "again"), false, io.ErrClosedPipe)
	})
}

func TestConnectionFailures(t *testing.T) {
	both(t, func(t *testing.T, f stream.Format) {
		t.Run("D2.17_invalid_frame", func(t *testing.T) {
			for _, line := range []string{"{", "{}", "[]", "{}{}", "\xff", `{"id":"a","id":"b","type":"reply","outcome":"unhandled"}`, `{"jsonrpc":"2.0","id":"a","result":{},"error":{}}`} {
				p, s := scripted(t, f, nil)
				wait := ask(t.Context(), p, "book")
				s.request(t)
				s.write(t, line+"\n")
				check(t, wait, false, stream.ErrProtocol)
			}
		})
		t.Run("truncated", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			wait := ask(t.Context(), p, "book")
			id, _ := s.request(t)
			s.write(t, strings.TrimSuffix(s.answer(id, yes), "\n"))
			s.conn.Close()
			check(t, wait, false, stream.ErrProtocol)
		})
		t.Run("D2.18_oversized_frame", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			wait := ask(t.Context(), p, "book")
			s.request(t)
			// Exceed the limit without sending a delimiter.
			s.write(t, strings.Repeat("x", 65537))
			check(t, wait, false, stream.ErrLimit)
		})
		t.Run("D2.18_option_limit", func(t *testing.T) {
			p, s := scripted(t, f, tool.InteractorFunc(func(context.Context, tool.Request) (tool.Answer, error) {
				t.Error("invalid question reached handler")
				return nil, tool.ErrUnhandled
			}))
			var rows []string
			for i := range 65 {
				rows = append(rows, fmt.Sprintf(`{"id":"%d"}`, i))
			}
			s.write(t, s.question("x", `{"kind":"select","options":[`+strings.Join(rows, ",")+"]}"))
			id, m := s.read(t)
			code := m["error"].(map[string]any)["code"]
			if id != "x" || (f == stream.JSONRPC && code != float64(-32003)) || (f == stream.PlainJSON && code != "limit_exceeded") {
				t.Fatal(m)
			}
			_, err := tool.Choose(t.Context(), p, body, rows, func(s string) tool.Option { return tool.Option{ID: s} })
			if !errors.Is(err, stream.ErrLimit) {
				t.Fatal(err)
			}
			_, err = tool.Confirm(t.Context(), p, tool.Prompt{Text: strings.Repeat("a", 65536)})
			if !errors.Is(err, stream.ErrLimit) {
				t.Fatal(err)
			}
		})
		t.Run("D2.19_EOF", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			first := ask(t.Context(), p, "a")
			second := ask(t.Context(), p, "b")
			s.request(t)
			s.request(t)
			s.conn.Close()
			check(t, first, false, io.EOF)
			check(t, second, false, io.EOF)
			check(t, ask(t.Context(), p, "c"), false, io.EOF)
		})
		t.Run("D2.20_late_approval", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			first := ask(ctx, p, "cancelled")
			id, _ := s.request(t)
			cancel()
			check(t, first, false, context.Canceled)
			second := ask(t.Context(), p, "active")
			next, _ := s.request(t)
			s.write(t, s.answer(id, yes)+s.answer(next, no))
			check(t, second, false, nil)
		})
		t.Run("D2.21_outgoing_limit", func(t *testing.T) {
			p, s := scripted(t, f, nil)
			var waiting []<-chan result
			var replies bytes.Buffer
			for i := range 8 {
				waiting = append(waiting, ask(t.Context(), p, fmt.Sprint(i)))
				id, _ := s.request(t)
				replies.WriteString(s.answer(id, yes))
			}
			check(t, ask(t.Context(), p, "ninth"), false, stream.ErrLimit)
			s.write(t, replies.String())
			for _, wait := range waiting {
				check(t, wait, true, nil)
			}
		})
		t.Run("D2.21_incoming_limit_and_close", func(t *testing.T) {
			started := make(chan struct{}, 8)
			stopped := make(chan struct{}, 8)
			p, s := scripted(t, f, tool.InteractorFunc(func(ctx context.Context, _ tool.Request) (tool.Answer, error) {
				started <- struct{}{}
				<-ctx.Done()
				stopped <- struct{}{}
				return nil, ctx.Err()
			}))
			for i := range 8 {
				s.write(t, s.question(fmt.Sprint(i), confirm))
				receive(t, started)
			}
			s.write(t, s.question("ninth", confirm))
			id, m := s.read(t)
			if id != "ninth" || m["error"] == nil {
				t.Fatal(m)
			}
			if err := p.Close(); err != nil {
				t.Fatal(err)
			}
			if len(stopped) != 8 {
				t.Fatalf("Close left handlers running, %d stopped", len(stopped))
			}
		})
	})
}
