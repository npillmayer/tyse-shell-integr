# TySE Shell Integration — Research and Architecture Handoff

**Target repository:** `tyse-shell-integr`  
**Status:** Exploratory; no implementation authorized  
**Research snapshot:** 31 December 2026  
**Primary subject:** Rex by Mitchell Hashimoto / Superlogical  
**Secondary subject:** Portable terminal protocols and document-preview services for TySE

---

## 0. Instructions for the receiving coding agent

This document is the starting point for a collaborative technical investigation. It is not a request to implement a feature, scaffold a project, establish a public API, or create a release. Treat the proposals and examples below as hypotheses to examine with the repository owner.

The owner intends to create a separate GitHub repository named `tyse-shell-integr` to investigate how TySE could integrate with emerging terminal environments, particularly Rex. The repository may initially contain little more than this handoff. Its location, module path, dependencies, and eventual structure have not been decided.

### Initial mode of work: research and discussion only

- Read this handoff, the local repository's instructions, and any relevant existing design documents the owner makes accessible.
- Establish what is actually implemented in TySE, what is merely designed, and what interfaces are available today. Do not equate this document's examples with existing APIs.
- Recheck Rex's current documentation, changelog, and the specifications linked below. The project is developing rapidly.
- If the owner permits, inspect locally available executables and repositories read-only (for example, version/help output and existing interfaces). Ask before installing software, activating a preview channel, launching services, or making network-facing changes.
- Challenge assumptions and present alternatives, trade-offs, unknowns, and questions to the owner.
- **Do not write integration code, generate scaffolding, change Go modules, modify TySE or Rex configuration, commit changes, or create protocol implementations until the owner explicitly approves a subsequent implementation task.** Any proposed experiment in this document is a candidate for later authorization, not an instruction to perform it now.
- Do not create the GitHub repository, clone inaccessible private repositories, or make changes to them on the owner's behalf.

A useful initial response from the coding agent would be a short assessment of the current state, a prioritized list of open questions, and a suggested order of discussion. An architecture decision record or a small experiment may be useful later, but only after its scope has been agreed.

## 1. Motivation and desired outcome

TySE is an emerging typesetting system written in Go. It is intended to provide sophisticated, programmable typography for HTML/CSS-based documents without requiring a monolithic desktop publishing application.

A command-line-oriented architecture is deliberate. Authors should be able to work with their own text editors, build tools, document formats, code generators, scripts, and version control, while the actual typesetting and pagination remain the responsibility of TySE.

One particularly motivating use case is the **TySE Manual**, a documentation project intended to serve both as the manual for the system and as a proof of concept for typesetting an entire technical publication with TySE itself. Its source is envisioned as a repository of authorable material, with online and paginated PDF editions, potentially also an eBook edition. This would be analogous in spirit to using a new compiler to compile itself or using a new typesetter to produce its own manual.

Recent developments in terminal architecture make an integrated authoring workspace worth investigating. The goal is not merely to launch a PDF viewer from a command line. It is to explore whether a persistent, programmable development environment can make the authoring, compilation, previewing, inspection, and automated evaluation of typeset documents feel like parts of one coherent workflow.

The most promising long-term result would be a **portable document-preview and inspection service**, with Rex as one frontend among several. Rex-specific functionality should be adopted where it provides an appreciable benefit, not allowed to dictate the core typesetting architecture.

### Representative use cases

1. An author edits Markdown or HTML and sees the paginated PDF update automatically.
2. A programmer changes CSS, font configuration, or the typesetter itself and immediately inspects the effect on page geometry.
3. TySE typesets its own manual while a coding agent diagnoses and fixes layout defects in an adjacent pane.
4. A document is compiled on a remote development host, but previewed on the author's Mac.
5. The user disconnects a client and later rejoins the same authoring session on another device.
6. Build state and actionable diagnostics are available to the terminal, the author, and automated tools without scraping textual output.
7. Eventually, a selected page can be inspected with layout overlays and source-location information, subject to the appropriate TySE capabilities.

None of these use cases requires replacing the author's editor or inventing a new document source language.

## 2. Existing TySE architectural context

The following is a summary of earlier architectural discussions. It is not a verified inventory of the current Go repository and must be reconciled with the actual code and design documents.

### 2.1 Input and document workflow

- HTML/CSS is the intended principal layout input.
- Markdown and Hugo are candidate authoring and site-generation tools upstream of TySE.
- The intended workflow can support both an ordinary web edition and a paginated print/PDF edition.
- In prior discussions, a browser was regarded as the most portable live-preview frontend. On macOS, Preview and Skim are also interesting PDF-native frontends.
- The browser need not replicate the layout performed by TySE to display the final print result. A PDF viewer or rendered page images may be used.

### 2.2 Layout and pagination

The design includes semantic and styled document structures, box trees, paragraph shaping, line breaking, pagination, and explicitly defined page templates with named frames.

The main text flow and secondary flows (e.g. figures, footnotes) may compete for space, with frame dimensions determined by constraints and iterative layout. The author has existing Go projects dealing with page layouts, constraints, Unicode handling, and rope-like text representations.

At the typographic layer, the project uses the Khipu metaphor: a sequence of knots representing text, glue, kerns, discretionary breaks, and related material. These representations are distinct from final laid-out page graphics.

### 2.3 Rendering and backend neutrality

The planned rendering boundary is significant for shell integration:

```text
HTML/CSS input
      |
      v
Styled document and layout structures
      |
      v
Line breaking, page layout, fragmentation
      |
      v
Paginated page-fragment trees
      |
      v
CSS painting order
      |
      v
Backend-neutral ordered display list
      |
      v
Output backend (initially PDF)
```

The proposed `docrender` rendering module consumes already-laid-out material, establishes CSS painting order, and produces backend-neutral display lists. PDF output is intended to use Folio, with TySE supplying the font-related functionality required by the backend.

The previously discussed print-ready extension point is downstream of layout, pagination, and painting-order determination. An extension may inspect, filter, recolor, buffer, reorder, or compose ready-to-render pages/paint operations. It should not have to re-enter the layout tree.

This boundary must be preserved. In particular:

