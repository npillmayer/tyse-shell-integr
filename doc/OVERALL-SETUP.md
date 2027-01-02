My recommendation is to **start instrumenting one real component, as part of a broader integration experiment**. I would hold off on instrumenting all the CLIs until we have experienced what working with an integrated typesetting environment actually feels like.

I think we have reached an interesting turning point in our experiments. We have established the feasibility of most individual communication mechanisms. We now need to establish their usefulness in combination.

## 1. Where we stand

Looking back at our experimental programme, we have quite a substantial foundation.

| Capability | Experiments | Assessment |
|---|---|---|
| Application-independent interaction | D1 | Ready for experimental adoption |
| Structured interaction across streams | D2 | Available when needed |
| Native Rex interaction | R1 | Feasibility established |
| Delegation to a running Rex script | R2 | Feasibility established |
| Orchestration through Rex Lua | R3 | Demonstrated with simulated components |
| Application-independent observation | O1–O3 | Ready for experimental adoption |
| Terminal status reporting | O4 | Working implementation |
| Rex reception and Lua observation | O5 | Demonstrated with simulated workflows |
| Integrated authoring and typesetting workspace | — | Still unexplored |

There is a significant distinction between the last two rows. We know that Rex can receive an observation about a failed font lookup. We do not yet know how useful that information is to an author working on a book, or which component should be responsible for presenting it.

That is where I would concentrate our efforts now.

## 2. Is `tool` ready for actual use?

I believe it is, provided we continue to regard its API as experimental.

I would feel comfortable introducing the following abstractions into real application code.

| Abstraction | Intended use |
|---|---|
| `tool.Observer` | Optional recipient of application observations |
| `tool.Operation` | Lifecycle of a meaningful unit of work |
| `tool.Event` | Correlation and ordering of observations |
| `tool.MultiObserver` | Simultaneous reporting to different destinations |
| `tool.Interactor` | Resolution of questions through configurable providers |
| `osc7501.Reporter` | Optional terminal presentation |

The important investment here is the **instrumentation of meaningful application operations**. Once TySE knows how to report that it has started pagination, that knowledge remains valuable regardless of whether the eventual consumer is Rex, a TUI, a graphical application or a test harness.

There are, however, several issues I would leave open for now.

- Cross-process propagation of observations.
- Global operation and build identities.
- Delivery guarantees and asynchronous observation.
- Persistent observation histories.
- Representation of interaction and waiting states in terminal status.
- The presentation of diagnostics, artifacts and service readiness in Rex.

Real application experience should help us decide which of these warrant further library development.

## 3. A particularly important finding about our existing tools

I have looked at the current implementations of TySE and the Hugo adapter. There is an architectural detail that considerably influences my recommendation.

