// Package osc7501 reports a command's current status through the terminal
// [Program Status Protocol]. The application chooses a terminal writer and
// can use [tool.MultiObserver] to keep a separate log of all observations.
//
// [Program Status Protocol]: https://www.superlogical.com/rex/docs/build/program-status
package osc7501

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

// Reporter presents the first root operation it observes. [NewReporter]
// reports just that operation. [NewTreeReporter] also reports its descendants.
// Use a new reporter for each command and call it from one goroutine at a time.
type Reporter struct {
	w      io.Writer
	app    string
	rootID string // empty for the default terminal record
	nodes  map[tool.OperationID]*node
	err    error
}

// NewReporter writes the root operation to the terminal's default record
// and ignores children. It selects w as the sole destination for reports.
// Writes are synchronous. The caller owns w and should choose a writer
// that returns promptly and stays separate from machine-readable output.
// The reporter never probes the terminal or reads input.
// The stable application identifier app must match [A-Za-z0-9_.+-]{1,32}.
func NewReporter(w io.Writer, app string) (*Reporter, error) {
	if w == nil {
		return nil, errors.New("osc7501: nil writer")
	}
	if !validSegment.MatchString(app) {
		return nil, errors.New("osc7501: invalid application identifier")
	}
	return &Reporter{w: w, app: app, nodes: make(map[tool.OperationID]*node)}, nil
}

// Observe writes a complete report whenever the visible status changes.
// Diagnostics, publications and readiness leave the current activity intact.
// Each operation's Finished event determines only its own outcome.
func (r *Reporter) Observe(e tool.Event) {
	if r == nil || r.w == nil || r.err != nil || e.Operation == 0 {
		return
	}
	n := r.nodes[e.Operation]
	if n == nil {
		if start, ok := e.Payload.(tool.Started); ok {
			r.start(e, start.Name)
		}
		return
	}
	if n.finished || e.Parent != n.parent {
		return
	}

	next := record{state: "working", message: n.activity, progress: indeterminate}
	switch p := e.Payload.(type) {
	case tool.PhaseChanged:
		n.activity = cmp.Or(singleLine(p.Message), n.name)
		next.message = n.activity
	case tool.Progress:
		next.setProgress(p)
	case tool.Finished:
		var detail string
		switch p.Outcome {
		case tool.Succeeded:
			next.state, detail = "done", "completed"
		case tool.Failed:
			next.state, detail = "error", "failed"
		case tool.Cancelled:
			next.state, detail = "idle", "cancelled"
		case tool.TimedOut:
			next.state, detail = "error", "timed out"
		default:
			return
		}
		next.message = withDetail(n.name, detail)
		if !r.clearChildren(n) {
			return
		}
		n.finished = true
	default:
		return
	}
	r.report(n, next)
	if n.finished && n.parent == 0 {
		r.w = nil // Leave the final root record in place.
		r.nodes = nil
	}
}

// Inconsistent quantities leave the activity visible without a percentage.
func (s *record) setProgress(p tool.Progress) {
	switch {
	case p.Total == 0 && p.Done >= 0:
		count := fmt.Sprintf("— %d %s", p.Done, singleLine(p.Unit))
		s.message = withDetail(s.message, singleLine(count))
	case p.Total > 0 && p.Done >= 0 && p.Done <= p.Total:
		// Compute floor(100*done/total) exactly even near MaxInt64.
		hi, lo := bits.Mul64(uint64(p.Done), 100)
		percent, _ := bits.Div64(hi, lo, uint64(p.Total))
		s.progress = int(percent)
	}
}

func (r *Reporter) report(n *node, next record) {
	if n.id != "" {
		next.id = n.id
		next.title = clip(n.name, maxTitle)
	}
	if next == n.last {
		return
	}
	n.last = next
	r.write(next.encode(r.app))
}

// Each frame is one write. A failed clear must also stop the rest of the
// current event's writes, including the parent's final report.
func (r *Reporter) write(frame []byte) bool {
	n, err := r.w.Write(frame)
	if err == nil && n != len(frame) {
		err = io.ErrShortWrite
	}
	r.err = err
	return err == nil
}

// Err returns the first delivery error. After an error the reporter stops
// writing. The application still decides the result of the operation.
func (r *Reporter) Err() error { return r.err }
