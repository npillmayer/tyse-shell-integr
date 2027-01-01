# A Go API for interaction and delegation between tools

**Status** · Design proposal for `tyse-shell-integr` · 31 December 2026

Experiment [D1](#experiment-plan) implements local interaction in
[`tool`](../tool). [D2](#d2-results) experiments with delegation over a
duplex stream in [`tool/stream`](../tool/stream). The broader Go API,
process integration and Rex support remain sketches for review.

Suppose a font search finds two suitable faces. In a terminal, the author can
choose one by number. Under a build supervisor, the project may already contain
an approved choice. In Rex, a native picker could show both faces. The Go code
that asks the question should be the same in all three cases.

**A tool owns the decision it needs and validates the answer. Its caller supplies
the means to get that answer.** A caller can answer locally, consult policy or
delegate to its own caller, even across a process boundary. Observers can follow
the work without gaining the power to answer questions.

**Design direction.** Treat interaction as a first-class concern in a
general-purpose Go library under this repository. Rex is the first
integrated environment we want to support. The package name is `tool`.
Names, signatures and transports remain experimental. Keep the
experiment in this repository under one module. Extraction can wait until
experience with multiple consumers makes the boundary clear.

[Toolchain](#toolchain-and-evidence) · [Go API](#go-api-sketch) ·
[Delegation](#how-delegation-works) · [Results](#observations-and-results) ·
[Transport](#communication-between-processes) ·
[Rex](#integration-with-rex) · [Experiments](#experiment-plan)

## Toolchain and evidence

TySE is a Go typesetter for HTML and CSS. The goal for the TySE Manual is
to produce a website and a paginated book from the same manuscript. Hugo,
a static site generator, prepares HTML. The adapter assembles ordered content,
styles and resolved fonts for TySE. Authors keep their editors and build
systems while the tools exchange status, decisions and finished artifacts.

[Rex](https://www.superlogical.com/rex/docs/what-is-rex) combines persistent
terminal sessions with scriptable controls and client applications. A Rex
**block** is a pane, usually a terminal attached to a process. A **host** in
the proposed Go API is the set of facilities supplied by a caller. The caller
can be a Go function, a supervising process or an interactive environment.

The following observations come from the sibling checkouts. Links into those
repositories assume they are checked out beside `tyse-shell-integr`.

| Component | Available today | What we want to explore |
| --- | --- | --- |
| [fontfind](../../fontfind/cmd/fontfind/README.md) | Finds a match, reports metadata and confidence, inspects, obtains and collects fonts. Collection writes a resolved `fonts.yaml` and can return a JSON report. | Offer alternatives as typed choices, report progress and delegate decisions. |
| [Hugo adapter](../../hugo-adapter/README.md), executable `tyse-hugo` | Runs Hugo, prepares a publication, reuses approved font bytes, supervises TySE, validates the PDF with qpdf and selects a committed revision. Offers versioned JSON results and status. | Route child questions, enforce project policy and report nested operations. |
| [TySE](../../tyse/README.md), executable `tyse` | Accepts explicit HTML or a prepared publication with templates and fonts. Renders through `docrender`, replaces the destination atomically and reports page and glyph counts on stderr. | Report phases, measured progress, diagnostics and the final output to a caller or terminal. |
| [PDF preview](../../hugo-adapter/internal/preview/README.md), currently `tyse-hugo serve` | Serves committed PDFs on loopback. A browser receives full state snapshots via Server-Sent Events (SSE). Builds run separately. | Announce readiness, select a revision and connect a viewer to the right client. |

The [adapter qualification](../../hugo-adapter/doc/OINK-INTEGR-PLAN.md) covers a
specific English chapter fixture with Hugo 0.170.1 and the OINK theme 1.7.0. The
[Manual website](../../tyse-manual/doc/website.md) uses Hugo 0.173.1 and OINK
1.9.2. Use a disposable known-compatible fixture when testing integration.
The [browser observations](../../hugo-adapter/doc/qualification/p14/browser-smoke.json)
establish successful wrapper updates and recovery. Actual PDF pixels, page and
zoom retention still need desktop checks. Automatic rebuild scheduling remains
separate work.

### Boundaries

| Proposed package in this repository | Responsibility |
| --- | --- |
| `tool` | Operations, observations, typed questions and answers, policy composition, diagnostics and artifact descriptions. Aim for standard library dependencies only. |
| `tool/stream` | Encode and dispatch requests, replies and observations over supplied byte streams. |
| `tool/subprocess` | Give a child access to its host through explicitly inherited channels. Integrate with the caller's process runner. |
| `console`, `osc7501`, `rex` | Present text, report terminal status, or invoke Rex actions. Each depends on the core. |
| `tooltest` | Supply scripted answers, capture observations and check unanticipated questions. |

Applications choose adapters at startup. Keep Go types for fonts, pagination,
workspaces and PDF rendering with their owners. A CLI may translate existing
domain callbacks into observations. Low-level layout code should have no
dependency on Rex, Lua, a CLI framework or a particular observer.

The application owns durable workflow state, authority to change resources,
exit codes, command result formats, process supervision and service endpoints.
A viewer consumes finished output. It does not repeat shaping or pagination.
Capability discovery, persistent history, document inspection, file watching
and graphics rendering can evolve independently.

## Go API sketch

The examples use `tool` as shorthand for
`github.com/npillmayer/tyse-shell-integr/tool`. Signatures omit bodies, private
fields and some supporting types. Examples show call sites in the respective
tools. Names such as `findCandidates`, `describeChanges` and `resourceID` stand
for application-specific work. The snippets are independent illustrations.

### Supply facilities once

```go
type Host struct {
    App        string
    Observer   Observer
    Interactor Interactor
}

type Observer interface {
    Observe(Event)
}

type Interactor interface {
    Ask(context.Context, Request) (Answer, error)
}

type ObserverFunc func(Event)
type InteractorFunc func(context.Context, Request) (Answer, error)

func MultiObserver(observers ...Observer) Observer
func Chain(interactors ...Interactor) Interactor
```

`ObserverFunc` and `InteractorFunc` would adapt ordinary functions to the
interfaces. `MultiObserver` distributes a fact to multiple listeners. `Chain`
routes a question to **one** responsible answerer. A zero-value host discards
observations and returns a typed `*InputRequired` when an answer is needed.
It never infers consent or opens a terminal.

For example, the same search could be called with either host.

```go
local := tool.Host{
    App:        "fontfind",
    Observer:   console.NewReporter(os.Stderr),
    Interactor: console.NewPrompter(os.Stdin, os.Stderr),
}

integrated := tool.Host{
    App: "fontfind",
    Observer: tool.MultiObserver(
        osc7501.NewReporter(terminal),
        stream.NewObserver(eventWriter),
    ),
    Interactor: tool.Chain(projectPolicy, rex.NewInteractor(client)),
}
```

The caller chooses streams and checks whether a terminal is available.
`terminal` here is a designated terminal writer. Keep control sequences out of
JSON, redirected logs and artifact bytes. When several outputs share a terminal,
serialize complete writes.

### Scope an operation

```go
func Run[T any](ctx context.Context, host Host, name string,
    work func(context.Context, *Operation) (T, error)) (T, error)

func Do(ctx context.Context, host Host, name string,
    work func(context.Context, *Operation) error) error

func Child[T any](ctx context.Context, parent *Operation, name string,
    work func(context.Context, *Operation) (T, error)) (T, error)
```

`Run` brackets work with start and finish observations. It preserves the
application's result **even when the application also returns an error**.
`Do` covers work with no returned value. `Child` creates a new operation with
a parent ID and inherited facilities. Pass `context.Context` explicitly for
cancellation and deadlines. Passing `*Operation` alongside it makes the
interaction dependency visible. A consumer that only reports progress can
accept its own narrower interface.

```go
func (op *Operation) ID() OperationID
func (op *Operation) Observer() Observer
func (op *Operation) Interactor() Interactor

func (op *Operation) Phase(key, message string)
func (op *Operation) Count(done int64, unit string)
func (op *Operation) Progress(done, total int64, unit string)
func (op *Operation) Info(message string)
func (op *Operation) Diagnostic(d Diagnostic)
func (op *Operation) Published(a Artifact)
func (op *Operation) Ready(e Endpoint)

func (op *Operation) Confirm(ctx context.Context, p Prompt) (bool, error)
func (op *Operation) Input(ctx context.Context, p Prompt) (string, error)
func (op *Operation) Choose(ctx context.Context, q Selection) (string, error)
```

### Ask for a decision

```go
type Prompt struct {
    Key     string
    Text    string
    Detail  string
    Subject string
}

type Option struct {
    ID          string
    Label       string
    Description string
    Detail      string
}

type Confirmation struct{ Prompt }
type Selection struct {
    Prompt
    Options []Option
}
type MultipleSelection struct {
    Prompt
    Options []Option
    Min, Max int
}
type TextInput struct {
    Prompt
    Initial string
}

type Request struct {
    ID        RequestID
    Operation OperationID
    Origin    string
    Question  Question
}

func (r Request) Key() string

type Confirmed bool
type Selected string
type SelectedMany []string
type EnteredText string

type InputRequired struct {
    Request Request
}
```

`Question` and `Answer` stand for closed sets of the four variants above.
`InputRequired` implements `error`. The prompt key names a semantic decision,
such as `font.body`. Text and detail are for people. The subject identifies the
specific object under review. A request ID identifies one exchange. A new
attempt gets a fresh ID even when it asks the same question.

Free generic functions let the caller keep its Go values while the interaction
provider sees only descriptions.

```go
func Choose[T any](ctx context.Context, op *Operation, p Prompt,
    candidates []T, describe func(T) Option) (T, error)

func ChooseMany[T any](ctx context.Context, op *Operation, p Prompt,
    candidates []T, describe func(T) Option) ([]T, error)
```

Before asking, capture a stable mapping from unique, nonempty option IDs to
the offered values. Keep those values valid for the duration of the request.
Validate answer kind, membership, cardinality and duplicates before returning
anything. The tool still checks that a resource is current and usable before
acting. Optional richer presentation, such as a font specimen, can be explored
after the text-only contract works.

### Example 1 · fontfind keeps the selected resource

Suppose a new query produces several [matching results](../../fontfind/matching/match.go).
The existing matcher selects one. Enumeration of alternatives is a separate
extension for this example.

```go
face, err := tool.Run(ctx, host, "select-font",
    func(ctx context.Context, op *tool.Operation) (matching.Result, error) {
        op.Phase("discovery", "Searching font catalogs")
        matches, err := findCandidates(ctx, request)
        if err != nil {
            return matching.Result{}, err
        }

        return tool.Choose(ctx, op,
            tool.Prompt{Key: "font.body", Text: "Choose the body typeface"},
            matches,
            func(m matching.Result) tool.Option {
                return tool.Option{
                    ID:          resourceID(m),
                    Label:       m.Actual.Family,
                    Description: m.Explanation,
                    Detail:      fmt.Sprint(m.Confidence),
                }
            },
        )
    },
)
```

`face` retains its original font resource, provenance and preparation plan.
Two faces can share a family label. The identity function must distinguish
resources, collection faces and relevant variation settings. No font bytes or
open file handles travel with a question.

## How delegation works

A delegating interactor implements the same `Ask` method as a local prompter.
A dispatcher at the other end calls the parent's interactor and sends its
outcome back. An intermediate parent may itself be a child. Only the outermost
participant that presents the question needs to know about the UI.

![A child keeps the candidate values and sends question q-17 to the parent. The parent checks project policy, asks its host if needed and sends one reply for q-17.](diagrams/tool-delegation.svg)

[Graphviz source](diagrams/tool-delegation.dot)

In this proposed example, `fontfind` offers an interactive search under
`tyse-hugo`. The parent's project policy may recognize an approved face. If
the policy has no answer, the caller can offer a Rex picker, a console or a
further delegation. Selecting a face still leaves acquisition and application
of a font set as distinct decisions.

### Delegation policy

A chain tries handlers in order. **Only `ErrUnhandled` passes a question to
the next handler.** A refusal cannot be bypassed by trying a more permissive
interactor. A request unhandled by the entire chain becomes `*InputRequired`.

```go
policy := tool.InteractorFunc(
    func(ctx context.Context, req tool.Request) (tool.Answer, error) {
        switch req.Question.(type) {
        case tool.Confirmation:
            if req.Key() == "font.download" {
                return tool.Confirmed(false), nil
            }
        case tool.Selection:
            if req.Key() == "font.body" {
                return approvedBodyFont(ctx, req)
            }
        }
        return nil, tool.ErrUnhandled
    },
)

childHost := tool.Host{
    App:        "fontfind",
    Observer:   op.Observer(),
    Interactor: tool.Chain(policy, op.Interactor()),
}
```

`req.Key()` reads the embedded prompt key. The parent binds the trusted
origin and permitted operations to the child it launched. Here the policy is
scoped to that child. `approvedBodyFont` must check the project, subject and
current options against an actual approval. A familiar key or a matching
label by itself confers no authority.

| Situation | What the application receives |
| --- | --- |
| Yes or explicit No | `true, nil` or `false, nil` from `Confirm` |
| A valid selection | The offered ID, or the original typed value from `tool.Choose` |
| User closes a prompt | `ErrDismissed` |
| Handler has no applicable rule | `ErrUnhandled` inside the chain |
| No handler can answer, or a decision is deliberately deferred | `*InputRequired` with the request, discoverable through `errors.As` |
| Host cannot present the question kind | Explicit unsupported outcome. A host may arrange an alternative before presenting it. |
| Cancellation or deadline | `context.Canceled` or `context.DeadlineExceeded` |
| Wrong answer type, obsolete option or invalid count | `ErrInvalidAnswer` |
| Broken transport or UI failure | A provider error with the cause preserved locally |

Treat the interactor as the sole return path for answers. Observation of
`Waiting` grants no right to respond. Keep answer values, raw logs, secrets
and private paths out of general event streams. Exclude credentials from the
first interaction vocabulary.

### Live and deferred decisions

The choice depends on what must survive the wait. Live selection is useful
while a process owns a list of candidates and can afford to wait. Deferred
review is useful when the application can retain a stable plan, release locks
and check the plan again later.

![A live search waits for a valid option within its deadline. Deferred approval retains a plan, exits, then checks the exact plan and revision before committing. Invalid or stale choices leave the current selection unchanged.](diagrams/tool-decision-lifetime.svg)

[Graphviz source](diagrams/tool-decision-lifetime.dot)

This matters immediately. [Font collection](../../fontfind/collection/collect.go)
holds an exclusive project lock. The [adapter runner](../../hugo-adapter/internal/process/process.go)
enforces timeouts and process-group cleanup. Ask before entering a critical
section or after releasing it. Keep the enclosing deadline in force. A
service awaiting the next command is idle. A running operation that actually
needs an answer is waiting. A command that has returned `InputRequired` has
finished its current attempt.

### Example 2 · reviewing a retained font plan in the Hugo adapter

The adapter's [plan and apply methods](../../hugo-adapter/internal/app/fonts.go)
already support two invocations. A proposed interactive review command could
also offer a live confirmation after planning has completed.

```go
plan, err := fonts.Plan(ctx, settings, env, "")
if err != nil {
    return err
}

yes, err := op.Confirm(ctx, tool.Prompt{
    Key:     "fonts.accept",
    Text:    "Accept the proposed font set?",
    Detail:  describeChanges(plan.Candidate.Delta),
    Subject: plan.Reference.ID,
})
if err != nil {
    return err
}
if !yes {
    op.Info("Keeping the previously accepted font set")
    return nil
}

_, err = fonts.Apply(ctx, settings, env, plan.Reference)
return err
```

For unattended review, the caller can return the outstanding request together
with the retained plan ID. The author can later inspect `tyse-hugo fonts plan show ID`
and issue `tyse-hugo fonts apply ID` using the full reviewed ID. The application owns
this continuation. A generic request ID cannot recreate a terminated Go
function or authorize a later change.

[Apply](../../hugo-adapter/internal/fontset/accepted.go) checks the target,
requirements, policy and previous accepted revision. A stale proposal requires
a new review. Ordinary builds continue to reuse accepted fonts. They must
never turn a missing prerequisite into implicit discovery, approval or download.

## Observations and results

An event records a transition. A snapshot answers what is true now, including
after a missed event. A result describes the tool's work. Keep these separate
so that a terminal, a supervisor and a reconnecting browser can each consume
the information they need.

```go
type Event struct {
    Operation OperationID
    Parent    OperationID
    Sequence  uint64
    Time      time.Time
    Payload   EventData
}
```

The proposed `EventData` variants have the following meanings.

| Event | Information |
| --- | --- |
| `Started`, `PhaseChanged` | Application, operation name, stable phase key and short human description |
| `Progress` | Completed count, optional total and unit. Preserve the count when no percentage is meaningful. |
| `Diagnostic` | Severity, stable code, safe message and optional phase, source location and advice |
| `Waiting`, `Resumed` | Outstanding request identity and kind, then its resolution when execution continues |
| `Published` | Role, media type and optional identity or permitted locator of a committed output |
| `Ready` | Service name and reachable endpoint in the producer's environment |
| `Finished` | One terminal outcome such as success, failure, cancellation, timeout, supersession or input required |

The operation coordinates waiting and resumption around `Ask`. A policy that
answers immediately need not trigger a visible prompt. Give events a sequence
within their originating operation. Preserve ordering there without promising
global ordering across processes. Parent progress need not equal the average
of child percentages. Snapshot storage, recovery and retention belong to the
application. Start with best-effort observers. Bound slow consumers, coalesce
progress and obtain authoritative outcomes from the command result or a fresh
snapshot. A lost display update cannot roll back a publication.

### Example 3 · reporting TySE work

```go
summary, err := tool.Run(ctx, host, "typeset",
    func(ctx context.Context, op *tool.Operation) (typeset.Summary, error) {
        op.Phase("input", "Reading publication")
        result, err := renderPublication(ctx, op, opts, output)
        if err != nil {
            return result, err
        }
        op.Published(tool.Artifact{
            Role: "document", MediaType: "application/pdf", Path: output,
        })
        return result, nil
    },
)
```

`renderPublication` stands for instrumented application code around
[page selection and painting](../../tyse/internal/typeset/render.go) and
[atomic output replacement](../../tyse/internal/typeset/output.go).
During pagination it could call `op.Count(17, "pages")`. Once a total is
known it could call `op.Progress(17, 84, "pages")` during painting.
The command keeps its own `typeset.Summary`. Report an output only after
the destination has been replaced.

Publication is scoped to the producer. TySE may have written a complete PDF
in a job directory while the Hugo adapter still needs to validate it. Only
the adapter can announce its selection as a publication revision. A forwarded
child event must preserve that distinction.

### Example 4 · a preview service

```go
op.Ready(tool.Endpoint{Name: "preview", URL: previewURL})

revision, err := tool.Choose(ctx, op,
    tool.Prompt{Key: "preview.revision", Text: "Which proof should open?"},
    revisions, describeRevision,
)
```

The first call belongs in a service when it can accept requests. The second
belongs in a hypothetical interactive viewer or controller. The current
server prints its [startup URL to stderr](../../hugo-adapter/internal/cli/preview.go)
and emits its final CLI result on shutdown. A readiness event would avoid
scraping that message. Readiness says nothing about whether a PDF exists.

Always ask three questions independently. Did the command succeed? What did
it publish? Which artifact is selected now?

* [fontfind](../../fontfind/collection/collect.go) can publish a usable
  mapping and later encounter a cleanup failure.
* [TySE](../../tyse/internal/cli/cli.go) can fail to write a completion
  message after the new PDF is in place.
* [The adapter](../../hugo-adapter/internal/app/workflow.go) can fail a new
  request while the [preview snapshot](../../hugo-adapter/internal/preview/source.go)
  still identifies an older successful PDF. Check `Published` on the workflow
  result and `pdf_matches_latest` in preview. Neither proves freshness against
  edits made since the last request.

## Communication between processes

The Go call `Ask(ctx, req)` can remain synchronous. Its transport has to keep
receiving messages while a question is open. If the parent waits for the
child to exit before reading the question, both processes can wait forever.

### Choose a transport for each invocation

| Invocation | Candidate arrangement | Trade-off |
| --- | --- | --- |
| Ordinary one-shot command | Arguments in, existing result and exit status out | Simple scripting. An unanswered question can be returned for deferred review. |
| Child of a Go supervisor | Two inherited anonymous pipes dedicated to tool messages | Preserves current standard streams. Requires cooperation at process launch. |
| Child of a Lua or editor script | Explicit protocol mode over stdin and stdout, with stderr for human diagnostics | Direct duplex communication. The caller must understand the protocol instead of expecting plain command output. |
| Independently started tools | Unix domain socket, local TCP or HTTP | Useful when processes do not share a launcher. Requires discovery, ownership, access control and lifecycle decisions. |
| Occasional external prompt | Invoke a configured helper, supply a question and read its answer | Simple for one question, with process startup and environment selection on each call. |
| Review across invocations | Retained application record and explicit follow-up command | A durable, inspectable decision with application-specific revalidation. |

Prefer inherited pipes for the Go supervisor experiment on Darwin and Linux.
[Go's `exec.Cmd.ExtraFiles`](https://pkg.go.dev/os/exec#Cmd) maps extra files
to child descriptors starting at 3 and does not support Windows. The stream
contract should also work over portable standard streams. The following
numbers illustrate the child's perspective when these are the first two
extra files.

| Child descriptor | Child uses it for | Parent responsibility |
| --- | --- | --- |
| 0 | Existing stdin contract | Preserve existing input policy |
| 1 | Existing result, for instance `fontfind collect --json` | Capture and validate the single result as before |
| 2 | Conventional diagnostics | Drain independently and keep private logs private |
| 3 | Write observations and interaction requests | Read continuously and dispatch |
| 4 | Read replies and cancellation | Serialize and flush complete messages |

The parent explicitly passes the protocol version and descriptor assignments
through its controlled launch configuration. No process should guess that an
open descriptor is a tool channel. Close unused ends promptly. Give each
participating descendant a fresh link so that only one peer reads each stream.
Keep transient invocation data separate from durable decision identities.
The [adapter's invocation records](../../hugo-adapter/internal/process/identity.go)
already bind arguments and environment. Account for any new launch settings
when testing reproducibility.

### Integrate with an existing runner

The proposed child-side lookup distinguishes an ordinary standalone launch
from a failed supervisory connection.

```go
host, connected, err := subprocess.InheritedHost("fontfind")
if err != nil {
    return err
}
if !connected {
    host = consoleHost()
}
```

On the parent side consider `subprocess.NewLink(op, childHost)`. The link
would expose child files and environment entries, a `Serve` operation, and
explicit close and wait facilities. The parent attaches these to its existing
runner. The runner still owns start, exit status, output limits, deadlines,
signals, process-group cleanup and privacy. The link owns its own I/O and
pending requests. Its shutdown must be bounded independently of `cmd.Wait`.

The dispatcher binds the child operation to the trusted parent, associates
each request with its link and invokes `childHost.Interactor`. If the parent
forwards to another peer, it can allocate a new outbound ID and keep a mapping
to the inbound link and ID. This allows two children to use `q-17` concurrently.
Preserve the originating operation through the route, cap delegation depth
and reject cycles. Only the original child resolves the chosen option into
its local Go object.

### Candidate message exchange

Compare plain typed JSON envelopes with [JSON-RPC 2.0](https://www.jsonrpc.org/specification).
For the first design trial, use one compact JSON object per line, UTF-8,
with explicit limits on frame size, options and outstanding requests.
JSON-RPC supplies request IDs, replies, notifications and errors. Framing,
handshake, cancellation and authorization remain our responsibility. Both
peers must be able to issue requests during another call.

Here a child issues a reverse request while its parent is supervising a job.
The objects are expanded for readability. The host should expose only safe
display metadata.

```json
{
  "jsonrpc": "2.0",
  "id": "q-17",
  "method": "interaction.ask",
  "params": {
    "operation": "op-42",
    "origin": "fontfind",
    "question": {
      "kind": "select",
      "key": "font.body",
      "text": "Choose the body typeface",
      "options": [
        {"id": "face-1", "label": "Gentium Plus", "detail": "Installed"},
        {"id": "face-2", "label": "Libertinus Serif", "detail": "Installed"}
      ]
    }
  }
}
```

The parent returns a selected ID on the same connection.

```json
{
  "jsonrpc": "2.0",
  "id": "q-17",
  "result": {"outcome": "answered", "answer": {"selected": "face-2"}}
}
```

Other normal interaction outcomes can travel in `result.outcome`, including
`dismissed`, `deferred`, `unsupported` and `cancelled`. Reserve protocol
errors for invalid messages and handler failures. Progress and diagnostics
can use notifications. A separate opt-in protocol mode could carry the
initial command and final result as well. The inherited-pipe experiment
leaves them on their existing channels.

[Git's external prompt helper](https://git-scm.com/docs/gitcredentials)
illustrates delegation to a separate program. [MCP elicitation](https://modelcontextprotocol.io/specification/2025-11-25/client/elicitation)
shows how a client can mediate structured questions. These are precedents.
The proposed library has no dependency on either.

### Failure and concurrency rules to test

1. **Start explicitly.** Agree on version and supported question kinds
   before accepting work. A malformed or broken advertised link fails
   explicitly. Opening an unrelated terminal as a fallback could address
   the wrong user.
2. **Keep the reader available.** Dispatch blocking interactions outside
   the read loop. Drain stdout and stderr independently. Serialize writes,
   handle partial and combined frames, and bound queues. A blocked progress
   consumer must leave a route for replies and cancellation.
3. **Own each question once.** Queue human prompts when several children
   need attention. Validate link, request ID, option set and subject.
   Accept at most one answer. Ignore late or duplicate replies and reject
   malformed replies. Do not retry a side effect because a reply was lost.
4. **Propagate cancellation.** A Go context stays local. A peer signals
   cancellation explicitly and the receiver cancels the corresponding
   local wait. End a child prompt when the child exits. On EOF, wake all
   pending callers with a connection error unless already resolved. Join
   communication workers and close descriptors even on launch failure.
5. **Limit authority.** Bind permitted question kinds and operations at the
   parent. Treat child descriptions and IDs as data. Never interpolate them
   into shell commands. Recheck domain permissions and resource identity
   before applying an answer.

## Integration with Rex

The inspected Mac bundle reported Rex 1.0.2. Its bundled CLI reported 1.0.1
and API revision 31. This is a version and help inspection. Live server
capabilities, settings and connected clients remain unverified. Consult the
[server changelog](https://www.superlogical.com/rex/changelog?platform=server)
and discover methods on the actual experiment server before relying on them.

### Report work from an ordinary terminal

The [Program Status Protocol (OSC 7501)](https://www.superlogical.com/rex/docs/build/program-status)
is a generic terminal escape sequence. A tool can implement it without a
Rex dependency. An adapter translates observable facts into current records.

| Tool observation | Candidate OSC projection |
| --- | --- |
| Running or phase change | `working` with a short message. Omit percentage without a reliable total. |
| Waiting for a live choice or approval | `blocked` with `question` or `permission` |
| Resumed | `working` with the current phase |
| Succeeded with a result to inspect | `done` |
| Failed and stopped | `error` |
| Cancelled | `idle` |
| Superseded, or record retired | Replace its state or `clear` its own record |
| Service available and waiting | `idle` on the service record. Keep the last build outcome separately. |

Every report replaces its record. Re-send required fields, encode bounded
single-line text as specified and keep application and record IDs stable.
Scope clearing carefully because it removes descendants. A completed or
failed record can survive a shell prompt. A waiting record cannot represent
a pending decision after the process has terminated. A deferred command
should expose the outstanding request through its structured result.

A directly launched terminal tool can own its status. A parent capturing
child streams should translate the child's events and own terminal writes.
Use distinct records for concurrently active operations. Treat status as
presentation only. The interactor carries the question and its reply.
For example, the service can be idle while a child record for the most
recent build still reports an error. Query the adapter to discover which
PDF remains selected.

### Two ways to connect an interactor

**Go supervises, Rex presents.** A configured [Lua action](https://www.superlogical.com/rex/docs/customize/actions)
can declare typed arguments, appear in the command palette and return a
structured result. A Go interactor could call that action via `rex do`,
pass JSON on stdin using `--args -` and read its response. The action maps
descriptions to `rex.ui.pick` or `rex.ui.input`. This arrangement leaves
publication supervision in Go.

**Lua supervises, Go supplies the tool.** A standalone script can start a
child with `rex.exec.start`, collect stdout chunks, frame complete messages
and write replies through the process handle. Capture is different from
launching a visible terminal block with `rex run`. The latter can wait for
the direct child's exit and supplies block creation data. Use a stream or
the tool's result contract when structured application output is needed.

Several constraints affect both routes.

* A standalone script can subscribe to events with `rex.on` and `rex.wait`.
  Native prompts run inside configured actions. A script can invoke such an
  action. A configuration action normally has a 30-second budget, excluding
  time waiting for a native prompt. Use a separate process or a longer-lived
  script for extended work. [Lua API](https://www.superlogical.com/rex/docs/reference/lua)
  and [Lua scripts](https://www.superlogical.com/rex/docs/automate/lua-scripts)
* Ordinary action prompts can reach several eligible connected apps. The
  first answer or cancellation wins. Restrict experiments to harmless choices
  until the answering user's authority is clear. A missing client, timeout
  or dismissal can never authorize a change. [Custom UI](https://www.superlogical.com/rex/docs/customize/custom-ui)
* An action's `rex.exec` runs on the machine loading that configuration.
  A script's process runs where `rex do` runs. Rex session API calls may
  target a different machine. Resolve files, catalogs and tools on the
  intended build host. A client font path may have no meaning there.
  [Execution locations](https://www.superlogical.com/rex/docs/reference/lua)
* For a Go-first integration, study the [unofficial Go SDK](https://pkg.go.dev/github.com/kazz187/rex-sdk-go).
  It wraps the CLI and uses a Lua helper for actions and prompts. Evaluate
  it separately from the experimental block plugin interfaces.

### Additional interfaces

| Interface | Relevance and limit |
| --- | --- |
| [Control API](https://www.superlogical.com/rex/docs/automate/server-api) and [events](https://www.superlogical.com/rex/docs/reference/events) | Discover schemas with `rex api list`, `rex api describe` and `rex block inspect --json`. Query `program_status` and subscribe with `rex events -s SESSION --json`. Scope by session and block. `terminal.child_exited` observes the terminal's own child. Use the tool stream for domain events. |
| [File and URL opening](https://www.superlogical.com/rex/docs/reference/cli) | `rex open FILE` transfers a snapshot to a client. `BROWSER`, `rex-open` or `rex open URL` can open a live preview. Check selected client and Remote Control settings. `rex cp` transfers explicit artifacts. |
| [Forwarding](https://www.superlogical.com/rex/docs/reference/cli) | `rex forward open` can target a URL or the port of an attached terminal program. Discovery can lag. A forwarded host or port may conflict with the [server's exact Host and Origin checks](../../hugo-adapter/internal/preview/server.go). Try matching loopback addresses and ports first. Preserve access restrictions. |
| [Kitty graphics](https://sw.kovidgoyal.net/kitty/graphics-protocol/) | A terminal client could display a rasterized proof page or font specimen. Check capability, resolution, resize, replacement and cleanup. PDF generation and rasterization are separate jobs. |
| [Resume](https://www.superlogical.com/rex/docs/build/program-resume) and [session restore](https://www.superlogical.com/rex/docs/features/session-restore) | Reconnecting to a running session needs no restart protocol. After server restart, an opt-in rule or authenticated OSC 7577 report may restore a safe viewer. Protect tokens from logs and descendants. Respect deliberate quit. Never replay an approval or publication side effect. |
| [Block creators and methods](https://www.superlogical.com/rex/docs/reference/api) | Discover available methods and events. External `rex.plugin` processes and `rex.block_type` with `rex.tui` were experimental in 1.1.0 previews. A documented native graphical PDF surface and official Go authoring contract remain unverified. |
| [Mac automation](https://www.superlogical.com/rex/changelog?platform=mac) | AppleScript and Shortcuts can provide local entry points for sessions, commands and actions. They are optional host integrations. |

The browser path already offers `/preview`, `/status`, `/events` and
`/pdfs/ID/document.pdf`. The existing read-only service owns its snapshots
and validates PDF bytes. Rex can open and forward it. Browser zoom, source
navigation and page selection need viewer support. A wrapper URL changing
alone is insufficient evidence of a successful visual update.

## Experiment plan

**Start with D1.** Use two fictional faces with the same display name, different
IDs and a local-only value that cannot be reconstructed from a label. Reuse
this fixture through D5, D7 and D8. Capture which question was asked, which
handler responded, the chosen ID, the returned Go value and the event order.
The test should fail on an unexpected second prompt. This isolates delegation
from actual fonts, Hugo versions, downloads and Rex configuration.

**D1 implementation.** The [tests](../tool/interaction_test.go) and
[runnable examples](../tool/example_test.go) use `Choose` and `Confirm`
with an `Interactor` directly. Run `go test ./tool` from the repository root.
An exhausted `Chain` returns `(nil, ErrUnhandled)` so an enclosing chain can
keep looking. Only `Choose` and `Confirm` turn exhaustion into `*InputRequired`.
An interactor that returns `*InputRequired` itself stops delegation immediately.

A future test with a full host could express the intended contract like this.

```go
h := tooltest.NewHost()
h.Answer("font.body", tool.Selected("face-2"))

face, err := selectBodyFace(ctx, h.Host(), candidates)

h.ExpectQuestion(t, "font.body")
h.ExpectSuccess(t)
// Also verify err, the original face-2 resource and no extra questions.
```

### D2 results

The [peer](../tool/stream/peer.go) implements D1's `Interactor`. Each end
of a `net.Pipe` can ask and answer questions concurrently. An incoming
question goes directly to the local interactor's `Ask`. The [examples](../tool/stream/example_test.go)
show how this preserves local fallback after a remote policy passes, while
an explicit No or a deferred decision ends the chain.

Both formats passed the same 21 scenarios in the [delegation tests](../tool/stream/peer_test.go)
and [wire tests](../tool/stream/framing_test.go), including a reverse question
while the original call was waiting. The formats share request tracking,
validation, bounded I/O and shutdown. The [plain JSON](../tool/stream/plainjson.go)
and [JSON-RPC](../tool/stream/jsonrpc.go) codecs handle the envelope and
error representation.

The [codec benchmark](../tool/stream/codec_test.go) measured these frame sizes
in bytes, including one newline per frame and using request ID `q-1`.

| Exchange | Plain request | Plain reply | RPC request | RPC reply |
| --- | ---: | ---: | ---: | ---: |
| Decline a font download | 126 | 78 | 167 | 90 |
| Select one of two faces | 263 | 80 | 304 | 92 |

Run `go test -race ./...` and `go test ./tool/stream -run '^$' -bench=BenchmarkCodec`
from the repository root. Both exchanges cost 53 additional bytes with
JSON-RPC. Keep both formats available for the process experiment.

**Scope.** Both peers choose the format in advance. D2 supports one JSON
object per line, string IDs, two question kinds and a single RPC method,
`interaction.ask`. It omits the proposed operation and origin fields.
Each peer allows 8 requests in each direction, 64 options per selection
and 64 KiB per frame before the newline. Invalid answers fail their own
call. Malformed frames, incompatible envelopes and oversized incoming
frames close the connection and release pending callers.

Canceling a Go context ends the local wait. A late reply is ignored.
The remote handler can still be waiting until it answers or the link closes.
Per-request cancellation messages remain a separate experiment.

### Delegation series

| ID | Setup and question | Evidence required to proceed |
| --- | --- | --- |
| **D1 · Local** | Try a scripted interactor, an answering policy, an unhandled rule, explicit No, dismissal and no host. Can one `Choose` call support all cases? | Correct original value, exactly one answer, no fall-through on refusal or error, typed pending request when nobody answers. |
| **D2 · In memory** | Link two peers through an in-memory duplex stream. Exercise plain JSON and JSON-RPC with fragmented, joined, out-of-order, invalid and oversized frames. | Valid messages survive framing, outstanding questions remain distinguishable and invalid input fails predictably within bounds. Compare complexity before choosing an envelope. |
| **D3 · Two processes** | Launch a disposable child with inherited pipes, then in standalone mode. Ask while the parent waits for completion. | Identical conventional result bytes and exit semantics. Separate channel carries a question and answer. No leaked descriptors or accidental terminal output. |
| **D4 · Multiple hops** | Add an intermediate supervisor with project policy between the child and the outer host. Then add a second child using the same local question ID. | A known decision stops locally. An unknown question travels up once. Each answer returns to the right child. Trace origin, scope and loop rejection. |
| **D5 · Failure** | Cancel mid-prompt, kill either disposable peer, delay and duplicate replies, stall a reporter and flood both ordinary output streams. | Pending calls complete within the test deadline, no second action or fallback prompt, clean shutdown and bounded resources. Check races and process cleanup. |
| **D6 · Deferred** | Save a candidate, return the request and terminate. Apply the reviewed ID in a fresh invocation. Repeat after changing the accepted revision. | No lock held during human review. Valid approval affects only that candidate. Stale approval leaves the current selection intact. |
| **D7 · Rex presents** | Keep the parent in Go. Substitute a configured Rex picker for the outermost interactor. Try cancellation, no client and a second eligible client with a harmless choice. | Same Go value as D1. Record which apps display the prompt, which reply wins and how dismissal or unavailability propagates. No implicit consent. |
| **D8 · Lua supervises** | Start the child in protocol mode with `rex.exec.start`. Read partial output, invoke a configured action and write back the answer. | Equivalent result and error semantics to D7. Verify script lifetime, timeout and cleanup. Record the Lua code and configuration each approach needs. |

**Decision points.** After D1, settle the user-facing vocabulary. After D2–D5,
decide whether the extra channel earns its cost and whether a standard RPC
envelope simplifies the implementation. D6 determines which operations need
application-owned continuations. Compare D7 and D8 on the same Rex versions
before choosing which side supervises.

### Independent integration checks

These checks can be scoped independently. The [research handoff](tyse-shell-integr-handoff.md)
records the earlier E1–E8 preview and terminal ideas. The D series above
examines delegation specifically.

| Check | Smallest useful observation |
| --- | --- |
| Status and observation | A Go reporter emits root and child records. An independent Lua or CLI observer sees working, waiting, success, failure and cancellation. Redirected JSON and logs stay clean. |
| Capability discovery | Describe one read-only Go operation, map it to one typed action, discover it and compare CLI and palette results. Check unsupported arguments before considering a general schema. |
| Local proof and comparison | Open a two-page proof, keep its revision pinned beside the live view, publish a visibly changed page and then force a failed build. Record actual pixels, revision IDs, update delay and page/zoom behaviour. |
| Remote delivery | Compare a transferred PDF with a forwarded service. Record selected client, readiness, host and port, range requests, SSE reconnect and behaviour after disconnect. Keep the listener on loopback. |
| Terminal graphics | Replace and resize a specimen and a rasterized page. Compare legibility, data volume and cleanup on a supported and an unsupported terminal. |
| Restoration and blocks | Test safe opt-in restoration separately from reconnect. Revisit block creation and a trivial method only when authoring documentation and an agreed test channel are available. |

Use disposable inputs, local fixtures and isolated configuration for any
subsequently approved trials. Record versions, host roles, invocation,
expected and observed behaviour, sanitized traces, measurements, cleanup
and the design decision affected. Keep raw process evidence private.
Document any test that could not be performed and why.

### Decisions still open

* Which question types are needed beyond confirmation, text and selection?
  Can a richer prompt retain a useful plain-text presentation?
* Should optional observation also be accessible through context? The
  initial sketches pass operations explicitly.
* Which progress updates may be coalesced? How should an observer report
  lost information without changing the domain result?
* What are the channel limits, timeout policy, compatible protocol versions
  and portable fallback on hosts without inherited descriptors?
* Which decisions may be answered by project policy, which require an
  identified human, and which must always be deferred?
* Should the tools advertise capabilities dynamically? Start with explicit
  actions until the discovery check demonstrates a benefit.

## Maintaining the diagrams

The two figures have editable Graphviz DOT sources and SVG renderings for
Markdown readers. From this document's directory, regenerate them with
Graphviz using the commands below.

```sh
dot -Tsvg diagrams/tool-delegation.dot -o diagrams/tool-delegation.svg
dot -Tsvg diagrams/tool-decision-lifetime.dot -o diagrams/tool-decision-lifetime.svg
```
