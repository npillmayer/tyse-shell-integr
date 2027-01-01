# Orchestrating the TySE toolchain

Build tools that work together from an ordinary shell. Give each tool a
way to report its work, ask for a decision and return a usable result.
**Make the integrated workspace optional.** Rex is our first target. The
same tools should be usable from a build script, an editor or another
capable terminal multiplexer.

[Publication workflow](#from-manuscript-to-proof) ·
[Communication](#what-must-cross-a-tool-boundary) ·
[Findings](#what-the-experiments-established) ·
[Options](#which-architecture-fits-a-particular-job) ·
[Component design](#groundwork-for-the-four-components)

## Why this matters

Imagine editing the TySE Manual. The same manuscript should produce a
website and a paginated book. After a change to a chapter, the author
wants to see a proof, learn why a line broke differently and know which
version is on screen. If a font choice is ambiguous, someone needs to
resolve it. If the next build fails, the author still needs the last
readable proof.

TySE is the Go program that lays out HTML and CSS and renders pages.
Several other programs have work to do before and after that step.
**Orchestration** means deciding which operations to run, supplying their
inputs, handling questions and failures, and making the result available
to the next participant. Today an author and the Hugo adapter share that
work. A script can take over some of it.

A **terminal multiplexer** keeps sessions and their programs together
and lets clients attach to them. Rex also lets Lua scripts run commands
and route requests to connected programs. A single workspace could keep
a build running on one machine while the author reviews its PDF and
answers questions on another.

### Why opt in?

We want Rex to be able to orchestrate the whole workflow. We also want
to ship useful tools while both projects evolve. An author may have to
configure a project by hand, run the build and open a preview URL. Each
step must remain possible without a multiplexer. Later, the author can
enable status in a terminal, add an interactive picker or hand an entire
sequence to a workspace script. Each addition should save work on its
own. We have left the production transport and the choice of supervisor
open.

## From manuscript to proof

The existing command-line workflow is the starting point. A **proof** is
a PDF for review. A **prepared project** is a captured set of inputs that
TySE can render again, including the content, ordered styles, font mapping,
resources and an inventory. Raw Hugo output alone is insufficient.

![Hugo content and approved fonts feed the prepared project. TySE renders a candidate. The adapter reports the build outcome separately from the last committed PDF. Preview reads both.](diagrams/toolchain-proof.png)

[Graphviz source for the publication workflow](diagrams/toolchain-proof.dot)

1. **Prepare the sources.** Hugo is a static site generator. The Hugo
   adapter, `tyse-hugo`, runs it with the project's print configuration,
   orders the selected content and collects the styles and resources
   for the book. Authors can keep using their editor and web sources.
2. **Resolve fonts during setup or review.** `fontfind` searches catalogs,
   reports matches and can collect font files and a mapping. The adapter
   retains a candidate font set for review. Applying the reviewed set is
   an explicit operation. Ordinary builds reuse the accepted bytes. A
   stale or missing prerequisite needs attention.
3. **Typeset.** The adapter supplies a prepared project and page templates
   to `tyse`. TySE shapes text, breaks lines, paginates and renders. It
   writes a complete PDF before replacing its destination.
4. **Publish.** The adapter checks the candidate PDF with `qpdf` and
   verifies that the build is still eligible to publish. The adapter owns
   the selection of a committed revision. Even a well-formed PDF from an
   older build can lose that race.
5. **Preview.** `tyse-hugo serve` is a read-only service on the build
   machine's loopback interface. A browser displays the selected PDF and
   receives status updates. Builds run separately. The viewer consumes
   the rendered pages without repeating layout.

Two identities matter here. A **build attempt** records what happened
when someone requested a build. A **PDF revision** identifies a finished
artifact. If attempt 42 fails after attempt 41 published revision A, the
correct display is “Build 42 failed. Showing revision A.” A viewer that
reconnects can recover both facts from a fresh snapshot.

## What must cross a tool boundary?

Consider a search for the book's body font. A progress display, a reviewer
and the next command all care about that search for different reasons.

| Communication | Example | Who may act on it |
| --- | --- | --- |
| Command and control | Search these catalogs for the body font. Cancel this attempt. | The caller starts and supervises work within an agreed scope. |
| Observation | Three catalogs searched. Two faces match. | Any number of observers can display or record safe facts. Work continues without them. |
| Interaction | Which of these two faces should the book use? | One designated handler returns a decision or explicitly passes the question along. The tool validates the answer. |
| Result and artifact | The chosen face ID, the collected font mapping or a committed PDF reference. | The next operation checks the result and consumes the referenced data. |
| State snapshot | The latest build failed and revision A is still selected. | A new or reconnecting observer can recover without replaying the build. |

A tool can announce that it is waiting. Seeing that announcement grants
no authority to answer. Likewise, a “done” indicator cannot tell the
preview which bytes to serve. The command result and the publication
record carry that information.

### One question, several possible answerers

The font experiments use two faces named *Example Serif*. The system
face has ID `face-1` and the project face has ID `face-2`. Their labels
can coincide and their positions can change. Only the ID identifies an
offered option within this question.

The Go package `tool` calls an answer provider an **interactor**. Its
`Ask` method takes a request and a cancellation context. A local rule,
a console prompt or a remote client can all fill that role. A
**supervisor** is a program that starts and monitors a child process.
It can also answer questions for the child. In this pseudocode,
`Chain` gives the providers a turn in the order chosen by the caller.

```text
providers = [local font policy]
if a project supervisor was supplied
    append that supervisor to providers
if the caller explicitly enabled a picker
    append that picker to providers

face, error = Choose(Chain(providers), key="font.body", subject="book",
                     candidates=local faces, describe=ID + label + description)
if error is InputRequired
    return the unanswered request for review
if there is any other error
    stop this operation and report the cause
continue with the original local face
```

The question describes the candidates. The Go process retains the live
objects, including any code that opens a font. `Choose` first checks for
unique, nonempty IDs. It then verifies the answer kind and looks up the
returned ID in the original set. The caller still checks that the
resource is usable. Choosing a face grants no permission to download it,
replace an approved set or publish a book.

**Only an explicit pass lets the next provider try.**

| Outcome | What happens next |
| --- | --- |
| Valid selection or an explicit Yes or No | Use the answer. A No ends a confirmation. |
| Exactly `(nil, tool.ErrUnhandled)` | Try the next provider. A remote policy can express this with `{"outcome":"unhandled"}`. |
| No provider answers | `Choose` or `Confirm` returns `*tool.InputRequired` carrying the question. An interactor can also return this explicitly to defer and stop. |
| Dismissal, cancellation, timeout, invalid answer, lost connection or provider failure | Stop and report the cause. Never turn failure into consent or prompt a second person. |

This is how opt-in works when something is missing. A tool with no
observer still runs. A tool with sufficient approved inputs can complete
unattended. A tool missing a required decision can explain what is needed
and exit. Once a caller explicitly selects a supervisor, losing that
connection is a failure.

### When a decision must outlive the command

A **live** choice is appropriate while the tool can keep a small set of
candidates valid and wait within its deadline. **Deferred review** is
appropriate when a person may need hours, the choice is consequential or
the operation holds a lock. Retain the exact plan, release the lock and
end the attempt. A later command must recheck the plan and current project
before applying anything.

The real adapter already illustrates this distinction with `fonts plan`,
`fonts plan show ID` and `fonts apply ID`. The reviewed identifier names
a retained candidate. An ephemeral `face-2` answer from a picker would
be insufficient. `InputRequired` describes a missing decision in Go.
The application owns persistence, authorization and any later resumption.

## What the experiments established

The **D series** isolated delegation from any particular host. The
**R series** asked how much of the communication Rex could provide.
In Rex, an **action** is a named operation that accepts arguments and
can return a result. An action can be configured on the server or offered
by a connected program. That second possibility lets a request reach one
particular running project.

The Rex runs used the macOS CLI and server at version 1.0.1, API revision
31. The Go font finder in the Rex experiments uses four fictional faces.
The R3 adapter is a small shell script that simulates preparation and
finishing. These tests establish communication behavior. They stop short
of a complete Hugo, TySE and PDF preview build.

| Experiment | Observation | Architectural consequence |
| --- | --- | --- |
| **D1 · Local decisions** | Go policies and scripted providers answered selections and confirmations. The chosen value retained its original Go identity. Tests distinguished a policy miss, No, dismissal and missing input. | Keep one small question interface. The application can change providers without changing its font logic. |
| **D2 · Two-way streams** | Plain JSON and a JSON-RPC 2.0 subset passed the same 21 scenarios over an in-memory connection. Either end could ask a question while answering another. Replies reached the right caller even out of order. | Both formats work. A pair of real subprocesses and cancellation of a remote request still need testing on this transport. |
| **R1.A and R1.B · Configured action** | A Lua action maps descriptions to a native Rex picker. A Go interactor invokes it by name and recovers the original face by ID. Automated checks used a simulated picker and a stand-in CLI. | A Go program can offer a Rex presentation option. Actual device selection and prompt lifetime after cancellation still need graphical-client checks. |
| **R2.A and R2.B · Directed requests** | Two running Lua clients retained independent state. Each received calls addressed to its own client ID and replied on the receiving connection. Advertising `tyse.font.select` let Rex check the action and its argument schema. An expired ID failed. | A particular running project can answer a question using private state. A generic broadcast channel is unnecessary for that exchange. |
| **R2.C · Go delegation** | Go tried a local preference, a named client and optionally a picker. Only an explicit policy miss reached fallback. A stale ID or malformed answer stopped the chain. Live routing used a real server with simulated picker input. | The same Go interactor can use a configured action or a live supervisor. The caller chooses the order. |
| **R3.A · Sequential workflow** | Lua ran preparation, font selection and finishing in order, passed JSON between them and detected failure, invalid output and timeout. | For a self-contained operation, conventional command results suffice. |
| **R3.B · Live workflow** | One script launched the child and answered its request. Two overlapping workflows on one server obtained different choices. Local completion without a question also worked. | A standalone Rex script can supervise an interactive job using Rex's own request routing. |

### How R3.B worked

In R3.A, Lua supplied the preferred ID as a child argument. In R3.B it
kept the preference private. A child without a local answer had to ask.
**A supervisor must remain able to receive questions while its child
is running.** If the parent blocks until exit and the child waits for a
reply, neither can finish.

![A Lua script registers itself and starts the Go child. Rex routes the child's question and the parent's answer. The final choice returns over the child's ordinary stdout.](diagrams/rex-supervised-choice.png)

[Graphviz source for the live exchange](diagrams/rex-supervised-choice.dot)

A Rex **client** here is a connected program. The standalone script's
CLI connection is itself a client. Lua advertised the action, assigned a
temporary label and found exactly one connected client with that label.
It passed its full client ID and the server address to the child. That ID
addresses a connection for its lifetime. A separate **call ID** matches
one request to one reply.

The script used `rex.exec.start` and returned control to the event loop.
Go invoked `rex -C CLIENT do tyse.font.select --args - --json` on the
chosen server. Lua received `client_perform_requested`, checked the
project, key and offered IDs, and sent `client.reply` on the same
connection. A timer collected the child after exit.

Three different results contain the same ID in a successful run.

| Producer | Example result | What the recipient learns |
| --- | --- | --- |
| Lua policy | `{"outcome":"answered","answer":{"selected":"face-2"}}` | The supervisor recommends this offered ID. |
| Go child | `{"selected":"face-2"}` | Go validated the choice and resolved its own resource. |
| Mock adapter | `{"outcome":"prepared","project":"book","body_font":"face-2"}` | The adapter accepted the decision for this book. |

Lua supplies `finish` with the ID from **the child's stdout**. That is
also the right source when the child already has a local choice and
never asks Lua anything.

All 17 R3 checks passed. Interrupting the workflow stopped the sleeping
child used in the cancellation check. Cleanup of a whole process tree
and withdrawal of an already displayed remote prompt remain unverified
in this setup. The fixture's `prepare` and `finish` steps model the
handoff. The real adapter retains its existing command interface.

## Which architecture fits a particular job?

Choose according to who holds the necessary state and how long it has
to live. These arrangements can coexist in one project.

| Need | Suitable arrangement | Trade-off |
| --- | --- | --- |
| Repeat a known build locally or in continuous integration | Commands, files, explicit exit status and structured results. The author, a shell script or the existing Go adapter coordinates them. | Simple and reproducible. Missing decisions require a separate input or review step. |
| Ask a person an occasional question | Keep supervision in Go and supply an interaction provider such as a console or the configured Rex action `tyse_pick_font`. | The workspace supplies the UI. The application must decide which questions that UI may answer. |
| Consult a running project | Send a directed action to a designated receiver as in R2. | The receiver can use project state. Its identity and connection lifetime matter. |
| Coordinate tools in an integrated workspace | Let a Rex Lua script sequence ordinary commands as in R3.A and handle live requests where needed as in R3.B. | Lua must handle timeouts, child cleanup and event dispatch. The adapter still owns durable publication decisions. |
| Support live delegation without Rex | A Go supervisor could connect D2 peers over dedicated pipes passed to a child at launch. An explicit protocol mode could use stdin and stdout instead. | Works independently of the workspace. We would own message framing, cancellation and process cleanup. |
| Keep a project open between builds | A future multiplexer pane or plugin could expose project operations and display status and proofs. | Its lifetime and presentation capabilities need separate evaluation. |

The options also combine. A Go supervisor could handle questions from
children over pipes and consult a Rex picker only for the choices that
still need a person.

**We have paused D3**, the proposed experiment with inherited pipes.
R3.B answers the immediate Rex question. D3 becomes useful if a real
caller needs live cross-process dialogue outside Rex. We have kept both
D2 codecs. A general hierarchy of supervisors, a persistent Rex project
block (R4) and a native PDF viewer remain open options. No choice among
them is a prerequisite for making the tools work well together.

## Groundwork for the four components

Keep the common Go vocabulary in `tyse-shell-integr/tool` for now.
The existing `Interactor` handles questions. A proposed `Observer`
would receive facts about work. At startup, the command could supply
both facilities to an operation. Several observers could see the same
fact while a single chain handles each question.

For example, the TySE command knows when pagination begins. It can
report that fact once. A console observer can write a short message,
and a workspace observer can update a status display. Neither the
pagination algorithm nor the PDF renderer needs to import Rex or Lua.
The same principle keeps catalog types, project records and viewer
state with the tools that own them.

### Give each component a clear contract

| Component | Existing boundary | Proposed communication work |
| --- | --- | --- |
| **Font discovery · `fontfind`** | Searches saved catalogs of local and online fonts, reports match confidence and can collect a font set with `fonts.yaml`. | Describe ambiguous choices with unique IDs, source and useful differences. Report search and collection progress. Keep permission to obtain a font separate from choosing it. Return a reviewable result if no handler is available. |
| **Hugo adapter · `tyse-hugo`** | Runs Hugo, owns approved inputs, coordinates tools, validates outputs and exposes structured operation results and status. | Relate child operations to the build attempt. Supply project policy and explicitly authorized providers. Forward unresolved questions once. Report which candidate was accepted and which revision actually became current. |
| **Typesetter · `tyse`** | Consumes explicit inputs, writes a PDF to a file and reports completion or errors on stderr. | Report phases such as input validation, layout, pagination and writing. Include counts when known, actionable diagnostics with source locations when available, and the final output identity. Leave font discovery and user interface code outside layout. |
| **PDF preview · `tyse-hugo serve`** | Prints a startup URL and offers a browser view, current state, an update stream and revision-specific PDF access. | Announce readiness and the reachable endpoint in machine-readable form. Expose which revision a viewer selected. Verify what the viewer actually displays after an update, failure or disconnect. |

### Keep results, observations and questions independent

- **Define the command contract.** Document inputs, working directory,
  versions, result shape, exit status, side effects and timeouts. Preserve
  existing flags. In a machine-readable mode, keep stdout for the promised
  result and stderr for human diagnostics. Keep terminal controls out of
  both captured data and PDF bytes. A file may already have been written
  when a later step fails. Consult the publication record before retrying.
- **Report work in terms of operations.** Give an operation an ID, an
  optional parent ID and an ordered sequence of updates. Record start,
  phase, measurable progress, diagnostics, waits, resumption and one final
  outcome. Give diagnostics a stable code, severity, safe message and
  source location where known. Report “12 pages laid out” if the total is
  unknown. A slow observer can miss progress without blocking a reply or
  changing the build result.
- **Scope interaction.** Bind the question to the intended project,
  operation and permitted receiver. Check the offered IDs, accept at most
  one reply and disregard late answers. A client label helps discovery.
  It cannot establish authority to change a project. Keep credentials,
  private paths, raw logs and prompt contents out of general status.
- **Own process lifetime.** The launcher drains output, bounds waits,
  propagates cancellation and cleans up its children. Treat disconnection
  as a defined outcome. Stopping a local wait does not guarantee that a
  distant handler has stopped. Recheck durable state before retrying a
  change whose outcome is uncertain.
- **Make recovery possible.** Keep authoritative state with the component
  that commits the change. The preview already exposes `/status` and
  sends full snapshots on `/events` using Server-Sent Events. A viewer
  can fetch `/pdfs/ID/document.pdf` for a particular revision. Never infer
  the current proof from the last progress message seen.

### Add the workspace one capability at a time

**Status.** A terminal adapter could translate ordinary observations into
Program Status Protocol messages (OSC 7501). For example, a TySE build
could move from working to blocked while a live question is pending, then
back to working and finally to done or error. A parent capturing child
output should own terminal writes. A service can be idle while the latest
build still shows an error. This display needs no authority to answer.

**Preview.** Our initial preview target is a browser alongside the shell.
Opening a PDF gives a snapshot. Opening the service URL lets the viewer
follow new revisions. For remote builds, the options to test are
`rex open` for client-side opening and port forwarding to the loopback
service. Preserve its host and origin checks. Check the actual PDF pages,
reconnection, zoom and scroll behavior. Terminal page images, a dedicated
graphical pane and safe restoration of a viewer after restart can be
evaluated independently.

**Interaction and orchestration.** Supply a picker, a running supervisor
or a Lua workflow where it helps the author. A different multiplexer can
map the same observations and decisions to its own facilities. It need
not implement Rex's API. Keep application policy and the rules for
accepting fonts and publishing PDFs in the applications.

## A practical test for a new contribution

Start with the same book and approved inputs in an ordinary shell and
in an integrated workspace. Can both produce the same proof? Can an
unattended run identify missing input without hanging? Can an observer
disconnect without affecting the result? If the next attempt fails, can
a newly connected viewer identify both the failure and the proof it is
showing? Those questions are a useful acceptance test for each new
integration.

## Where to look in this repository

- [Local interaction](../tool/interaction.go) and [examples](../tool/example_test.go)
  implement D1. [Stream examples](../tool/stream/example_test.go) cover D2.
  These are subpackages of `tyse-shell-integr`. Extraction can wait until
  several consumers clarify the boundary.
- The [Go API proposal](tool-interaction-design.md) sketches a broader
  host, observer and operation model. Those facilities are still proposals.
  The implemented core covers selection, confirmation and delegation.
- [R1](../experiments/rex/r1/README.md), [R2](../experiments/rex/r2/README.md)
  and [R3](../experiments/rex/r3/README.md) contain the fixtures, checks
  and instructions. From the repository root, `go test -race ./...` runs
  the offline tests. With Go, Rex and `jq` available, run
  `sh experiments/rex/r3/check.sh` to compare the two workflows.
- The [original handoff](tyse-shell-integr-handoff.md), [opt-in rationale](REX-INTEGR.md)
  and [orchestration notes](REX-ORCHESTR.md) preserve the earlier questions
  and alternatives. The experiment guides record which paths were exercised.

The diagrams are maintained in Graphviz DOT. To regenerate the inline
previews from the repository root, run

```sh
cd doc/diagrams
dot -Tpng -Gdpi=144 toolchain-proof.dot -o toolchain-proof.png
dot -Tpng -Gdpi=144 rex-supervised-choice.dot -o rex-supervised-choice.png
```
