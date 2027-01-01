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