- A viewer must not independently rerun text shaping or pagination.
- A preview should normally reflect the same final output the print backend produces, including applicable print extensions.
- A diagnostic overlay may depend on additional information from layout, but must be an explicitly separate capability, rather than a reason to make the rendering backend inspect upstream trees.
- The possible source-mapping or layout-inspection interface discussed below is not the same as the post-layout print extension API.

### 2.4 Scripting and extensibility

Starlark has emerged as the preferred candidate for embedded document/layout extensions. Prior discussions contrasted its immutable module state, native domain types, and scripting API design with Tengo and Typst. These decisions are related to the larger TySE architecture but are not prerequisites for Rex integration.

Rex uses Lua for its own configuration and automation. That does not imply Lua should become the TySE scripting language. If necessary, a small Rex-side registration/configuration shim might be acceptable; the intention remains to write integration components in Go wherever practical.

## 3. What Rex is — and what it is not

Rex is a new terminal environment from Superlogical, founded by Mitchell Hashimoto (also known for Ghostty, Vagrant, and Terraform). It is better characterized as an integrated terminal emulator, transport, persistent session server, multiplexer, and programmable workspace than as a replacement command shell.

A conventional remote workflow frequently layers a terminal emulator, local shell, SSH, remote shell, and a multiplexer such as tmux. Rex combines significant parts of these functions into one client/server architecture. Ordinary shells and existing PTY-based applications continue to work.

Its terminology is approximately:

| Concept | Meaning |
| --- | --- |
| Session | A persistent group of related work, for example a project |
| Window | A tab within a session |
| Block | A pane; historically a terminal, with custom application block types now emerging |
| Server | Owns sessions, processes, terminal state and connections |
| Client | Displays sessions and blocks and sends input/control requests |

Rex clients and its CLI can connect to a server locally or remotely; the exact connection modes, platforms, and authentication mechanisms should be checked against the installed version.

### 3.1 Why this architecture matters

The server keeps running when the graphical client disconnects. That makes Rex especially suitable for persistent jobs such as document watchers, build processes, and coding agents. With a remote server, the local viewer and the typesetting process need not reside on the same host.

Rex also exposes programmatic control of sessions, panes, process launches, events, and block-specific methods through its CLI, server API, and Lua configuration/automation.

```mermaid
flowchart TD
    Mac[Mac client] --> Rex[Rex server]
    Tablet[Other client] --> Rex
    Agent[CLI or coding agent] --> Rex
    Rex --> Term[Shell and terminal processes]
    Rex --> Plug[Custom block plugin]
    Term --> Watch[TySE watcher]
    Plug -. proposed .-> Watch
```

The diagram is a logical sketch; it is not a description of Rex's exact transport or an assertion that the custom plugin connection to TySE exists.

### 3.2 Status as of the research snapshot

Rex must be treated as a rapidly evolving ecosystem. Documentation and previews can differ. The following capability matrix is based on the published documentation and December 2026 changelog:

| Mechanism | Reported status | Significance |
| --- | --- | --- |
| Rex CLI and server control API | Documented | Launch, inspect, and arrange project workflows |
| Program Status Protocol, OSC 7501 | Documented | Portable status and progress signals |
| Client-side opening of files and URLs | Documented | Remote PDF and local-browser integration |
| Kitty Graphics Protocol | Reported supported; changelog documents file-to-stream translation | Image-based previews in ordinary terminal panes |
| Program Resume Protocol, OSC 7577 | Documented | Optional restoration of watch sessions |
| Third-party block plugins | Experimental in Rex Server 1.1.0 previews | Non-PTY application panes |
| Lua-defined custom blocks | Experimental in preview | Alternative to external plugin binaries |
| Fully graphical custom block UI | Announced as forthcoming in the December 21 demo | Candidate for a native document viewer; do not assume available |

The server changelog dated 23 December lists **1.1.0-preview.4**. This is a cited snapshot, not a requirement to install that version or a guarantee that it is the latest build on every channel.

Official documentation and changelog: [S1], [S2], [S3].

## 4. Integration levels — independent options, not mandatory stages

There are at least five meaningful levels of integration. Lower levels can become useful deliverables on their own, and higher levels should not be undertaken prematurely.

| Level | Integration | Expected benefit | Maturity/risk |
| --- | --- | --- | --- |
| A | Generic CLI support and OSC 7501 | Clear operational status for TySE and agents | Low incremental complexity |
| B | `rex open` plus an independent HTTP live-preview service | Remote/local PDF preview without custom Rex plugins | Documented Rex functionality; viewer semantics to investigate |
| C | Terminal page preview using Kitty graphics | Rendered page inside a terminal pane | Portable beyond Rex, rasterization and TUI complexities |
| D | OSC 7577 | Resume a safe document watcher after server restart | Optional, security-sensitive |
| E | Native Rex block adapter | First-class preview/inspection application pane | Preview-stage SDK and unknown GUI details |

The priority hypothesis is **A + B first**, with C as a distinct optional experiment, D if session restoration becomes useful, and E after the relevant block interfaces stabilize. In particular, A or B do not require C, D, or E.

## 5. Program Status Protocol (OSC 7501)

The first protocol to investigate is a small, terminal-independent terminal escape-sequence standard published by Rex's creators. It distinguishes an application's operational state from its textual log output.

### 5.1 Documented semantics

| Wire state | Proposed TySE interpretation |
| --- | --- |
| `idle` | Ready and waiting for another command or source change |
| `working` | Compilation or a particular typesetting phase is in progress |
| `done` | Successfully completed work that is ready to inspect |
| `error` | A build failed; details remain in regular diagnostics |
| `blocked` | Work cannot continue without a user's action |
| `clear` | Remove the specified status record and its children |

The optional fields include an application identifier, record ID, short title, message, percentage progress, and a kind for blocked states. Progress is an integer in the range 0–100; omit it if the total work is unknown. Messages and titles are encoded using standard Base64 of UTF-8 bytes.

The record system supports hierarchy, for example a root program record and child records for separate workers or stages. Each report replaces the corresponding record, including omitted fields. Status lifetimes differ: terminal process exit or a new shell prompt clears working/blocked records, while completed/error records can remain visible. Cancellation is represented by idle, not automatically by error.

The specification also provides optional feature detection. See the normative document [S4] for allowed fields, syntax, state lifetimes, limits, and sanitization requirements rather than inferring them from the examples.

