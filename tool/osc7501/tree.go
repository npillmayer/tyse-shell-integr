package osc7501

import (
	"cmp"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/npillmayer/tyse-shell-integr/tool"
)

const (
	maxDepth   = 8
	maxRecords = 64
)

// NewTreeReporter reports one operation tree to w, with the same writer
// and app requirements as [NewReporter]. The caller must exclusively own
// the branch named by rootID, a single segment matching [A-Za-z0-9_.+-]{1,32}.
// The first root Started event clears that branch before reporting work.
//
// Children receive consecutive numeric segments in start order. A child's
// final status remains until its parent finishes. Finishing a parent removes
// its entire displayed subtree except the parent itself. Later observations
// from retired descendants are ignored, even if they are still running.
//
// The reporter retains at most 64 records across eight levels, counting
// the root. Children that exceed either limit and their descendants are
// omitted without changing the displayed ancestors or the work result.
func NewTreeReporter(w io.Writer, app, rootID string) (*Reporter, error) {
	if !validSegment.MatchString(rootID) {
		return nil, errors.New("osc7501: invalid root identifier")
	}
	r, err := NewReporter(w, app)
	if err != nil {
		return nil, err
	}
	r.rootID = rootID
	return r, nil
}

type node struct {
	id       string // terminal path, independent of the process-local operation ID
	parent   tool.OperationID
	children []tool.OperationID
	name     string
	activity string
	last     record
	finished bool
}

func (r *Reporter) start(e tool.Event, name string) {
	id := r.rootID
	if e.Parent == 0 {
		if len(r.nodes) != 0 {
			return // A reporter belongs to one root only.
		}
		if id != "" && !r.write(clearFrame(id)) {
			return
		}
	} else {
		parent := r.nodes[e.Parent]
		if id == "" || parent == nil || parent.finished || len(r.nodes) >= maxRecords {
			return
		}
		if strings.Count(parent.id, "/")+1 >= maxDepth {
			return
		}
		// All displayed children stay until their parent finishes. With
		// at most 63 children, even the longest path is 32 + 7*3 bytes.
		parent.children = append(parent.children, e.Operation)
		id = parent.id + "/" + strconv.Itoa(len(parent.children))
	}

	name = cmp.Or(singleLine(name), r.app)
	n := &node{id: id, parent: e.Parent, name: name, activity: name}
	r.nodes[e.Operation] = n
	r.report(n, record{state: "working", message: name, progress: indeterminate})
}

// A single OSC clear removes a whole branch. Mirror it locally without
// emitting redundant clears for grandchildren. Keep sibling order stable.
func (r *Reporter) clearChildren(n *node) bool {
	for _, child := range n.children {
		if !r.write(clearFrame(r.nodes[child].id)) {
			return false
		}
		r.forget(child)
	}
	n.children = nil
	return true
}

func (r *Reporter) forget(id tool.OperationID) {
	for _, child := range r.nodes[id].children {
		r.forget(child)
	}
	delete(r.nodes, id)
}
