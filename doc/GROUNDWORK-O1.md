I would propose starting a new series of experiments, **O1 — Local observation**, following much the same philosophy as D1 for interaction.

The central question would be:

> Can TySE describe what it is doing, in a way that is useful to an arbitrary observer, without knowing anything about how that information will be presented or transported?

I think the answer requires a surprisingly small extension of `tool`. There are, however, a few design decisions worth making carefully at this point.

## 1. Observation as a counterpart to interaction

We already have an abstraction for obtaining decisions from the environment.

```go
type Interactor interface {
    Ask(context.Context, Request) (Answer, error)
}
```

The natural counterpart would be:

```go
type Observer interface {
    Observe(Event)
}
```

These two interfaces would constitute the foundations of our communication model.

| Property | Interaction | Observation |
|---|---|---|
| Purpose | Obtain a decision | Communicate a fact |
| Direction | Bidirectional | Unidirectional |
| Receiver | One responsible provider | Zero or more observers |
| Composition | `Chain` | `MultiObserver` |
| Missing receiver | `InputRequired` | Nothing happens |
| Failure of receiver | May prevent continuation | Should leave the operation unaffected |
| Typical application | Select a font | Report pagination progress |

I particularly like the symmetry of these abstractions. A tool can receive both facilities from its environment independently.

Eventually, we might arrive at the `Host` abstraction from our [original API proposal](/Users/npi/prg/go/tyse-shell-integr/doc/tool-interaction-design.md).

```go
type Host struct {
    Observer   Observer
    Interactor Interactor
}
```

I would postpone introducing `Host` until we have experience with observation in isolation.

## 2. What can TySE actually report?

I have revisited the current TySE implementation. It already has several natural observation points.

In particular, its [rendering pipeline](/Users/npi/prg/go/tyse/internal/typeset/render.go) separates input acquisition, page selection, painting and PDF serialization rather cleanly.

| Phase | Existing operation | Possible observation |
|---|---|---|
| Input | `loadInputs` | Reading and validating publication |
| Preparation | Loading content, templates and fonts | Preparing document |
| Pagination | `run.Paginate` | Computing page layout |
| Painting | `span.Shipout` | 17 pages painted |
| Serialization | `document.WriteTo` | Serializing PDF |
| Publication | `WriteFile` | Writing output file |
| Completion | Return from `RenderFile` | Typesetting completed |

There is an interesting distinction here between **status** and **progress**.

During pagination, TySE currently calls the pagination engine and waits for its result. It cannot yet make particularly meaningful statements about how much work remains.

During painting, however, TySE already maintains a count of successfully painted pages.

```go
summary.Pages++
```