### 5.2 Illustrative protocol representation

The following is a wire-format example, not proposed production code. Here ESC is byte 0x1B and ST is the string terminator, normally ESC followed by a backslash:

```text
ESC ] 7501 ; state=working:app=tyse:msg=UGFnaW5hdGluZw== ST
ESC ] 7501 ; state=working:app=tyse:progress=75 ST
ESC ] 7501 ; state=done:app=tyse ST
```

The first message decodes to "Paginating". The second report illustrates that a percentage can be supplied; because it replaces the previous record, it intentionally does not retain the old message. A real implementation must emit each wanted field in each report.

A possible Go function boundary, purely illustrative:

```go
// Hypothetical adapter boundary, not a TySE API.
type StatusReporter interface {
    Report(event BuildEvent)
}
```

The preferred architectural direction is for the compiler or watcher to expose meaningful build events, if it does not already do so. The terminal adapter would convert those events to OSC 7501. It should not introduce terminal escape sequences into the compiler's domain model.

### 5.3 Questions and design concerns

- Does TySE have a build/event observer already? Where should phase notifications originate?
- A single build can be short, long, cancelled, or superseded by a new change. What state transitions should a watcher emit after each outcome?
- How should `done` and `error` remain visible long enough for an unfocused session to be useful, while the watcher itself returns to waiting?
- Pagination may require multiple passes. Can overall progress be estimated meaningfully, or should the status be indeterminate?
- Could hierarchical records help with parallel document builds? Is this needed initially?
- Where is the correct terminal sink when standard output contains PDF or structured JSON? Is standard error a terminal? Is a separate TTY sink appropriate?
- How should opt-in/opt-out and feature detection work across Rex, Ghostty, Kitty, tmux, SSH, ordinary shells, and non-interactive CI?

Escape sequences must never contaminate machine-readable output, PDF bytes, piped logs, or redirected files. Handle concurrent status writes without interleaving bytes; enforce the protocol's message limits, valid state values, permitted character sets, and escaped-sequence safety. The protocol is a presentation signal, not the authoritative build history or diagnostics store.

## 6. Opening documents on the client machine

An immediately valuable Rex facility is its documented command to open URLs or files at the graphical client:

```bash
rex open manual.pdf
rex open http://localhost:8765
```

For a file on a remote Rex server, the first command transfers the file and opens it on the machine with the selected Rex client. For a localhost URL, the second makes use of Rex's forwarding so that the local browser can access the service on the remote host. The `rex-open` executable is also available as a browser-launch integration, including use through the `BROWSER` environment variable.

See the CLI reference [S5] for client selection, forwarding behavior, and relevant environment variables.

### 6.1 Single-shot versus live preview

Opening an artifact once is attractive for a manual build or a proof-of-concept. A transferred PDF is a snapshot, however. It must not be assumed that subsequent remote file changes update the client-side copy.

For continuous preview, the proposed direction is to open a live document viewer served by a TySE watch process. Rex forwards the connection, but the viewer uses its own refresh mechanism. This allows remote and local preview to have broadly the same semantics.

### 6.2 Mac-specific considerations

On a local Mac, a conventional OS opener can open Preview or another default PDF application. Skim may also provide useful reload behavior. The user has experience with Skim and is open to using it.

A live browser frontend remains the portable baseline. Before selecting a frontend, investigate:

- Whether Preview or Skim preserves page and zoom on replacement of the local PDF;
- whether an atomic file replacement is observed by the chosen viewer;
- how a remote snapshot would be refreshed;
- how long Rex's automatically created forwards survive and how they behave after disconnection or multiple connected clients;
- whether the service should bind to loopback and how the host/port is communicated to the correct client.

Do not assume that `rex open` is needed by all TySE users. A solution should work when Rex is absent.

## 7. A Rex-independent TySE preview service

This is the most strategically important design topic, and the one with the greatest value independent of the fate of Rex.

The following architecture is a proposal, not an existing API:

```mermaid
flowchart TB
    Source[HTML/CSS and authoring sources] --> Build[TySE compiler or watcher]
    Build --> DL[Final ordered display lists]
    DL --> PDF[PDF backend]
    PDF --> Artifacts[Completed revision artifacts]
    DL -. optional future raster backend .-> Artifacts
    Build --> Events[Build events and diagnostics]
    Artifacts --> Service[Preview service]
    Events --> Service
    Service --> Web[Browser viewer]
    Service --> TUI[Terminal image viewer]
    Service -. later .-> Adapter[Rex block adapter]
    Service -. optional .-> Editor[Editor integration]
    Events --> Status[OSC 7501 adapter]
```

The separation is deliberate:

- The core layout/rendering pipeline has no dependency on Rex.
- The preview service owns access to build state and published artifacts.
- A frontend owns page navigation, scrolling, zoom, and presentation, rather than driving typesetting by sending screen commands.
- The Rex adapter translates between the preview service and whichever documented Rex block interface eventually exists.

### 7.1 Process and ownership alternatives

There are several possible process models. They must be assessed against existing TySE structure, not decided by this handoff.

| Model | Description | Trade-off |
| --- | --- | --- |
| Integrated watcher | A single TySE process watches source, compiles, and serves preview | Low friction; compiler lifecycle and HTTP service are coupled |
| Separate service/wrapper | Preview process invokes existing TySE CLI and observes its artifacts | Core stays untouched; may lack rich structured events and cancellation |
| Long-lived compiler service | Preview service talks to a reusable compilation worker | Potential incremental compilation and richer diagnostics; more lifecycle complexity |

A reasonable first exploration might favor a wrapper if the native CLI already produces PDFs reliably. That would establish the value of the workflow before adding a service API to the typesetting core. A tightly integrated service may make more sense if incremental compilation or a persistent document object is already available.

### 7.2 Proposed minimal service contract

HTTP with JSON metadata, binary artifact responses, and a one-way event stream such as Server-Sent Events (SSE) would fit the browser workflow. It also integrates naturally with Go's standard networking libraries. A WebSocket or local IPC protocol may be justified later; do not assume such complexity is necessary.

Possible capabilities (endpoint names and request schemas are provisional):