The Hugo adapter already supervises its subprocesses and **captures their stdout and stderr** in its [process runner](/Users/npi/prg/go/hugo-adapter/internal/process/process.go#L143).

Consequently, a standalone instrumented TySE command would work beautifully in Rex.

```text
Rex terminal
    └── tyse
          └── OSC 7501 → terminal
```

But the normal publication workflow looks more like this.

```text
Rex terminal
    └── tyse-hugo build
          ├── hugo
          ├── tyse
          │     └── stderr → captured by adapter
          └── qpdf
```

A TySE subprocess emitting terminal controls into its captured stderr would accomplish very little. It could also contaminate retained diagnostic output.

This exposes a question that our experiments have deliberately left open.

**Who owns the presentation of a composite operation?**

My current inclination is that the process owning the terminal should also own its status presentation. A supervising application can report the work it delegates, even before we have a mechanism for transporting detailed observations back from subprocesses.

The Hugo adapter is particularly well suited to this role.

## 4. The Hugo adapter as our first real integration target

The adapter already contains much of the information we need.

Its [application workflow](/Users/npi/prg/go/hugo-adapter/internal/app/workflow.go#L162) explicitly distinguishes phases including

- checking prerequisites,
- verifying the Hugo plan,
- capturing the print design,
- checking approvals,
- reusing accepted fonts,
- assembling the publication,
- preparing the typesetting project,
- rendering and publishing.

It also already has durable operation records, structured command results, supervised subprocesses and a mechanism for distinguishing the latest build attempt from the currently published PDF.

Introducing `tool.Observer` here should require relatively little conceptual change.

I would envisage the following distribution of responsibilities.

| Component | Initial instrumentation | Subsequent instrumentation |
|---|---|---|
| **`tyse-hugo`** | Build lifecycle, phases, delegated operations, publication outcome | Detailed child observations, interaction and recovery |
| **`tyse`** | Standalone rendering lifecycle, layout, pagination, output | Detailed progress, diagnostics, communication with supervisor |
| **`fontfind`** | Search, collection, candidate counts | Interactive resolution and delegated decisions |
| **PDF preview** | Service readiness and endpoint | Displayed revision, refresh and reconnection |

I would start with the first row.

## 5. A new series of experiments — I for Integration

I would propose **I1 — The observable publication workflow**.

The central question would be

> Can an author work on a real publication in a Rex workspace, initiate a build, understand its progress, inspect its outcome and continue reviewing the last successful proof when something goes wrong?

This is sufficiently close to our long-term vision to teach us something about the architecture, while remaining achievable with the components we already possess.

### The experimental workspace

I imagine something along these lines.

```text
┌──────────────────────────────────────────────────────────┐
│                       Rex session                        │
│                       TySE Manual                        │
├───────────────────────────┬──────────────────────────────┤
│                           │                              │
│  Authoring                │  Publication                 │
│                           │                              │
│  Editor                   │  tyse-hugo build             │
│  Markdown / CSS           │  Preparing HTML              │
│                           │  Typesetting …               │
│                           │                              │
├───────────────────────────┼──────────────────────────────┤
│                           │                              │
│  Build observer           │  Preview service             │
│                           │                              │
│  Rex Lua                  │  tyse-hugo serve             │
│  Operations               │  http://127.0.0.1:…          │
│  Progress and failures    │                              │
│                           │                              │
└───────────────────────────┴──────────────┬───────────────┘
                                           │
                                           ▼
                              ┌────────────────────────┐
                              │ Browser / PDF preview  │
                              │ Current proof          │
                              └────────────────────────┘
```

For the first experiment, I would be perfectly happy with a browser window alongside Rex.

The objective is to experience the workflow and learn where integration adds value.

### A particularly convenient starting point

The Hugo adapter already has real end-to-end integration scenarios.

- [P13 — Running CLI end-to-end acceptance](/Users/npi/prg/go/hugo-adapter/doc/qualification/p13/README.md)
- [P14 — Checking committed PDF preview](/Users/npi/prg/go/hugo-adapter/doc/qualification/p14/README.md)

These exercise real Hugo, fontfind, TySE and qpdf executables. They also support retaining a disposable project for manual preview experiments.

I would reuse this infrastructure. It gives us an opportunity to conduct a realistic integration experiment without first having to invent another publication fixture.

## 6. How I would divide I1

### I1.A — A real publication workspace

**No application instrumentation yet.**

Establish the baseline using the existing executables.

- Prepare a disposable publication project.
- Arrange a Rex session for authoring, building and previewing.
- Start the existing preview service.
- Build a real PDF.
- Change a paragraph and rebuild.
- Deliberately cause a build failure.
- Correct the problem and rebuild.

Record what the author can understand from the existing command output, terminal indicators and preview.

This also gives us an opportunity to evaluate the graphical aspects of Rex that the automated O5 experiments could not establish.

### I1.B — Instrument the Hugo adapter

Introduce the minimum useful observation facilities into `tyse-hugo build`.

Conceptually, a build might produce the following operation tree.

```text
Building TySE Manual
    ├── Checking prerequisites
    ├── Assembling publication
    │     └── Running Hugo
    ├── Preparing typesetting project
    ├── Typesetting
    ├── Validating PDF
    └── Publishing proof
```

The application would use ordinary `tool.Operation` facilities. The CLI would select the observer.

For example, we could experiment with an explicit option such as

```sh
tyse-hugo build --observe=osc7501
```

The precise spelling is still open.

I would preserve the existing behaviour when observation is disabled, including JSON output, exit codes, retained evidence and publication semantics.

At this stage, the adapter can report that TySE is running without knowing anything about TySE's internal pagination progress.

### I1.C — A live Rex observer

Adapt the [O5.C observer](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/o5/observe.lua) to a real publication.

Investigate which reactions are actually useful.

- Show the current build phase.
- Identify the operation that failed.
- Distinguish a failed child from a failed publication.
- Announce successful completion.
- Consult the adapter's structured status after completion.
- Establish which PDF revision is available for preview.
- Attach to an already running workspace.

This would be our first opportunity to combine terminal observations with application-owned state.

### I1.D — Orchestration and interaction

Only after gaining experience with the preceding steps would I introduce more active orchestration.

Possible experiments include

- initiating a build through a Rex action,
- opening or locating the existing preview,
- responding to missing or stale font prerequisites,
- invoking a font selection workflow,
- delegating an actual choice to the R1/R2 mechanisms,
- resuming a publication after an explicitly approved change.

This is where our R-series and O-series experiments would finally converge.

One important detail is that the existing adapter deliberately reuses accepted fonts during ordinary builds. Font discovery and approval belong to setup or review. I would preserve that distinction in the experiment.

## 7. The most important architectural question to test

I think the integration scenario should pay particular attention to three independent sources of information.

| Information | Authoritative source |
|---|---|
| What is happening right now? | Observer events and terminal status |
| What happened to my build request? | Command result and retained operation state |
| Which proof am I looking at? | Committed PDF revision and preview state |

Consider this sequence.

```text
Build 41
    Typesetting successful
    PDF validation successful
    Revision A published

Build 42
    Typesetting successful
    PDF validation failed

Current preview
    Revision A
```

An author should be able to understand all three facts.

A successful TySE operation does not guarantee a successful publication. An unsuccessful publication does not invalidate the previous proof.

Our existing adapter already supports these distinctions. The integration experiment should establish how effectively we can convey them to the author.

This also explains why I would resist making OSC 7501 carry every kind of information available in our Go event vocabulary. Terminal status is a deliberately selective representation of application state. The adapter's structured results and preview service provide complementary information.

## 8. When should we instrument TySE itself?

I would do that immediately after I1.B or I1.C, once we have observed a few real builds.

Suppose we discover that most of the elapsed build time is spent displaying

```text
Typesetting …
```

for thirty seconds. We would then have a concrete reason to introduce finer-grained TySE observation.

We could determine which information is genuinely useful.

- Loading document resources.
- Resolving styles and fonts.
- Constructing the layout.
- Paginating.
- Number of pages completed.
- Rendering the PDF.
- Committing the output file.

At that point we would also have a practical reason to revisit cross-process observation. We could evaluate whether a dedicated event stream, an inherited file descriptor, structured subprocess output or another Rex facility is appropriate.

That would give us a much better basis for deciding whether to revive parts of D3.

## 9. My proposed roadmap

| Experiment | Focus | Changes to real components |
|---|---|---|
| **I1.A** | Real authoring, build and preview workspace | None |
| **I1.B** | Observable publication workflow | Hugo adapter |
| **I1.C** | Live Rex observation and useful reactions | Primarily Lua |
| **I1.D** | Workspace orchestration and interaction | Selected integration points |
| **I2** | Detailed typesetter observation | TySE |
| **I3** | Observation across process boundaries | TySE and adapter |
| **I4** | Real font discovery and delegated interaction | fontfind and adapter |

The later experiments should remain provisional. I1 may change our priorities considerably.

---

**My preference would be to proceed with I1.A next.** We have spent considerable effort establishing what is technically possible. I would now like to experience the system from the perspective of someone actually writing and typesetting a book.

Then, with I1.B, we can make our first genuine investment in application instrumentation, retaining the opt-in architecture and keeping Rex dependencies outside the application logic.

No implementation changes made.