See [render.go, line 152](/Users/npi/prg/go/tyse/internal/typeset/render.go#L152).

This gives us a genuine measurement of progress essentially for free.

I would therefore distinguish three increasingly informative statements.

| Statement | Information available |
|---|---|
| *Computing page layout…* | Activity is known |
| *Painted 17 pages…* | Amount of completed work is known |
| *Painted 17 of 84 pages…* | Completed work and total work are known |

All three are useful.

In particular, I would avoid assigning arbitrary percentages to phases. We have no reason to assume that pagination constitutes, say, 60% of the total execution time.

## 3. A minimal vocabulary of events

For O1, I would introduce just four event types.

| Event | Meaning |
|---|---|
| `Started` | An operation has begun |
| `PhaseChanged` | The operation has entered a different phase |
| `Progress` | A measurable amount of work has been completed |
| `Finished` | The operation has reached a terminal outcome |

That is sufficient to describe a complete TySE invocation.

A hypothetical event trace might look like this.

```text
Started       typeset

PhaseChanged  input          Reading publication
PhaseChanged  prepare        Preparing document
PhaseChanged  paginate       Computing page layout
PhaseChanged  paint          Painting pages
Progress      paint          1 page
Progress      paint          2 pages
Progress      paint          3 pages
...
Progress      paint          84 pages
PhaseChanged  serialize      Serializing PDF
PhaseChanged  write          Writing output file

Finished      succeeded
```

We could already use this trace to drive a terminal status line, a graphical progress indicator, an editor extension or a Rex status record.

### Events versus status

I would make an important architectural distinction here.

- An **event** describes something that happened.
- A **status** describes the current state of an operation.

The tool emits events. An observer can maintain a status by interpreting those events.

For example, after receiving the seventeenth progress event, an observer might maintain the following state.

```text
Operation    Typesetting
Activity     Painting pages
Completed    17
Unit         pages
State        Working
```

Another observer might simply append the same event to a log.

This allows us to keep state management, presentation and history out of the initial `tool` implementation.

## 4. Proposed Go API for O1

I would follow the design pattern we already established for `Question` and `Answer` in D1.

### 4.1 The observer

```go
type Observer interface {
    Observe(Event)
}

type ObserverFunc func(Event)

func MultiObserver(observers ...Observer) Observer
```

`ObserverFunc` would provide the same convenience as our existing `InteractorFunc`.

`MultiObserver` would distribute each event to all registered observers, in registration order.

### 4.2 The event vocabulary

```go
type Event interface {
    isEvent()
}

type Started struct {
    Name string
}

type PhaseChanged struct {
    Key     string
    Message string
}

type Progress struct {
    Phase string
    Done  int64
    Total int64
    Unit  string
}

type Finished struct {
    Outcome Outcome
}
```

With a small enumeration of terminal outcomes.

```go
type Outcome uint8

const (
    Succeeded Outcome = iota + 1
    Failed
    Cancelled
    TimedOut
)
```

The event marker methods are omitted from this sketch.

A few details deserve attention.

**Phase keys**

The key is a stable, machine-readable identifier. The message is intended for human consumption.

```go
PhaseChanged{
    Key:     "paginate",
    Message: "Computing page layout",
}
```

This allows another application to recognize the pagination phase without parsing English prose.

The application owns the vocabulary of phase keys. Our general-purpose library has no knowledge of pagination, fonts or PDFs.

**Progress**

For the initial experiment, I suggest the following conventions.

- `Done` is an absolute count of completed work.
- `Total == 0` means that no total is available.
- `Unit` describes what is being counted.
- Progress applies to the indicated phase.

For example:

```go
Progress{
    Phase: "paint",
    Done:  17,
    Unit:  "pages",
}
```

Or, when a reliable total is available:

```go
Progress{
    Phase: "paint",
    Done:  17,
    Total: 84,
    Unit:  "pages",
}
```

Absolute counts have a useful property. An observer can discard intermediate updates and still understand the latest one. This will become valuable when communicating with a slow consumer or across a process boundary.

**Finished**

I would initially keep the terminal outcome deliberately small. The actual Go error remains the responsibility of the calling application.

We should eventually introduce structured diagnostics, but there are additional questions about diagnostic codes, source locations, severity and the exposure of private information. I would give those their own experiment.

## 5. Should we introduce an `Operation` already?

Here I see two reasonable alternatives.

### Alternative A — Emit events directly

We could add a single convenience function.

```go
func Report(observer Observer, event Event)
```

It would silently discard the event if no observer had been supplied.

TySE could then write:

```go
tool.Report(observer, tool.PhaseChanged{
    Key:     "paginate",
    Message: "Computing page layout",
})
```

And later:

```go
tool.Report(observer, tool.Progress{
    Phase: "paint",
    Done:  int64(summary.Pages),
    Unit:  "pages",
})
```

This is about the smallest useful extension imaginable.

Its disadvantage is that every application has to manage the event lifecycle itself.

### Alternative B — Introduce a small `Operation`

We could introduce a lightweight object that represents a single execution of a task.

```go
type Operation struct {
    // private state
}

func Start(observer Observer, name string) *Operation

func (op *Operation) Phase(key, message string)

func (op *Operation) Count(done int64, unit string)

func (op *Operation) Progress(done, total int64, unit string)

func (op *Operation) Finish(err error)
```

This would allow more pleasant application code.

```go
op := tool.Start(observer, "typeset")

op.Phase("input", "Reading publication")

op.Phase("paginate", "Computing page layout")

op.Phase("paint", "Painting pages")

op.Count(17, "pages")

op.Phase("serialize", "Serializing PDF")

op.Finish(nil)
```

The operation would remember the current phase and supply it when constructing progress events. It could also ensure that only one terminal event is emitted.

| Consideration | Direct events | Operation |
|---|---|---|
| Implementation effort | Very small | Small |
| Application convenience | Moderate | High |
| Lifecycle consistency | Application responsibility | Library assistance |
| Current phase tracking | Application responsibility | Library responsibility |
| Later addition of operation IDs | More intrusive | Straightforward |
| Later nested operations | Additional design needed | Natural extension |

**My preference is Alternative B.**

It introduces just enough structure to make the experiment representative of how we would eventually want to use the library.

## 6. Illustrative usage in TySE

Suppose we extended TySE's existing `typeset.Options` with an optional observer.

```go
type Options struct {
    // Existing fields ...

    Observer tool.Observer
}
```

The following is an illustrative simplification of TySE's existing rendering workflow.

```go
func RenderFile(
    ctx context.Context,
    opts Options,
    destination string,
) (summary Summary, err error) {

    op := tool.Start(opts.Observer, "typeset")
    defer func() { op.Finish(err) }()

    op.Phase("input", "Reading publication")

    inputs, err := loadInputs(ctx, opts, destination)
    if err != nil {
        return Summary{}, err
    }

    op.Phase("paginate", "Computing page layout")

    spans, err := inputs.selectedPages(ctx)
    if err != nil {
        return Summary{}, err
    }

    op.Phase("paint", "Painting pages")

    // Existing page painting loop
    // ...
    op.Count(int64(summary.Pages), "pages")

    op.Phase("serialize", "Serializing PDF")

    // Existing PDF serialization
    // ...

    op.Phase("write", "Writing output file")

    // Existing atomic output replacement
    // ...

    return summary, nil
}
```

In practice, we would preserve the current decomposition of the rendering functions and pass the operation to the relevant internal functions.

The important point is that we could introduce these observations **entirely within TySE's application layer**.

Initially, we would need no changes to `pagelayout`, `typography`, `docrender` or the PDF backend.

### A subtle point about completion

TySE's current [output implementation](/Users/npi/prg/go/tyse/internal/typeset/output.go) replaces the destination atomically.

Consequently, painting the last page does not mean that typesetting has completed successfully. Serialization or file publication may still fail.

The terminal success event should therefore be emitted only after `RenderFile` has successfully published the PDF.

Even then, the surrounding Hugo adapter may still reject that PDF during validation. Its own operation has a different lifetime and a different definition of success.

This is one reason why I think `Operation` is a useful abstraction.

## 7. What would observers look like?

We should be able to experiment with several radically different observers using the same instrumented TySE code.

### A. A simple console observer

```go
observer := tool.ObserverFunc(func(event tool.Event) {
    switch e := event.(type) {

    case tool.PhaseChanged:
        fmt.Fprintln(os.Stderr, e.Message)

    case tool.Progress:
        fmt.Fprintf(os.Stderr, "%d %s\n", e.Done, e.Unit)
    }
})
```

### B. A recording observer for tests

```go
var events []tool.Event

observer := tool.ObserverFunc(func(e tool.Event) {
    events = append(events, e)
})
```

This is particularly valuable because we can test the entire observation model without a terminal, Rex or even a running TySE installation.

### C. A future Rex-compatible observer

An independent adapter could eventually translate events into the Program Status Protocol, OSC 7501.

| Tool event | Potential terminal representation |
|---|---|
| `Started` | Working |
| `PhaseChanged` | Working with updated message |
| `Progress` with known total | Working with percentage |
| `Progress` without total | Working with count in message |
| `Finished{Succeeded}` | Done |
| `Finished{Failed}` | Error |
| `Finished{Cancelled}` | Idle |

The application might eventually configure all three observers simultaneously.

```go
observer := tool.MultiObserver(
    console.NewReporter(os.Stderr),
    recordingObserver,
    osc7501.NewReporter(terminal),
)
```

The `console` and `osc7501` packages are hypothetical here.

TySE itself would use exactly the same observation calls in every configuration.

## 8. An important decision about synchronous observation

I would make O1 synchronous, just as D1 is synchronous.

An observation would consist of an ordinary Go method call. The library would create no goroutines, channels or background workers.

However, this comes with a clear contract.

**Observers must return promptly.**

A synchronous observer that blocks on network communication can delay the typesetter. A future network or process observer would therefore need to manage buffering, coalescing and delivery independently.

I would also keep `Observe` free of a returned error.

```go
Observe(Event)
```

A failure to update a progress display should have no bearing on the validity of the PDF. An observer that needs to expose its own delivery errors can provide a separate mechanism for inspecting them.

This gives us a useful separation of responsibilities.

| Responsibility | Owner |
|---|---|
| Describe progress | Application |
| Construct and order events | `tool.Operation` |
| Present information | Observer |
| Buffer or transport observations | Observer adapter |
| Determine application success | Application |
| Cancel work | Existing `context.Context` mechanism |

For O1, I would additionally restrict each operation to single-goroutine use. Concurrent reporting can be investigated separately.

## 9. Proposed experiment O1

**Experimental question**

Can a small, Rex-independent Go API represent the lifecycle and measurable progress of a typesetting operation without changing its results, error handling or cancellation semantics?

### Scope

I would implement O1 exclusively in `tyse-shell-integr/tool`, alongside the existing interaction implementation.

```text
tool/
    interaction.go           existing
    question.go              existing
    observation.go           new
    operation.go             new
    observation_test.go      new
    observation_example_test.go
```

A small simulated typesetting function would stand in for the real TySE renderer, much as the fictional font resources served us in D1.

### Proposed test cases

| Test | Scenario | Expected observation |
|---|---|---|
| O1.1 | No observer supplied | Work completes normally. |
| O1.2 | Successful operation | Exactly one start and one successful finish. |
| O1.3 | Several phase changes | Correct keys, messages and ordering. |
| O1.4 | Progress without a total | Completed count and unit preserved. |
| O1.5 | Progress with a known total | Completed count and total preserved. |
| O1.6 | Change phase after reporting progress | Subsequent progress belongs to the new phase. |
| O1.7 | Failure during pagination | Failed finish and no later processing phases. |
| O1.8 | Failure after painting the last page | Failed finish despite completed page progress. |
| O1.9 | Context cancellation | Cancelled finish and original cancellation error preserved. |
| O1.10 | Deadline exceeded | Timed-out finish. |
| O1.11 | Multiple observers | Each receives the same ordered events. |
| O1.12 | Repeated finish | Only one terminal event. |
| O1.13 | Observation after finish | No further events delivered. |
| O1.14 | Compare observed and unobserved work | Identical application results and errors. |

I would include runnable Go examples for a console observer, a recording observer and a simulated typesetting operation.

### Explicitly outside O1

- Rex integration and terminal escape sequences
- JSON encoding and interprocess communication
- Operation IDs and parent-child relationships
- Asynchronous delivery
- Structured diagnostics
- Artifact publication events
- Persistent status snapshots
- Integration between `Operation` and `Interactor`
- Changes to TySE itself

## 10. Where this could lead us

I see a progression similar to the one we followed for delegation.

| Experiment | Question |
|---|---|
| **O1** | Can we express local status and progress through a general-purpose Go API? |
| **O2** | Can we compose and correlate observations from nested operations? |
| **O3** | Can we represent diagnostics, published artifacts and service readiness? |
| **O4** | Can we translate observations into terminal status using OSC 7501? |
| **O5** | Can Rex observe and use those status records from another client or Lua script? |
| **O6** | Can we instrument the real TySE executable with minimal intrusion? |

I would leave the ordering after O1 open. In particular, we might find it attractive to move directly from O1 to O4 and O5 to get early feedback from Rex.

---

My recommendation would be to proceed with **O1 including the lightweight `Operation` abstraction**, the four event types and the observer composition mechanism.

This would give us two complementary, independently usable foundations in `tool`.

```text
Interaction                         Observation

Interactor                          Observer
InteractorFunc                      ObserverFunc
Chain                               MultiObserver

Question                            Event
Answer                              Operation
Choose / Confirm                    Phase / Count / Progress
```

At that point, we would have the beginnings of a general-purpose Go library for building communicative command-line applications. Rex could become a particularly capable consumer of that communication, while the library itself would remain entirely independent of it.

I think O2 could be a particularly useful experiment. It would take us from observing an individual application to observing the execution of a **composite workflow**, while still remaining entirely independent of Rex and of interprocess communication.

I would formulate its experimental question as follows.

> Can several independently instrumented operations contribute to a common stream of observations, allowing an observer to reconstruct their relationships, activities, progress and individual outcomes?

I have revisited the [O1 implementation\](/Users/npi/prg/go/tyse-shell-integr/tool/operation.go) and our [original API proposal\](/Users/npi/prg/go/tyse-shell-integr/doc/tool-interaction-design.md). I think we can achieve this with a relatively small extension.

## 1. The motivating example

Imagine a publication build initiated by the Hugo adapter. During the build, several components perform work on its behalf.

```
Building publication
│
├── Preparing content
│   ├── Running Hugo
│   └── Collecting resources
│
├── Typesetting
│   ├── Reading publication
│   ├── Paginating
│   └── Painting pages          17 / 84
│
└── Validating PDF
    └── Running qpdf
```

Some of these activities are phases within an operation. Others are independent operations with their own lifecycle.

An observer might want to present this information in several ways.

- A console displays the currently active operation.
- A graphical interface displays an expandable hierarchy.
- A build supervisor records the outcome of every participating component.
- A future Rex adapter maintains several related program-status records.

All of these presentations could be derived from the same observation stream.

## 2. What is missing from O1?

Our current O1 implementation can produce the following events.

```
Started       build
PhaseChanged  prepare
Started       typeset
PhaseChanged  paint
Progress      17 of 84 pages
Finished      succeeded
PhaseChanged  validate
Finished      succeeded
```

A human reader will probably understand what happened.

A program receiving these events has to make assumptions, however.

- Which operation entered the painting phase?
- Which operation finished?
- Was `typeset` invoked by `build`?
- What happens if two typesetting jobs overlap?
- What happens if both happen to use the same phase names?

O1 supplies the content of an observation. O2 needs to add its **identity and context**.

I propose adding three pieces of information.

| Field | Meaning |
| --- | --- |
| `Operation` | Which execution produced this event? |
| `Parent` | On behalf of which operation is it executing? |
| `Sequence` | Where does this event occur in its operation's history? |

That should be sufficient for the experiment.

## 3. Operations versus phases

Before designing the API, I would like to make this distinction explicit.

A **phase** describes what an operation is currently doing.

An **operation** represents a unit of work that has an independent lifetime and outcome.

| Activity | Suggested representation |
| --- | --- |
| Building a publication | Operation |
| Preparing its inputs | Phase |
| Invoking Hugo | Child operation |
| Invoking TySE | Child operation |
| Paginating the document | Phase of TySE |
| Painting pages | Phase of TySE |
| Painting page 17 | Progress observation |
| Validating the resulting PDF | Child operation |

There will inevitably be borderline cases. An application may initially model preparation as a phase and later promote it to a child operation when it acquires a more elaborate lifecycle.

The library should leave this decision to the application.

A useful rule of thumb is:

**If an activity can independently succeed, fail, time out or be cancelled, consider making it an operation.**

## 4. Extending the event representation

There are two obvious possibilities.

### Alternative A — Add metadata to every event type

We could introduce a common structure.

```
type Metadata struct {
    Operation OperationID
    Parent    OperationID
    Sequence  uint64
}
```

And embed it in all existing event types.

```
type Progress struct {
    Metadata

    Phase string
    Done  int64
    Total int64
    Unit  string
}
```

The advantage is that existing observer type switches continue to work.

```
switch e := event.(type) {
case tool.Progress:
    // ...
}
```

However, we would have to provide a common accessor for the metadata and ensure that every future event type consistently includes it.

### Alternative B — Introduce an event envelope

This is close to what we originally proposed in our design document.

```
type OperationID uint64

type Event struct {
    Operation OperationID
    Parent    OperationID
    Sequence  uint64

    Payload EventData
}
```

The existing `Event` interface would become `EventData`.

```
type EventData interface {
    isEvent()
}
```

Our existing four event types would remain unchanged.

```
type Started struct {
    Name string
}

type PhaseChanged struct {
    Key     string
    Message string
}

type Progress struct {
    Phase string
    Done  int64
    Total int64
    Unit  string
}

type Finished struct {
    Outcome Outcome
}
```

The structure of an actual observation would then be conceptually equivalent to:

```
tool.Event{
    Operation: 42,
    Parent:    17,
    Sequence:  8,

    Payload: tool.Progress{
        Phase: "paint",
        Done:  17,
        Total: 84,
        Unit:  "pages",
    },
}
```

I prefer **Alternative B**.

It separates the information needed for correlation from the information specific to an activity. It also makes adding further event types considerably easier.

There is a small source compatibility cost. Our existing observer examples would have to change their type switches to:

```
switch e := event.Payload.(type) {
case tool.Progress:
    // ...
}
```

I checked the repository. At present, only the O1 tests and examples consume these events. This is a good time to make such a change.

## 5. The minimal extension of `Operation`

I would add just two public methods.

```
func (op *Operation) ID() OperationID

func (op *Operation) Child(name string) *Operation
```

Everything else would remain as in O1.

The resulting API would be:

```
func Start(observer Observer, name string) *Operation

func (op *Operation) ID() OperationID

func (op *Operation) Child(name string) *Operation

func (op *Operation) Phase(key, message string)

func (op *Operation) Count(done int64, unit string)

func (op *Operation) Progress(done, total int64, unit string)

func (op *Operation) Finish(err error)
```

The `Observer` interface itself would retain its signature.

```
type Observer interface {
    Observe(Event)
}
```

The internal state of an operation would conceptually look like this.

```
type Operation struct {
    observer Observer

    id       OperationID
    parent   OperationID
    sequence uint64

    phase    string
}
```

An internal method would be responsible for wrapping all event payloads in the common envelope and assigning the next sequence number.

Neither application code nor observers would have to manage this bookkeeping.

### 5.1 Creating a root operation

As before:

```
build := tool.Start(observer, "build")
```

This creates an independent operation with a fresh ID and no parent.

### 5.2 Creating a child operation

```
typeset := build.Child("typeset")
```

The new operation:

- Receives its own ID.
- Records the ID of `build` as its parent.
- Inherits the observer.
- Starts with its own sequence counter.
- Starts with an empty phase.
- Emits its own `Started` event.

It is otherwise a perfectly ordinary operation.

### 5.3 Arbitrary nesting

The same mechanism works recursively.

```
build := tool.Start(observer, "build")

prepare := build.Child("prepare")

hugo := prepare.Child("hugo")
```

We need no special distinction between root operations, child operations and grandchildren in the public API.

## 6. Illustrative Go usage

Let us sketch a small Hugo adapter supervising a typesetting job.

For O2, all functions would execute within the same Go process. They would simulate the eventual tool boundaries.

### The Hugo adapter

```
func buildPublication(
    ctx context.Context,
    observer tool.Observer,
) (err error) {

    build := tool.Start(observer, "build")
    defer func() { build.Finish(err) }()

    build.Phase("prepare", "Preparing publication")

    if err = prepare(ctx, build.Child("prepare")); err != nil {
        return err
    }

    build.Phase("render", "Rendering publication")

    if err = typeset(ctx, build.Child("typeset")); err != nil {
        return err
    }

    build.Phase("validate", "Validating PDF")

    return validate(ctx, build.Child("validate"))
}
```

### The typesetter

```
func typeset(
    ctx context.Context,
    op *tool.Operation,
) (err error) {

    defer func() { op.Finish(err) }()

    op.Phase("input", "Reading publication")

    op.Phase("paginate", "Computing page layout")

    pages, err := paginate(ctx)
    if err != nil {
        return err
    }

    op.Phase("paint", "Painting pages")

    for i, page := range pages {
        if err = paint(ctx, page); err != nil {
            return err
        }

        op.Progress(
            int64(i+1),
            int64(len(pages)),
            "pages",
        )
    }

    op.Phase("write", "Writing PDF")

    return writePDF(ctx)
}
```

The interesting property of this example is that the typesetting function has no knowledge of the surrounding workflow.

It receives an operation and reports its own activity.

When invoked independently, the caller could equally well supply a root operation.

```
err := typeset(ctx, tool.Start(observer, "typeset"))
```

The same function can therefore participate in a standalone command or a larger application.

I consider this an important aspect of our opt-in architecture.

## 7. What the observer receives

Suppose the Hugo adapter receives operation ID 10. Its children receive IDs 11, 12 and 13.

A simplified trace could look like this.

| Operation | Parent | Sequence | Event | Content |
| --- | --- | --- | --- | --- |
| 10 | — | 1 | Started | build |
| 10 | — | 2 | PhaseChanged | prepare |
| 11 | 10 | 1 | Started | prepare |
| 11 | 10 | 2 | Finished | succeeded |
| 10 | — | 3 | PhaseChanged | render |
| 12 | 10 | 1 | Started | typeset |
| 12 | 10 | 2 | PhaseChanged | input |
| 12 | 10 | 3 | PhaseChanged | paginate |
| 12 | 10 | 4 | PhaseChanged | paint |
| 12 | 10 | 5 | Progress | 1 of 2 pages |
| 12 | 10 | 6 | Progress | 2 of 2 pages |
| 12 | 10 | 7 | PhaseChanged | write |
| 12 | 10 | 8 | Finished | succeeded |
| 10 | — | 4 | PhaseChanged | validate |
| 13 | 10 | 1 | Started | validate |
| 13 | 10 | 2 | Finished | succeeded |
| 10 | — | 5 | Finished | succeeded |

From this information alone, an observer can reconstruct the following execution tree.

```
build                         #10   succeeded
├── prepare                   #11   succeeded
├── typeset                   #12   succeeded
│   ├── input
│   ├── paginate
│   ├── paint                 2/2 pages
│   └── write
└── validate                  #13   succeeded
```

Notice that each operation has its own sequence numbering.

There is no requirement for a globally ordered event stream. That would be unnecessarily restrictive once operations execute in different processes.

### Why include the parent ID in every event?

Strictly speaking, we could communicate the parent ID in `Started` alone.

I would prefer to include it in every event.

It makes individual observations easier to interpret, filter, record and eventually forward through intermediate supervisors. The cost is one additional integer per event.

## 8. Composing observers

O1 already provides `MultiObserver`. I think we should retain it without conceptual changes.

For example, the Hugo adapter might configure:

```
observer := tool.MultiObserver(
    console,
    recorder,
    statusDisplay,
)

build := tool.Start(observer, "build")
```

Every descendant of `build` automatically reports to those three observers.

Each observer can interpret the events differently.

### A. A console observer

```
console := tool.ObserverFunc(func(e tool.Event) {

    switch p := e.Payload.(type) {

    case tool.Started:
        fmt.Printf("[%d] Starting %s\n",
            e.Operation, p.Name)

    case tool.PhaseChanged:
        fmt.Printf("[%d] %s\n",
            e.Operation, p.Message)

    case tool.Progress:
        fmt.Printf("[%d] %d %s\n",
            e.Operation, p.Done, p.Unit)
    }
})
```

### B. An observer maintaining operation state

An observer might maintain a small table.

```
type Status struct {
    Name    string
    Parent  tool.OperationID
    Phase   string
    Message string

    Progress tool.Progress
    Outcome  tool.Outcome
}
```

```
operations := make(map[tool.OperationID]*Status)
```

On receiving an event, it updates the corresponding entry.

This could produce a live view such as:

```
Publication build
  ✓ Preparing publication
  ▶ Typesetting
      Painting pages                 17 / 84
  ○ Validating PDF
```

The pending validation row would require prior knowledge of the workflow plan. The observation stream alone describes operations that have actually started.

### C. An observer interested only in the overall workflow

```
summary := tool.ObserverFunc(func(e tool.Event) {
    if e.Parent != 0 {
        return
    }

    if finished, ok := e.Payload.(tool.Finished); ok {
        reportBuildOutcome(finished.Outcome)
    }
})
```

No special filtering API is necessary for these examples.

I would include a small operation-state recorder as a runnable example in O2. This would establish whether the proposed metadata is sufficient to reconstruct a hierarchy without introducing a general-purpose state-management API.

## 9. Lifecycle semantics

This is probably the most important design topic in O2.

### 9.1 Children inherit observation facilities

A child inherits the observer of its parent. It has its own phase, progress and outcome.

Starting a child does not change the parent's current phase.

Finishing a child does not finish the parent.

### 9.2 A child's failure does not determine its parent's outcome

Consider a font search where an optional source is unavailable.

```
Resolve fonts                         succeeded
├── Search project fonts              succeeded
├── Search online catalog             failed
└── Collect local fonts               succeeded
```

The application may legitimately recover from a failed search.

Conversely, an apparently successful collection of child operations may still result in a failed parent operation.

```
Build publication                     failed
├── Prepare publication               succeeded
├── Typeset                           succeeded
└── Validate PDF                      failed
```

The application owns the consequences of these failures.

`Operation` should only record the outcomes supplied by the application.

### 9.3 Who finishes the child?

I suggest a simple ownership convention.

**The function responsible for executing an operation is responsible for finishing it.**

The parent creates a child and hands it to the executing function. That function arranges its own `Finish`, normally through a deferred closure.

For O2, I would expect properly nested lifetimes. Children should finish before their parent finishes.

I would deliberately avoid implementing a registry of active children, automatic child cancellation or implicit completion. If a parent finishes prematurely, an already existing child should still be able to report its own finish. Creating new children from a finished operation should produce an inert operation.

This keeps the observation model independent of process supervision.

### 9.4 Progress belongs to its operation

We should resist the temptation to calculate overall progress automatically.

If the typesetter has painted 50% of its pages, how much of the publication build has been completed?

We cannot know that from the child's progress alone.

The parent may report its own progress independently.

```
build.Progress(2, 4, "stages")
```

While the typesetter reports:

```
typeset.Progress(42, 84, "pages")
```

Both statements are meaningful simultaneously.

## 10. Operation identity and future process boundaries

I would use a simple numeric ID for O2.

```
type OperationID uint64
```

With the following conventions:

- Zero denotes the absence of an operation or parent.
- Every observed operation receives a fresh nonzero ID.
- IDs are unique within the lifetime of the Go process.
- IDs remain stable after completion.
- Unobserved operations may remain inert with ID zero.
- Sequence numbers start at one with `Started`.

An atomic counter would suffice for assigning process-local identities.

There is no need to introduce UUIDs, timestamps, distributed tracing infrastructure or a central registration service.

### What happens when we cross a process boundary?

Suppose `fontfind` and TySE independently assign operation ID 1 to their respective root operations.

```
Hugo adapter       local operation 1
fontfind           local operation 1
TySE               local operation 1
```

A future transport adapter could translate those identities into the receiving supervisor's namespace.

| Origin | Local ID | Supervisor-visible ID |
| --- | --- | --- |
| Hugo adapter | 1 | 41 |
| fontfind | 1 | 42 |
| TySE | 1 | 43 |

Alternatively, a future protocol could introduce globally unique operation identifiers.

The important design decision for O2 is to make identities explicit and opaque to application code. We can then change the identity strategy later.

An operation ID should also remain distinct from:

- A Rex client ID
- A Rex block ID
- A process ID
- An interaction request ID
- A publication revision ID

Each of these identities has a different purpose and lifetime.

## 11. How this prepares us for Rex

The hierarchy established by O2 would be particularly useful for an eventual Program Status Protocol adapter.

Our application might produce the following hierarchy.

```
build                         #10
├── prepare                   #11
├── typeset                   #12
└── validate                  #13
```

An observer could project it onto a corresponding hierarchy of terminal status records.

Another observer might decide to display only the currently active leaf operation.

A third might display a summary of all active builds.

The important architectural point is that **the observer decides how much of the hierarchy the environment should see**.

There would be no Rex-specific information in `Operation` or `Event`.

Even if we eventually discover that a particular multiplexer handles hierarchical program status poorly, we can still flatten the hierarchy in the corresponding adapter.

## 12. Proposed experiment O2

I would keep O2 within the existing `tool` package.

The experimental implementation would involve approximately the following changes.

| File | Change |
| --- | --- |
| `observation.go` | Introduce `OperationID`, `EventData` and the event envelope |
| `operation.go` | Assign IDs, track sequence numbers, add `ID` and `Child` |
| `observation_test.go` | Adapt existing O1 assertions to the envelope |
| `observation_example_test.go` | Adapt existing observer examples |
| `nested_test.go` | New O2 test cases |
| `nested_example_test.go` | New illustrative workflow examples |

### Proposed test cases

| Test | Scenario | Expected observation |
| --- | --- | --- |
| O2.1 | Start a root operation | Nonzero ID and no parent |
| O2.2 | Start several independent roots | Distinct IDs |
| O2.3 | Create a child operation | Fresh ID and correct parent ID |
| O2.4 | Create a grandchild | Correct immediate parent and reconstructable ancestry |
| O2.5 | Inherit an observer | Parent and child events reach the same observer |
| O2.6 | Inherit `MultiObserver` | All observers receive identical correlated events |
| O2.7 | Report progress from parent and child | Independent phase and progress information |
| O2.8 | Interleave two children with identical names | Every event remains attributable to the correct child |
| O2.9 | Interleave parent and child events | Strictly increasing, independent sequence numbers |
| O2.10 | Child fails and parent recovers | Failed child, successful parent |
| O2.11 | Child succeeds and parent fails | Successful child, failed parent |
| O2.12 | Cancel a child | Child cancellation leaves the parent's lifecycle intact |
| O2.13 | Finish a child repeatedly | Exactly one terminal event for that child |
| O2.14 | Attempt to create a child after parent completion | No new observations |
| O2.15 | Use nested operations without an observer | Identical application behavior |
| O2.16 | Reconstruct the execution tree from recorded events | Correct hierarchy, phases, progress and outcomes |

I would particularly emphasize **O2.8** and **O2.16**.

The former establishes that observers can correlate events without relying on an implicit stack of currently active functions. The latter establishes that the metadata is actually sufficient for a useful consumer.

### Illustrative Go examples

I would include three runnable examples.

1. **A simulated publication build** with preparation, typesetting and validation.
2. **A hierarchical recording observer** that reconstructs the operation tree.
3. **A recovering parent** that continues after an optional child operation fails.

### Explicitly outside O2

- Concurrent event delivery from multiple goroutines
- Asynchronous observers and buffering
- Process boundaries and serialization
- Automatic progress aggregation
- Automatic child cancellation
- Integration with `Interactor`
- Structured diagnostics and artifact events
- Rex-specific adapters
- Changes to TySE itself

Interleaved operations can be tested deterministically within a single goroutine.

## 13. One further possibility worth keeping in mind

There is a natural connection between O2 and our existing delegation experiments.

Eventually, an interaction request could carry the identity of the operation that produced it.

```
type Request struct {
    ID        RequestID
    Operation OperationID
    Question  Question
}
```

Imagine an observer displaying:

```
Building publication
├── Preparing content                 completed
├── Resolving fonts                   waiting for input
│   └── Choose the body typeface
└── Typesetting                       pending
```

The interaction provider would receive the actual question. The observation provider would receive the information that the corresponding operation is waiting.

This would bring our two experimental lines together in a particularly useful way.

I would leave that for a subsequent experiment, however.

---

## Recommendation

I would proceed with O2 using the **event envelope**, process-local operation IDs, per-operation sequence numbers and the two additional methods `ID()` and `Child()`.

The public API for producing observations would remain remarkably small.

```
build := tool.Start(observer, "build")

render := build.Child("typeset")

render.Phase("paint", "Painting pages")
render.Progress(17, 84, "pages")

render.Finish(nil)

build.Finish(nil)
```

With these few calls, an application could describe an arbitrarily complex hierarchy of work to its environment.

And we would still have a library that performs no I/O, starts no goroutines, depends only on the Go standard library and knows absolutely nothing about Rex.