| Capability | Possible representation |
| --- | --- |
| Current state | `GET /document` or `GET /status` |
| Latest complete PDF | `GET /document.pdf` |
| Revision-specific PDF | `GET /revisions/{revision}/document.pdf` |
| Change notification | `GET /events` (SSE) |
| Warnings and errors | `GET /diagnostics` |
| Request rebuild | `POST /build`, only if the service exposes control |
| Render individual page | `GET /revisions/{revision}/pages/{page}.png`, optional |
| Source location mapping | Optional future method with explicit revision and coordinate system |
| Diagnostic overlays | Optional future method with explicit page and revision identity |

For a minimum viable preview, only the complete PDF, state, and a reliable update notification may be needed. Consider polling modification dates or content revisions as a baseline if it is simpler than SSE initially.

A browser viewer could use either the system's embedded PDF presentation or a dedicated viewer such as PDF.js, depending on how much control is required over page selection, scroll position, zoom, artifact reloads, and accessibility.

### 7.3 Revision and consistency semantics

Document preview must handle unsuccessful builds properly. The current build attempt and the last successfully published document are distinct.

Proposed invariants:

1. Build attempts receive identifiable IDs; published revisions identify completed artifacts.
2. A viewer never sees a partially written PDF or half-published set of page images.
3. If a build fails, the previous good document stays visible, clearly marked as stale, together with the latest diagnostics.
4. A superseded or cancelled build cannot overwrite a newer accepted revision.
5. Page requests refer to a particular revision; page numbering and dimensions are meaningful for that revision.
6. Reconnecting clients can discover the current state even if prior events were missed.
7. An artifact revision is published only after the relevant output (including selected print extensions) is complete.

One possible event format is:

```json
{
  "event": "document.updated",
  "build_id": "build-39",
  "revision": 37,
  "page_count": 148,
  "duration_ms": 840
}
```

A hypothetical status object could hold `active_build_id`, `state`, `last_good_revision`, and `last_attempt`. These fields and formats are not specifications: they are examples to discuss.

An optional `changed_pages` field might eventually let the viewer avoid transferring unchanged rendered pages. This requires a precise notion of page equality and careful handling of shifted pagination, added/deleted pages, and print transformations. A simple whole-PDF refresh should be considered first.

SSE reconnect behavior, event ordering, retention of revision artifacts, generation/deletion of thumbnails, and cache invalidation are later design questions. The service must not allow unbounded per-client resource consumption.

### 7.4 Source mapping and document inspection

Potential deeper extensions include:

- Clicking a page location to navigate the editor to the source;
- following a source position to its currently typeset page;
- showing frame rectangles, baseline grids, anchors, overflow, or footnote allocation;
- visualizing font substitutions or paint operations;
- querying the source or layout context of a rendered object.

These require more information than the final PDF alone necessarily contains. They may also require stable provenance, a coordinate transformation model, and precise treatment of fragmentation, transformations, and reordered print pages.

A sensible distinction is:

| Data plane | Source of information |
| --- | --- |
| Rendered page artifacts | Final PDF or display-list rendering |
| Source mapping | Provenance propagated through the compilation pipeline |
| Layout overlays | Dedicated diagnostic snapshots produced during layout/pagination |
| Paint inspection | Ordered print-ready operations |

Never infer that layout metadata is already exposed by `docrender`. Consider it only if the existing architecture supplies reliable information or the owner later agrees to a dedicated diagnostic interface.

## 8. Terminal graphics: a preview without a native Rex block

The Kitty Graphics Protocol is an existing terminal graphics protocol, originally introduced by Kitty. Its specification allows programs to transmit pixel data, associate image identities, place and delete images, and use PNG or raw formats.

The Rex changelog documents support for Kitty graphics in terminal blocks, including support for local files and rewriting file-based image transmissions into in-band data for remote clients. See [S2] and the normative protocol [S6].

An image-based viewer could thus be a normal terminal application, without a Rex-specific plugin.

### 8.1 Possible interaction model

A hypothetical command (not an existing TySE command):

```bash
tyse preview --terminal manual.html
```

The application would display a rendered page image and optionally a small status bar with page number, revision, and build state. Previous/next page, zoom, reload, and quit could be keyboard commands. A later design might use mouse input.

The conceptual data flow:

```text
Latest complete PDF (or display list)
              |
              v
Rasterize selected page at viewport-dependent scale
              |
              v
PNG / pixel data
              |
              v
Kitty Graphics Protocol
              |
              v
Terminal pane
```

The viewer would need normal terminal/TUI features too: terminal geometry, resize events, keyboard input, alternate-screen lifecycle where appropriate, and reliable cleanup on exit. Protocol capability detection and graceful fallback are necessary.

### 8.2 Rendering alternatives

**Option 1: Rasterize the generated PDF.** This is the least invasive starting point if TySE already has a working PDF backend. An existing PDF renderer can generate a page PNG; shelling out to a command-line utility may suffice for a controlled experiment. Select a dependency only after investigating performance, platform support, license/distribution implications, font handling, security, and availability.

**Option 2: Render the ordered display list directly through a raster backend.** This could become a valuable independent feature for thumbnails, visual regressions, and debugging, but it is a separate engineering project. Accurate handling of glyphs, fonts, clipping, compositing, images, strokes, coordinates, and paint order may be substantial work.

Do not confuse PDF generation with rasterization. A library that writes PDF does not necessarily render it into pixels.

### 8.3 Trade-offs and practical issues

- A terminal image is not equivalent to a native PDF viewer. Text selection, accessibility, links, search, precise scrolling, and high-quality zoom require additional work or remain unavailable.
- The server may rasterize at different resolutions for differently sized client panes. Check actual behavior with several connected clients.
- Monitor image size and bandwidth for remote sessions; render on demand and cap resolution/cache sizes.
- Investigate image IDs and replacement/deletion semantics. Avoid accumulating a new image for every document revision.
- Preserve the last good page during recompilation. An error state should show diagnostics without replacing the document with broken output.
- Verify ordinary terminal and multiplexer compatibility rather than assuming Kitty support everywhere.
- Prefer the protocol's documented transmission mechanisms; do not invent a Rex-specific image encoding.

The terminal preview is worth exploring if it is quick and useful in actual authoring. It should not delay the core typesetter or the independent browser-preview workflow.

## 9. Program Resume Protocol (OSC 7577)

