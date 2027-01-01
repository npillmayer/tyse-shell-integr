I think we should **pause D3 and investigate Rex-native delegation first**. I have found something rather promising that we overlooked in our earlier investigations.

Rex already has a mechanism for directing a structured request to a particular connected client and receiving a structured answer. It is remarkably close to what you are describing.

I checked both the current documentation and the actual API exposed by your running Rex server.

| Component | Version |
|---|---|
| Installed Rex server | 1.0.1 |
| Server API revision | 31 |
| Latest documented preview | 1.1.0 Preview 5 |

The distinction matters because some of the most interesting extensibility features are currently experimental.

## 1. Rex already has several communication mechanisms

I find it helpful to distinguish five mechanisms which are somewhat scattered throughout the documentation.

| Mechanism | Communication model | Potential use for TySE |
|---|---|---|
| **Events** | Publish and subscribe to existing Rex events | Observe tool activity and completion |
| **Actions** | Invoke a named Lua function with arguments and a result | Delegate decisions and invoke workflows |
| **Client actions** | Address a particular connected client and await its reply | Delegate to a running supervisor |
| **Block methods** | Invoke a method on a particular Rex block | Communicate with a dedicated tool block |
| **Process execution** | Start a process from Lua and exchange data through its streams | Orchestrate conventional CLI applications |

The third and fourth mechanisms deserve considerably more attention than we have given them so far.

## 2. Client actions — a potential answer to your question

Your running Rex server exposes the following methods. I retrieved their actual schemas using `rex api describe`.

| Rex API method | Purpose |
|---|---|
| `client.keymap` | Declare, among other things, the actions a client provides |
| `client.list` | Discover connected clients |
| `client.inspect` | Discover the actions offered by a client |
| `client.perform` | Request that a particular client perform an action |
| `client.reply` | Return the result of a request |

