// Package stream delegates [tool.Interactor] calls over a duplex byte stream.
// Both endpoints use the same explicitly selected format. Each owns its
// connection and can ask questions while serving the other endpoint.
//
// D2 uses one compact UTF-8 JSON object per line, up to 64 KiB before the
// newline. Each peer allows 8 calls in each direction and 64 options per
// selection. Cancellation ends the local wait. It does not recall a question
// already sent. Closing the connection cancels all incoming handlers.
package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// Format selects the message envelope for both directions.
type Format int

const (
	PlainJSON Format = iota // Typed ask, reply and error objects.
	JSONRPC                 // JSON-RPC 2.0 interaction.ask subset with string IDs.
)

const (
	maxPending = 8
	maxOptions = 64
	maxFrame   = 64 * 1024
)

var (
	// ErrProtocol identifies a malformed frame or incompatible envelope.
	ErrProtocol = errors.New("stream: protocol error")
	// ErrLimit identifies a size or concurrency limit.
	ErrLimit = errors.New("stream: limit exceeded")
)

// Peer implements [tool.Interactor]. Calls to Ask may overlap.
type Peer struct {
	conn     io.ReadWriteCloser
	codec    codec
	local    tool.Interactor
	ctx      context.Context
	cancel   context.CancelCauseFunc
	writes   chan frame
	workers  sync.WaitGroup
	once     sync.Once
	closeErr error

	mu      sync.Mutex
	seq     uint64
	pending map[string]chan message
	serving map[string]bool
}

type frame struct {
	ctx  context.Context
	data []byte
}

// NewPeer starts reading conn and takes ownership of it. Closing conn must
// interrupt blocked reads and writes. The local interactor must support
// concurrent calls and return on context cancellation. A nil local interactor
// leaves all incoming questions unhandled. The caller must Close the peer.
func NewPeer(conn io.ReadWriteCloser, local tool.Interactor, format Format) *Peer {
	ctx, cancel := context.WithCancelCause(context.Background())
	p := &Peer{
		conn: conn, local: local, ctx: ctx, cancel: cancel,
		writes:  make(chan frame, 2*maxPending),
		pending: make(map[string]chan message),
		serving: make(map[string]bool),
	}
	switch format {
	case PlainJSON:
		p.codec = plainJSON{}
	case JSONRPC:
		p.codec = jsonRPC{}
	default:
		p.stop(fmt.Errorf("%w: unknown format %d", ErrProtocol, format))
		return p
	}
	p.workers.Go(p.readLoop)
	p.workers.Go(p.writeLoop)
	return p
}

// Ask delegates a question and waits for its own reply. Only an explicit
// unhandled reply permits a surrounding [tool.Chain] to continue.
func (p *Peer) Ask(ctx context.Context, req tool.Request) (tool.Answer, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	if err := context.Cause(p.ctx); err != nil {
		p.mu.Unlock()
		return nil, err
	}
	if len(p.pending) == maxPending {
		p.mu.Unlock()
		return nil, ErrLimit
	}
	p.seq++
	id := "q-" + strconv.FormatUint(p.seq, 10)
	reply := make(chan message, 1)
	p.pending[id] = reply
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
	}()

	if err := p.send(ctx, message{id: id, ask: true, req: req}); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case m := <-reply:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if m.err == deferred {
			return nil, &tool.InputRequired{Request: req}
		}
		if m.err != nil {
			return nil, m.err
		}
		if !validAnswer(req, m.answer) {
			return nil, tool.ErrInvalidAnswer
		}
		return m.answer, nil
	}
}

// Close interrupts I/O, releases pending calls and joins the workers. Call
// it from the owner of the peer, outside the local interactor.
func (p *Peer) Close() error {
	p.stop(io.ErrClosedPipe)
	p.workers.Wait()
	return p.closeErr
}

func (p *Peer) stop(err error) {
	p.once.Do(func() {
		p.cancel(err)
		p.mu.Lock()
		for id, ch := range p.pending {
			ch <- message{err: err}
			delete(p.pending, id)
		}
		p.mu.Unlock()
		p.closeErr = p.conn.Close()
	})
}

func (p *Peer) readLoop() {
	r := newFrameReader(p.conn)
	for {
		data, err := r.next()
		if err != nil {
			p.stop(err)
			return
		}
		m, err := p.codec.decode(data)
		if err != nil {
			p.stop(err)
			return
		}
		if p.ctx.Err() != nil {
			return
		}
		if m.ask {
			p.dispatch(m)
			continue
		}

		// Retire the ID before processing the next frame. Unknown, late and
		// duplicate replies can never complete another call, even on EOF.
		p.mu.Lock()
		if ch := p.pending[m.id]; ch != nil {
			delete(p.pending, m.id)
			ch <- m
		}
		p.mu.Unlock()
	}
}

// Only the reader admits new work. Never wait here for a handler or a write:
// the other side may need us to read its reply to a nested question.
func (p *Peer) dispatch(m message) {
	p.mu.Lock()
	if p.serving[m.id] {
		p.mu.Unlock()
		p.stop(fmt.Errorf("%w: duplicate active request ID", ErrProtocol))
		return
	}
	if len(p.serving) == maxPending {
		m.err = ErrLimit
	}
	if m.err != nil {
		p.mu.Unlock()
		p.respond(message{id: m.id, err: m.err})
		return
	}
	p.serving[m.id] = true
	p.mu.Unlock()

	p.workers.Go(func() {
		response := message{id: m.id, err: tool.ErrUnhandled}
		if p.local != nil && p.ctx.Err() == nil {
			response.answer, response.err = p.local.Ask(p.ctx, m.req)
			// Reject an unoffered resource before sending its ID. The
			// requesting peer checks against its own copy as well.
			if response.err == nil && !validAnswer(m.req, response.answer) {
				response.answer, response.err = nil, tool.ErrInvalidAnswer
			}
		}
		p.mu.Lock()
		delete(p.serving, m.id)
		p.mu.Unlock()
		p.respond(response)
	})
}

func (p *Peer) respond(m message) {
	if err := p.send(p.ctx, m); err != nil {
		p.stop(err)
	}
}

func (p *Peer) send(ctx context.Context, m message) error {
	data, err := p.codec.encode(m)
	if err != nil {
		return err
	}
	if len(data) > maxFrame {
		return fmt.Errorf("%w: frame too large", ErrLimit)
	}
	if err := context.Cause(p.ctx); err != nil {
		return err
	}
	select {
	case p.writes <- frame{ctx, append(data, '\n')}:
		return nil
	default:
		return fmt.Errorf("%w: write queue full", ErrLimit)
	}
}

func (p *Peer) writeLoop() {
	for {
		select {
		case <-p.ctx.Done():
			return
		case f := <-p.writes:
			if f.ctx.Err() != nil {
				continue
			}
			if err := writeFrame(p.conn, f.data); err != nil {
				p.stop(err)
				return
			}
		}
	}
}