Rex has also published a protocol allowing a program to report an argument vector that can re-create its session after a terminal restart. The terminal may choose to accept or reject the request. This is different from reconnecting to a running Rex server: resumption is relevant after the server or host itself has restarted.

For TySE, a long-lived file watcher could potentially register an invocation equivalent to:

```bash
tyse watch --project /path/to/tyse-manual
```

The implementation would require careful attention to the actual command, working directory, persistent configuration, and any necessary arguments. The protocol uses an authenticated report with a terminal-supplied token, a timestamp, PID, argument vector, and message authentication code. Rex applies a separate trust/opt-in policy to resumption.

Do not implement this from the abbreviated explanation. Consult the complete specification and session restore documentation [S7], [S8].

### 9.1 Important boundaries

- A resume command must be safe to run again and must not require arbitrary hidden state to be interpreted.
- Do not expose the resume token in logs, output, or subprocess environments; follow the detailed token-handling constraints.
- Make normal user quit distinct from shutdown/disconnection where the record must be retained, according to the specification.
- Any automatic restart must be opt-in and limited to appropriate commands.
- Distinguish viewer state (page, zoom) from watcher process state; neither necessarily requires persisting compiler internals.

This is optional polish rather than the primary reason to integrate TySE with Rex. A persisted project configuration and a normal restart command may be sufficient for the initial workflow.

## 10. The Rex Block SDK: long-term integration

In a demonstration published 21 December 2026, Hashimoto showed a filesystem browser and structured data viewer built using the first non-terminal Block SDK. These blocks did not depend on a PTY or a shell process in the ordinary sense. They registered dynamically and provided application-specific actions and methods.

The Rex Server 1.1.0-preview changelog describes third-party blocks running as external plugin processes, registered through `rex.plugin` in the Rex configuration, as well as an experimental mechanism for defining terminal-interface blocks entirely in Lua.

Hashimoto described the block protocol publicly as primarily JSON over HTTP with additional binary streams for certain data. SDKs in other languages and protocol documentation were planned. The demonstration explicitly described fully graphical custom block UIs as forthcoming. See [S2], [S9], [S10].

This is a very promising direction for TySE, but the distinction between **what exists now** and **what has been announced** is essential.

### 10.1 What we can already infer, and what we cannot

Documented CLI/control API functionality includes enumerating block creators/flavors and inspecting schemas, creating blocks with options, and calling block-specific methods. The control API documentation describes dynamic availability and plugin lifecycle information.

For example, the following commands belong to the documented CLI vocabulary:

```bash
rex block types
rex block list
rex block inspect --help
rex api list
rex api describe --help
```

The exact commands/flags and required context should be checked locally before use. They are for later read-only exploration, not a request to invoke them now.

A hypothetical TySE block flavor might someday be created as follows:

```bash
# Illustrative only: this TySE block does NOT exist.
rex block new org.tyse.preview '{"project":"./tyse-manual"}'
```

The flavor identifier and option schema are proposals. The fact that Rex has a block creation command does not mean TySE can currently register a graphical preview or embed a PDF.js webview.

In particular, we have not established:

- Whether the graphical SDK supplies a webview, native widget tree, drawing primitives, a remote framebuffer, a scene graph, or another UI model;
- how binary assets such as PDFs or PNGs are delivered, cached, and rendered;
- which graphical capabilities are supported on each client platform;
- event and message ordering, cancellation, input routing, resize, lifecycle, authentication, and reconnection details for third-party authors;
- which interfaces are stable and which are experimental;
- whether an official Go SDK exists by the time the local agent investigates.

These are precisely the questions worth examining once documentation becomes available. Do not reverse engineer an unfinished private wire protocol merely to bring an adapter to market early.

### 10.2 Potential application block responsibilities

A future block might provide a native preview pane with page navigation, zoom, build status, diagnostics, and possibly an inspection mode. It could also register callable actions that agents or Rex configuration could use.

Example conceptual method names:

| Purpose | Proposed semantic method |
| --- | --- |
| Choose document/project | `document.open` |
| Ask for recompilation | `document.rebuild` |
| Read build status | `document.status` |
| Select page | `page.select` |
| Obtain/select display artifact | `page.render` |
| Set zoom | `view.zoom` |
| Resolve source position | `source.locate` |
| Display layout diagnostics | `layout.inspect` |

These are **not Rex method names or a proposed final method schema**. The first design should avoid a separate document-control protocol if the independent preview API already supplies the desired semantics. A block adapter might simply map its documented actions to those capabilities.

Potential lifecycle questions:

- Does opening a block start a dedicated TySE process, attach to an existing watcher, or connect to a separately managed service?
- Does closing the block terminate the watcher, or does project-level compilation continue?
- Can multiple blocks attach to the same build service without recompiling separately?
- Are page navigation and zoom per client, per block, or shared between clients?
- What happens when the block plugin crashes, the build fails, the server restarts, or the network disconnects?
- Are block actions/bindings discoverable by a coding agent without screen scraping?

### 10.3 The role of Go

A standalone Go process appears to be compatible in principle with the external block model, because its announced protocol is language independent. The Go implementation should nevertheless wait for its exact published contract.

An unofficial Go SDK, `github.com/kazz187/rex-sdk-go`, exists according to its documentation [S11]. It primarily wraps the documented Rex CLI/control API, including native prompts/actions, workspace management, events, and program status. It should not be mistaken for an official SDK implementing the new external block protocol. Evaluate it as a reference or possible helper only after examining its maturity, current API coverage, license, and dependencies.

The user's preference is not to write substantial Lua code. Small declarative configuration or a narrow plugin-registration shim on the Rex side may be reasonable if a documented protocol requires it. This preference should not dictate TySE's internal scripting design or make a third-party SDK obligatory.

## 11. Workspace integration, automation, and the coding-agent workflow

Rex's control API can be useful independently of custom blocks. It allows commands and scripts to arrange workspaces and run processes in adjacent panes, wait for their completion, read terminal output, and react to events.

A possible manual-authoring workspace could consist of:

```text
+------------------------+------------------------+
| Source editor          | PDF / preview         |
| Markdown, HTML, CSS    | page, revision, zoom   |
|                        |                        |
+------------------------+------------------------+
| TySE watcher           | Coding agent          |
| build status and logs  | development & analysis |
+------------------------+------------------------+
```