These are documented in the [Rex Server API reference](https://www.superlogical.com/rex/docs/reference/api).

The interesting detail is that a Rex **client** is a program connected to the Rex server. The term encompasses more than the graphical Rex application on your Mac.

Even the Rex CLI is a client.

### Applying this to our toolchain

Suppose the Hugo adapter establishes a persistent client connection to Rex and advertises an action called `tyse.font.select`.

The following arrangement becomes conceivable:

```text
                    Rex Server
          ┌─────────────────────────────┐
          │                             │
          │   Client and action         │
          │   registry                  │
          │                             │
          │   tyse-hugo                 │
          │     ├─ tyse.font.select     │
          │     └─ tyse.font.approve    │
          │                             │
          └───────▲─────────────▲───────┘
                  │             │
          register│             │invoke
             reply│             │result
                  ▼             ▼
          ┌─────────────┐  ┌─────────────┐
          │  tyse-hugo  │  │  fontfind   │
          │             │  │             │
          │  Go adapter │─▶│  Go tool    │
          └─────────────┘  └─────────────┘
                    launch
```

The sequence would be:

1. `tyse-hugo` connects to Rex.
2. It advertises its supported actions.
3. It starts `fontfind`, passing its Rex client ID.
4. `fontfind` encounters an ambiguous font selection.
5. `fontfind` asks Rex to invoke the adapter's selection action.
6. Rex delivers a `client_perform_requested` event to the adapter.
7. The adapter evaluates project policy and replies using `client.reply`.
8. Rex returns that answer to `fontfind`.

Rex handles the routing and request correlation.

### What the invocation could look like

The following is an illustrative request using the documented `client.perform` schema.

```json
{
  "client_id": "client:<hugo-adapter-id>",
  "action": "tyse.font.select",
  "args": {
    "key": "font.body",
    "subject": "book",
    "options": [
      {
        "id": "face-1",
        "label": "Example Serif",
        "source": "System"
      },
      {
        "id": "face-2",
        "label": "Example Serif",
        "source": "Project"
      }
    ]
  }
}
```

The invocation could be issued through:

```sh
rex api call client.perform -
```

The supervising client could answer with a result such as:

```json
{
  "call_id": "17",
  "result": {
    "outcome": "answered",
    "selected": "face-2"
  }
}
```

Rex would correlate the request and response.

This would eliminate much of the machinery we proposed for D3.

### There is one significant unresolved question

**How easily can an application become a Rex client that receives and answers these requests?**

The server API clearly describes the mechanism. It also specifies that the reply must be sent through the connection that received the request.

Consequently, a sequence of independent `rex api call` processes is insufficient for the receiving side.

We need to establish whether a persistent Lua script can assume this role, or whether the Hugo adapter would have to implement a persistent Rex control client.

I have found no documented, high-level Lua function specifically for registering such a receiver. The relevant lower-level methods exist, and Lua can invoke arbitrary server methods through `rex.call`. Whether the Lua event dispatcher delivers these particular directed requests remains to be demonstrated.

This is an excellent candidate for our next experiment.

### Limitations of client actions

Your installed server's API schema also reveals some constraints.

| Property | Behaviour |
|---|---|
| Default response timeout | 10 seconds |
| Maximum response timeout | 30 seconds |
| Waiting requests per client | Up to 16 |
| Execution order | Sequential per recipient |
| Recipient disconnects | Explicit failure |
| Request times out | Recipient may still perform the action later |

These semantics are documented under `client.perform` in the [Server API](https://www.superlogical.com/rex/docs/reference/api).

This looks attractive for project policy decisions and short computations. The timeout makes it less suitable for lengthy human interactions.

## 3. Lua actions — perhaps an even simpler solution

There is another possibility that might allow us to dispense with the registration mechanism altogether for many use cases.

We could implement a small collection of TySE-specific actions in Rex's Lua configuration.

For example:

```text
tyse_select_font
tyse_approve_download
tyse_select_revision
tyse_open_proof
tyse_prepare_publication
```

These are hypothetical names for our own actions.

Every participating tool could invoke them through Rex.

```text
                    Rex Server
         ┌───────────────────────────────┐
         │                               │
         │       TySE Lua actions        │
         │                               │
         │   ┌───────────────────────┐   │
         │   │ tyse_select_font      │   │
         │   │ tyse_approve_download │   │
         │   │ tyse_open_proof       │   │
         │   └───────────────────────┘   │
         │                               │
         └────▲──────────▲──────────▲────┘
              │          │          │
         ┌────┴───┐ ┌────┴───┐ ┌────┴───┐
         │  Hugo  │ │fontfind│ │  TySE  │
         │adapter │ │        │ │        │
         └────────┘ └────────┘ └────────┘
```

Rex supports typed action arguments, JSON Schema, structured return values and command execution within an action. See [Custom Actions](https://www.superlogical.com/rex/docs/customize/actions).

### An illustrative Lua action

A simplified action might have the following shape.

```lua
rex.action{
    name = "tyse_select_font",
    title = "Choose a typeface",

    args = {
        project = "string",
        options = "array",
    },

    run = function(ctx, args)
        -- Consult project preferences first.
        -- Present a picker if a decision is required.
        -- Return the selected resource ID.
    end,
}
```

From a conventional shell application, the invocation would be straightforward.

```sh
rex do tyse_select_font --args - --json
```

The application supplies JSON on stdin and receives the action result through stdout.

The Lua action could:

- Consult a project's persisted preferences.
- Invoke a Go command to evaluate project policy.
- Present a native Rex picker.
- Return a selected ID.
- Explicitly defer the decision.

Rex already supplies the native picker through [`rex.ui.pick`](https://www.superlogical.com/rex/docs/customize/custom-ui). Interestingly, its model of uniquely identified options with titles and supplementary descriptions corresponds very closely to our D1 selection model.

The architectural difference is that policy would be accessible through the Lua action or a separately invoked Go command. Access to the private in-memory state of an already running Hugo adapter would require an additional connection.

That distinction may become an important design criterion for us.

## 4. Can Rex be used as a message bus?

Partially.

Rex provides a fairly sophisticated event subscription mechanism.

A Go application can consume a stream of JSON events:

```sh
rex events -s SESSION --json
```

A Lua script can subscribe to particular events:

```lua
rex.on("terminal.program_status_changed", function(ctx, ev)
    -- React to a change in program status.
end)
```

Relevant events include:

| Event | Potential use |
|---|---|
| `terminal.program_status_changed` | Typesetting progress or waiting for input |
| `terminal.program_status_removed` | Retire a completed operation |
| `terminal.child_exited` | React to completion of a terminal's direct child |
| `terminal.process_changed` | Observe changes to the foreground process |
| `terminal.ports_changed` | Discover a running preview service |
| `block_created` | Discover a newly opened tool |
| `block_closed` | Clean up associated state |

See [Rex events](https://www.superlogical.com/rex/docs/reference/events) and [Lua event handling](https://www.superlogical.com/rex/docs/automate/lua-events).

### Can `fontfind` publish an arbitrary application event?

Ideally, we might like to write something conceptually equivalent to:

```lua
rex.emit("tyse.font.candidates", candidates)
```

And have another application subscribe:

```lua
rex.on("tyse.font.candidates", handler)
```

I have found **no documented general-purpose event publication facility of this kind for ordinary shell applications** in the current stable release.

The existing `block.event` method initially looked promising. However, the actual server schema restricts client-generated events to keyboard, paste, mouse, wheel and focus input.

Similarly, the [OSC 7501 Program Status Protocol](https://www.superlogical.com/rex/docs/build/program-status) offers an excellent mechanism for reporting activity. Its message field is explicitly intended for human-readable status, and the protocol supplies no application-level reply channel.

We should therefore distinguish two useful facilities:

- Rex events for observing changes in the working environment.
- Rex actions for requesting decisions and obtaining structured results.

## 5. Lua as the orchestrator of the entire toolchain

There is a third architectural possibility that I would particularly like to explore with you.

We have so far assumed that the hierarchy of application processes also determines the hierarchy of orchestration.

```text
tyse-hugo
    │
    ├── fontfind
    ├── hugo
    ├── tyse
    └── preview
```

We could instead place some of this orchestration in a Rex Lua extension.

```text
                 Rex Lua workflow
                        │
       ┌────────┬───────┼────────┬─────────┐
       ▼        ▼       ▼        ▼         ▼
   tyse-hugo  fontfind  Hugo    TySE     Preview
```

The participating applications would provide composable operations with structured input and output.

Rex Lua provides substantial support for managing them.

| Lua facility | Capability |
|---|---|
| `rex.exec` | Execute a command and capture its result |
| `rex.exec.start` | Start a command asynchronously |
| `h:write()` | Write to a running process's stdin |
| `h:wait()` | Obtain completion and exit information |
| `h:kill()` | Signal a process |
| `rex.json.encode` | Serialize structured data |
| `rex.json.decode` | Decode structured results |
| `rex.invoke` | Invoke another action |
| `rex.on` | Subscribe to events in a standalone script |
| `rex.wait` | Wait for a particular event |
| `rex.after` | Schedule work |

These are described in the [Lua API reference](https://www.superlogical.com/rex/docs/reference/lua) and [Lua scripting guide](https://www.superlogical.com/rex/docs/automate/lua-scripts).

`rex.exec.start` is especially interesting because it supports callbacks for stdout and stderr, together with a writable stdin.

This means we could even reuse parts of D2 to communicate directly with a Lua supervisor, using an explicit protocol mode over ordinary streams.

### An even simpler orchestration model

Suppose `fontfind` could return a set of candidates as an ordinary JSON result.

A Rex workflow could perform these steps:

1. Ask `fontfind` to enumerate candidates.
2. Ask the Hugo adapter to evaluate project preferences.
3. If necessary, invoke a configured font-selection action directly through `rex do`.
4. Ask `fontfind` to prepare the selected resource.
5. Continue publication preparation.

No process needs to remain suspended during the selection.

The tools would need stable candidate identities and appropriate revalidation when resuming work. That could be a very reasonable interface for font discovery, where a search may already constitute a useful operation in its own right.

It is worth investigating how many decisions in our typesetting pipeline actually require a live, suspended Go process.

### Some limits of Lua orchestration

There are also restrictions that deserve experiments of their own.

- Configuration actions normally have a 30-second execution budget.
- Standalone Lua scripts support event handlers and longer-lived orchestration.
- Native prompts have execution-context restrictions. In particular, the current [Custom UI documentation](https://www.superlogical.com/rex/docs/customize/custom-ui) excludes prompts nested through `rex.invoke` and prompts inside event handlers.
- A native prompt can appear on multiple eligible connected Rex applications. The first answer or cancellation wins.
- Commands launched by Lua execute on the machine hosting the relevant Lua execution environment.

I would correct one point in our earlier design discussion here. We should verify the route from a standalone Lua script to an interactive configured action before assuming that `rex.invoke` can transparently present a picker. The current documentation explicitly identifies this restriction.

## 6. The particularly interesting development — Rex block plugins

The upcoming Rex 1.1 series makes this discussion even more relevant.

The [Rex server changelog](https://www.superlogical.com/rex/changelog?platform=server) describes two developments introduced in December 2026.

- **1.1.0 Preview 1** introduced external block plugins running in separate processes.
- **1.1.0 Preview 2** introduced experimental custom blocks implemented entirely in Lua through `rex.block_type` and `rex.tui`.

Subsequent previews have added state persistence, filesystem access, timers and improvements to block methods and actions.

Rex blocks already have the concept of discoverable methods, supported actions and emitted events.

This suggests a potentially very interesting experiment.

### A TySE project block

Imagine a dedicated Rex block representing a typesetting project.

It might expose methods such as:

```text
project.current_revision
project.font_preferences
project.select_font
project.publication_status
project.open_proof
```

Other applications could address the block using its ID and invoke its methods through Rex's existing `block.method` mechanism.

```text
                  Rex server
    ┌─────────────────────────────────────┐
    │                                     │
    │      TySE project block             │
    │      ┌──────────────────────┐       │
    │      │ Project state        │       │
    │      │ Policies             │       │
    │      │ Available methods    │       │
    │      │ User interaction     │       │
    │      └──────────────────────┘       │
    │            ▲          ▲             │
    └────────────┼──────────┼─────────────┘
                 │          │
            fontfind    tyse-hugo
```

Such a block could potentially be the recipient you have in mind.

It could also exist independently of individual typesetting invocations.

I would treat this as a research hypothesis. The plugin API is experimental, and I have yet to establish whether its current implementation supports all the required method, event and interaction semantics. Your installed 1.0.1 server predates these facilities.

## 7. Comparing our architectural alternatives

We now have several plausible arrangements.

| Approach | Orchestrator | Communication facility | Additional work |
|---|---|---|---|
| Original D3 | Go parent process | Inherited OS pipes | Go subprocess adapter |
| Rex client delegation | Go adapter registered as client | `client.perform` and `client.reply` | Persistent Rex client integration |
| Rex action delegation | Configured Lua actions | `rex do` | Lua action library and thin Go adapter |
| Rex Lua orchestration | Standalone Lua workflow | `rex.exec`, structured CLI results | Composable tool operations |
| Rex project block | Custom Rex block | Block methods and events | Experimental block plugin |
| Hybrid | Go supervisor and Rex | D2 transport plus Rex actions | Selected parts of both approaches |

I wouldn't yet commit to any one of these.

The question of whether an interaction must reach an **already running application with private state** is particularly useful in distinguishing the alternatives.

## 8. What does this mean for D1 and D2?

I think D1 has become even more valuable.

Its abstraction is sufficiently general that we can investigate several different communication arrangements without changing the typesetting tools' decision-making code.

For instance, we might eventually have implementations resembling:

```go
var ui tool.Interactor
```

Supplied by any of:

```go
ui = projectPolicy

ui = stream.NewPeer(conn, nil, stream.PlainJSON)

ui = rex.NewActionInteractor("tyse_select_font")

ui = rex.NewClientInteractor(supervisorID)

ui = rex.NewBlockInteractor(projectBlockID)
```

The last three are hypothetical API sketches.

The application would still call:

```go
face, err := tool.Choose(ctx, ui, prompt, candidates, describe)
```

D2 has also established a useful independent baseline. We know what it takes to implement communication ourselves, and we have a working reference against which to compare Rex's capabilities.

I would keep both packages exactly as they are for the moment.

## 9. A revised experimental programme

I propose inserting a short **Rex exploration series** before proceeding with D3.

### R1 — Rex as an interaction provider

Define one experimental Lua action that accepts the D1 selection vocabulary and returns a selected ID through `rex do`.

Use our existing fictional font fixture.

**Questions to answer**

- Can Go invoke a registered action reliably?
- Can the action present a native picker?
- Can we transmit the complete list of options through JSON?
- Are cancellation, dismissal and unavailability distinguishable?
- Does the tool retain its original local Go resource?

This is likely the lowest-cost experiment.

### R2 — Rex as a directed message broker

This is the experiment most directly addressing your question.

Try to establish a persistent recipient with a custom client action, initially using a standalone Lua script if possible.

Have a second participant invoke `client.perform`.

**Questions to answer**

- Can a Lua script advertise its own client actions?
- Can it receive `client_perform_requested` events?
- Can it issue `client.reply` on the same connection?
- Can another process discover and address it?
- What happens when the recipient is busy, disconnected or restarted?
- Would implementing the receiver in Go require substantial additional infrastructure?

The first three questions are currently unresolved. I would investigate these before writing a Rex-specific Go client.

### R3 — Rex as a workflow orchestrator

Implement a small Lua workflow using disposable commands representing the Hugo adapter and font finder.

Compare two models:

- Commands exchange complete JSON results through Lua.
- A command remains running and conducts a dialogue through `rex.exec.start`.

Determine how much protocol and lifecycle management Lua actually needs.

### R4 — Rex as a persistent project environment

Investigate the 1.1 preview block plugin API in an isolated environment.

Establish whether a custom Lua block can:

- Expose application-specific callable methods.
- Maintain project-specific state.
- Emit application-specific events.
- Receive calls from ordinary CLI programs.
- Coordinate interaction with other blocks.

This experiment may have the greatest long-term architectural significance.

## 10. My recommendation

I would reorder our experiments as follows.

| Experiment | Priority |
|---|---|
| D1 — Local interaction | Completed |
| D2 — Stream delegation | Completed |
| **R1 — Rex action as interactor** | Next |
| **R2 — Directed Rex client communication** | Next |
| **R3 — Lua orchestration** | Next |
| R4 — Custom project block | Investigate preview capabilities |
| D3 — Inherited process communication | Reassess after R1–R3 |
| D4–D8 | Revise according to findings |

I share your concern about inadvertently building a distributed application framework within TySE when Rex may already supply much of the required infrastructure.

The most promising discovery is that **Rex already possesses directed request-and-reply semantics through its client API**, alongside its event system and Lua execution facilities. That changes my earlier assessment of how urgently we should pursue D3.

What remains uncertain is the cost of making our own applications first-class participants in that mechanism. That is precisely what our next experiments should establish.

No implementation, Rex configuration changes or workspace modifications have been made. The findings above are based on the documentation and read-only inspection of your running Rex server.