This is a mock arrangement, not a feature already available in Rex. At first, the preview would be a separate browser window (or a terminal-based image viewer if one were later implemented); a graphical preview block is the long-term possibility.

For the TySE Manual, a productive workflow might be:

1. Edit the source with the author's preferred tools.
2. Run Hugo or another upstream generation step if necessary.
3. Let TySE compile the selected paginated edition.
4. Publish finished artifacts and notify the viewer.
5. On a build failure, see structured diagnostics alongside the last successful output.
6. If a typography bug is found, the coding agent can inspect the relevant source, locate the corresponding code, and propose changes.
7. Eventually, visual comparison and diagnostics can make the author and agent collaborate on actual typeset output, without relying solely on PDF text extraction or textual logs.

Rex's agent and CLI automation may already provide workspace orchestration. Avoid requiring TySE to know which editor or coding agent is in the workspace. Conversely, an agent must not use workspace automation as permission to edit files or invoke building tasks that the owner has not authorized.

An eventual integration could make the finished publication itself available for inspection by an agent. The question is whether this is best achieved by a Rex-specific block method, a TySE preview endpoint, an independently accessible build artifact, or a combination. Consider which representation preserves both visual rendering and relevant text/semantic information.

## 12. Portability, security, and operational constraints

The research should explicitly address the following concerns.

### 12.1 Portability and dependencies

- Preserve useful TySE CLI behavior without Rex installed.
- Use portable terminal standards where appropriate and isolate environment-specific behavior.
- Treat `REX_BLOCK`, `BROWSER`, executable discovery, or other detected context as convenience signals, not hard dependencies.
- Rex is a separate product from Ghostty. Do not equate Rex's API or plugin facilities with those of Ghostty/libghostty.
- Evaluate terminal graphics support with actual versions/capabilities rather than relying solely on `TERM`.
- Go is the preferred implementation language. Do not introduce a Node runtime, heavyweight GUI toolkit, new browser engine, or native graphics dependency without discussing the particular need and alternatives.
- Check licenses and redistribution constraints for PDF renderers, embedded viewers, graphics libraries, SDKs, and any shipped fonts. Avoid assuming that the license of one component covers another.
- A browser frontend may be acceptable even when a heavyweight application runtime is not: it can run in the user's existing browser.

### 12.2 Local service security

A preview server can expose unpublished documents and provide control over the build. Default to the smallest necessary access scope.

- Prefer loopback-only binding and Rex forwarding over broad network exposure.
- Decide separately whether read-only preview and control endpoints require authentication, and how they are isolated.
- Treat arbitrary browser requests and remote peers as untrusted. Consider origin checks, anti-CSRF measures for state changes, authentication, and directory/path containment as applicable to the selected transport.
- Do not expose unrestricted file access, command execution, environment variables, or secrets through a generic preview endpoint.
- Explicitly constrain project paths and never use user-supplied strings as shell command interpolation.
- Ensure access to private documents and source maps remains limited to intended users.
- Prefer revision URLs and proper MIME types instead of encoding entire binary documents as JSON/Base64 unnecessarily.

Rex's remote access, device policies, and server trust model are separate from TySE's authorization model. The user of a terminal server may already have the privileges of its account, but a preview HTTP endpoint is another boundary and must not silently broaden access.

### 12.3 Concurrency and resilience

Potential practical hazards include:

| Hazard | Question for the design |
| --- | --- |
| Editor emits several file changes while saving | How are changes debounced/coalesced? |
| Upstream Hugo or asset generation is in progress | When is the input snapshot coherent? |
| A build is slower than successive edits | Cancel, queue, serialize, or supersede? |
| A failed build occurs | Is the last valid PDF retained? |
| Viewer reloads during publication | Is the new revision atomically available? |
| Several clients request the same image | Can rasterization be deduplicated and cached? |
| Pagination shifts many subsequent pages | How can page identity and navigation remain sensible? |
| A plugin or client disconnects | Should the compiler continue running? |
| The server or machine restarts | What minimal state is sufficient to recreate the workflow? |
| Large documents and rapid image updates | What resource bounds prevent memory or bandwidth problems? |

These issues belong to the preview service and its process model, not to the graphical appearance of a Rex pane.

## 13. Research agenda for the local coding agent

This section deliberately specifies **questions and evidence to gather**, not implementation tasks.

### 13.1 Track 1: inventory the current TySE ecosystem

First determine the present state by inspecting available, local, relevant material with the owner's permission.

- What is the actual TySE repository layout, CLI, configuration format, and current build invocation?
- Is `docrender` already integrated? Can it produce a PDF from the desired input example today?
- Do layout and rendering APIs expose build phases, structured diagnostics, page dimensions, source provenance, or ready-to-render display lists?
- Is there a file watcher, incremental compilation facility, or existing preview code?
- Are prior architecture notes available for the print-ready API, Hugo integration, and native PDF preview? Do they still reflect the code?
- Can the TySE Manual repository serve as a small and representative input corpus?
- Is the integration repository expected to depend on a public CLI, import Go packages, or remain a purely exploratory documentation repository for now?
- What local and remote hosts does the owner actually use for this workflow?

Distinguish confirmed code behavior from design intent in the resulting inventory.

### 13.2 Track 2: revalidate Rex's ecosystem and maturity

Rex development is fast-moving. The December snapshot should be treated as starting evidence.

- Identify the stable and preview versions available at the time of research, without installing them unprompted.
- Read the official CLI, server API, configuration, event, and plugin documentation.
- Check which functionality belongs to the stable channel versus previews, and whether platform support differs.
- Determine whether an official Block SDK, protocol schema, example repository, or Go binding has since been released.
- Check the advertised UI models, particularly the status of graphical blocks and whether native PDF/vector/web rendering is planned or supported.
- Examine documented example plugins and the first non-terminal block demo for the supported interaction/lifecycle model.
- Check whether existing Rex file viewers handle PDFs natively, whether they reload changed files, and whether they support remote files. The December changelog lists text, data, and pictures; it does not establish a native live PDF viewer.
- Determine actual behavior of port forwarding, discovery, file opening, multiple clients, disconnect/reconnect, and forwarded-service lifetime.

Prefer primary specifications and official examples. Record observed version information and distinguish supported interfaces from experimental ones. Avoid treating claims about internals from interviews or social media as normative wire protocol contracts.

### 13.3 Track 3: identify the least invasive integration boundary

Explore these alternatives before selecting one:

1. A shell wrapper around the current TySE CLI;
2. a separate thin Go integration executable;
3. a reusable preview/observer package imported by the typesetter;
4. a separate long-running TySE service;
5. a future external Rex block connecting to one of the above.

Questions to the owner should focus on what makes the development/authoring workflow better, rather than how elaborate the integration can become. How much friction is added by dependencies, extra processes, and configuration? Is a whole-PDF preview with fast reloading enough? Is in-pane content essential, or simply attractive?

### 13.4 Track 4: define what success would look like

Possible success criteria, to agree before any experiments:

- A remotely run TySE command can show its generated document on the local Mac with little or no manual file transfer.
- A file change produces a new valid PDF view with a short, measurable delay.
- On unsuccessful typesetting, an understandable diagnostic is shown and the last valid document is preserved.
- The terminal/agent can distinguish busy, successful, failed, and waiting states without parsing natural-language logs.
- The viewer preserves useful navigation state across ordinary document reloads, or clearly documents the limits of the chosen frontend.
- A disconnected local client can reconnect to a persistent build session.
- The basic design remains useful in an ordinary terminal and browser.
- No changes to the layout/paint pipeline are required merely to accommodate Rex.
- A future block can attach to the same preview service without duplicating core logic.

An integration that satisfies only some of these may still be worthwhile. The owner should set priorities.

## 14. Candidate experiments — after explicit authorization only

The following are proposed experiments for a future discussion. No code, fixtures, installations, service launches, or benchmark runs are requested in this handoff.

| Experiment | Question it would answer | Minimal evidence |
| --- | --- | --- |
| E1. Client-side file open | Can a generated remote PDF be opened on the Mac? | Document successfully opens; note whether it is a downloaded snapshot |
| E2. Forwarded browser preview | Does a local-only web viewer on the typesetting host remain usable through Rex? | Client sees an updated revision after a build; note forward lifetime and reconnect behavior |
| E3. Status reporting | Does OSC 7501 provide actionable state outside the active pane? | Observe transitions for a success, error, and watcher idle state; redirected logs/PDF remain clean |
| E4. Whole-PDF reload | Can an existing viewer preserve page/zoom? | Measure update latency and behavior for page count changes and failed revisions |
| E5. Terminal graphics | Are rasterized pages legible and fast enough inside a Rex pane? | Compare navigation, resizing, image replacement, local/remote data volume |
| E6. Native custom terminal block | Is the public plugin API mature enough to register a minimal application block? | Only after official authoring docs are available; demonstrate lifecycle and method discovery with a trivial fixture |
| E7. Graphical block | Can the documented graphical UI model support a usable PDF/page viewer? | Establish supported drawing/asset model, navigation, zoom, lifecycle, and transport |
| E8. Session restoration | Is automatic recovery of a watch process worthwhile? | Opt-in safe restart and correct user-quit behavior, following OSC 7577 rules |

A proposed method for comparing these options is to record, for each authorized experiment:

- Exact versions and relevant environment (server/client/OS);
- the command or documented interface used;
- expected versus observed behavior;
- latency, memory, or bandwidth only where actually measured;
- limitations or unsupported operations;
- dependencies and setup effort;
- relevance to TySE's manual-authoring workflow.

It is better to have a conclusive small experiment than a large premature integration implementation.

### 14.1 Prioritization hypothesis

| Feature | Value hypothesis | Preliminary effort hypothesis |
| --- | --- | --- |
| OSC 7501 | High, portable | Low |
| `rex open` wrapper | High for remote workflows | Low |
| Basic watcher + full-PDF browser refresh | Very high | Low to moderate if a compiling CLI already exists |
| Terminal raster preview | Medium to high | Moderate, dependent on renderer and terminal support |
| OSC 7577 | Medium | Low to moderate, but security-sensitive |
| External terminal-style block | Potentially high | Unknown until plugin protocol is documented |
| Native graphical block | Potentially very high | Unknown pending actual UI model |
| Rich source/layout inspection | High for typesetting development | Potentially substantial; depends on provenance and diagnostics |
| Direct display-list raster backend | Broad utility | Potentially substantial; beyond shell integration alone |

These are qualitative estimates, intentionally not delivery commitments. A prior conversation suggested hours for basic status/open integration and days for simple preview experiments, assuming a functioning typesetter. These guesses must be revised after inspecting the real Go interfaces and local environment.

### 14.2 Recommended decision gates

**Gate A — feasibility review:** Agree on the most valuable first use case and establish what TySE/Rex already support. Decide whether the initial approach should be just external orchestration or require a small TySE API.

**Gate B — authorize a minimal experiment:** Choose one narrowly scoped, disposable experiment with explicit success/failure criteria. Only then authorize creating files or running a service.

**Gate C — API decision:** Decide whether an independent preview API is justified, based on the experiment rather than a speculative interface design. Document revision and error semantics before making the API public.

**Gate D — optional deeper integration:** Reconsider a terminal image viewer, session restoration, or a first-class Rex plugin once the preceding questions are resolved.

Any later implementation plan should be agreed separately.

## 15. Candidate repository remit

The repository name `tyse-shell-integr` usefully leaves room for more than Rex. It may become a home for integration research, portable terminal adapters, example workflows, and eventually a Rex-specific frontend.

For now, the only required contents are whatever the owner explicitly chooses to place in the new repository. This handoff is a standalone seed document, not a prescribed `README.md`, `AGENTS.md`, or module layout.

A later possible organization could distinguish:

- research findings and protocol notes;
- architecture decision records;
- a portable CLI/terminal adapter;
- a preview service or service client, if warranted;
- a Rex-specific plugin adapter, if warranted;
- controlled experiment fixtures and compatibility tests;
- sample authoring workflows.

Do not create a directory structure merely because these categories are named. The relationship of any future code to the main TySE and `docrender` repositories remains to be determined. Public interfaces should be deliberately small, and a cross-repository change should be discussed with the owner before it is attempted.

## 16. Questions for the initial discussion

The following questions would be a useful opening conversation with the owner. The suggested options are not decisions.

1. What is the first concrete user journey to optimize: opening a generated PDF, watching the manual live, or inspecting typeset output inside a persistent workspace?
2. Which current TySE entry point should act as the integration boundary? Is a wrapper around a CLI acceptable during exploration?
3. Is the in-terminal image viewer intrinsically desirable, or only a bridge to future graphical custom blocks?
4. Is a separate browser/Skim/Preview window a satisfactory first deliverable even in a Rex session?
5. Does the user intend to run typesetting predominantly on a Mac, on a remote Linux host, on a Windows machine, or across multiple platforms?
6. Should the repository eventually contain reusable integrations for other terminal environments as well?
7. How important are rich source navigation, layout inspection, diagnostic overlays, and agent-accessible document metadata relative to a simple live PDF?
8. Should the integration reuse the main TySE CLI build commands, or should the typesetter eventually offer a dedicated watch/service mode?
9. Are the owner and coding agent comfortable experimenting with the Rex preview channel, or should all near-term work use stable documented features?
10. What compatibility and maintenance burden is acceptable for an early-stage dependency with a still-evolving protocol?

The local coding agent should not demand answers to every question before beginning research. It should use the current code and verified documentation to narrow the discussion to the few decisions that materially affect the next step.

## 17. Working conclusions

The initial research supports a positive but cautious assessment.

1. Rex is a natural potential frontend for a CLI-driven typesetting system. Its persistent sessions, remote connections, programmable workspace, and custom blocks are unusually relevant to TySE.
2. Much of the useful integration is already achievable without relying on experimental block interfaces: status signals, remote document opening, and forwarded browser preview.
3. Kitty graphics provides a viable alternative for image-based previews inside ordinary terminal blocks, with significant usability trade-offs relative to native PDF viewing.
4. The eventual graphical Block SDK may allow a proper application pane, but its exact API and UI capabilities were not established in the initial research. Monitor rather than speculate.
5. The most valuable architectural investment would be a small, Rex-independent document preview/inspection boundary with clear artifact and build-revision semantics.
6. Generic terminal protocols, a browser viewer, and Rex-specific adapters can coexist. None should require introducing Rex into the core typesetting or rendering pipelines.
7. A real user workflow using the TySE Manual is an excellent future validation target.

The owner has not approved any specific functionality, protocol design, file layout, or implementation. The next step is a technical conversation grounded in the local repository and updated primary evidence, not immediate construction.

## 18. References and research provenance

The following sources formed the basis of the initial research. These are normal URLs so the handoff can be used without access to the original ChatGPT conversation. Rex is changing quickly; the receiving agent should verify the current versions and, for implementation later, use the relevant normative specifications rather than this summary.

### Official Rex documentation and demonstrations

- **[S1] What's Rex:** <https://www.superlogical.com/rex/docs/what-is-rex> — architecture, terms, clients, and session model.
- **[S2] Rex server changelog:** <https://www.superlogical.com/rex/changelog?platform=server> — 1.1.0 preview block plugins, external processes, Lua blocks, built-in file viewer, and older Kitty graphics support.
- **[S3] Rex availability announcement:** <https://www.superlogical.com/updates/rex-available-to-everyone> — high-level product and automation goals.
- **[S4] Program Status Protocol (OSC 7501):** <https://www.superlogical.com/rex/docs/build/program-status> — normative syntax, state/record lifetimes, feature detection, limits and security.
- **[S5] Rex CLI reference:** <https://www.superlogical.com/rex/docs/reference/cli> — `rex open`, block commands, server control and other commands.
- **[S6] Kitty Graphics Protocol:** <https://sw.kovidgoyal.net/kitty/graphics-protocol/> — normative image transmission, placement, detection, and cleanup protocol.
- **[S7] Program Resume Protocol (OSC 7577):** <https://www.superlogical.com/rex/docs/build/program-resume> — authenticated restart request protocol.
- **[S8] Session Restore:** <https://www.superlogical.com/rex/docs/features/session-restore> — distinction between client reconnect, server restoration, and process restoration.
- **[S9] Mitchell Hashimoto, "Rex: The First Non-Terminal Blocks", 21 December 2026:** <https://www.youtube.com/watch?v=0alUVbKHQbw> — filesystem and data-viewer demo; graphical block UI described as forthcoming.
- **[S10] Hashimoto's description of the block protocol, 21 December 2026 (public-post mirror):** <https://www.teapawt.org/mitchellh/status/2135168292612616656> — HTTP/JSON and binary streams, language-independent plugins, planned SDKs. Informative, not a normative specification.
- **[S11] Unofficial Go SDK:** <https://github.com/kazz187/rex-sdk-go> and <https://pkg.go.dev/github.com/kazz187/rex-sdk-go> — wrapper around documented Rex CLI/control interfaces, not proof of support for the experimental external block protocol.
- **[S12] Server API:** <https://www.superlogical.com/rex/docs/automate/server-api> and <https://www.superlogical.com/rex/docs/reference/api> — control API methods, block discovery and schemas.
- **[S13] Lua automation:** <https://www.superlogical.com/rex/docs/automate/lua-scripts> and <https://www.superlogical.com/rex/docs/reference/lua> — configuration and script-side interaction with Rex.
- **[S14] Remote access:** <https://www.superlogical.com/rex/docs/linux/remote-access> — remote connections, authentication and operational considerations.
- **[S15] Full changelog:** <https://www.superlogical.com/rex/changelog> — cross-platform client updates, preview support and terminal graphics fixes.

### Related TySE context

The owner may have previous Markdown design documents, notably discussions of Hugo integration, PDF live preview, the print-ready extension API, page-template constraints, font handling, and Starlark extensibility. These should be consulted if they are available in the local workspace. The handoff does not assume access to them or assert that their contents describe the current implementation.

### Verification note

This handoff consolidates earlier TySE architectural discussions and public Rex research, plus a review of the official protocol references and changelog at the time of writing. No local Rex instance, code checkout of TySE, plugin SDK, supported renderer, or completed integration was executed or audited for this document. Commands and data shapes marked hypothetical are explanatory sketches, Mermaid diagrams are conceptual, and estimates are explicitly provisional. No external repository was created or modified.

**End of research handoff.**
