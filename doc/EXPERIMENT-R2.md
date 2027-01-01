I would make R2 considerably smaller than we originally envisaged. R1 has already clarified the communication requirements on the `fontfind` side. **The interesting unknown is whether a running Lua script can become an independently addressable participant in Rex.**

I have revisited our [orchestration notes](/Users/npi/prg/go/tyse-shell-integr/doc/REX-ORCHESTR.md), the current Rex documentation and the API descriptions exposed by your installed Rex 1.0.1 server (API revision 31).

There is one particularly useful detail that simplifies the experiment.

## 1. What distinguishes R2 from R1?

| Property | R1 | R2 |
|---|---|---|
| Recipient | Configured Lua action | Running Lua script |
| Address | Action name | Client ID and action name |
| Lifetime | Individual invocation | Independent of the caller |
| Private state between requests | Unnecessary | Desirable |
| Request mechanism | `rex do` | `client.perform` |
| Response mechanism | Lua return value | `client.reply` |
| Registration | Server configuration | Potentially dynamic |

Consider a Lua script representing a running Hugo adapter. It could already know which project it is preparing, which fonts it has previously selected and which decisions it is prepared to make.

We would like `fontfind` to consult **that particular running instance**.

```text
   fontfind                Rex Server              Lua script
                                             ┌─────────────────┐
                                             │ Project state   │
                                             │ Preferences     │
                                             │ Previous choices│
                                             └────────┬────────┘
         │                      │                     │
         │  client.perform      │                     │
         │─────────────────────▶│                     │
         │                      │  directed request   │
         │                      │────────────────────▶│
         │                      │                     │
         │                      │    client.reply     │
         │                      │◀────────────────────│
         │      result          │                     │
         │◀─────────────────────│                     │
         │                      │                     │
```

The Lua script would remain alive after answering.

## 2. What we now know about the Rex interfaces

The following capabilities are documented and consistent with the installed server's API.

| Interface | Capability |
|---|---|
| `rex.on` | Register event handlers in a long-running Lua script |
| `rex.call` | Invoke arbitrary server API methods from Lua |
| `client.set_label` | Give the current client a recognizable label |
| `client.list` | Discover connected clients, including CLI clients |
| `client.inspect` | Inspect a client's advertised actions |
| `client.keymap` | Advertise actions implemented by a client |
| `client.perform` | Send a directed request and await its result |
| `client.reply` | Answer a directed request |

See the [Rex Lua API](https://www.superlogical.com/rex/docs/reference/lua), [Lua Events](https://www.superlogical.com/rex/docs/automate/lua-events) and [Server API](https://www.superlogical.com/rex/docs/reference/api).

### A useful discovery

The server documentation for `client.perform` specifies two different behaviours.

- If a client has advertised actions, Rex checks whether the requested action belongs to that list.
- If a client has advertised no actions, Rex forwards the request anyway and lets the recipient decide whether it supports it.

Your installed server explicitly confirms this behaviour.

**We can therefore attempt the first round trip without implementing action registration at all.**

This removes one uncertainty from the experiment.

### The remaining uncertainty

The server sends a directed request as an event named `client_perform_requested`.

However, this event is absent from the [documented Lua event catalogue](https://www.superlogical.com/rex/docs/reference/events). Furthermore, Rex accepts unknown event names when registering Lua handlers.

Consequently, a successful registration of a handler for this event proves very little.

We need to observe actual delivery and a successful reply. Rex also requires the reply to travel over the same connection that received the request.

These are precisely the two things R2 should investigate first.

## 3. R2.A — A minimal directed round trip

I would start with **one Lua file, two ordinary terminals and no Go code whatsoever**.

```text
experiments/rex/r2/
    ├── receiver.lua
    └── README.md
```

No modification to `init.lua` should be necessary. I would reuse R1's approach of running a disposable Rex server for isolation.

### Participant A — The receiver

A standalone Lua script, started conceptually with:

```sh
rex do receiver.lua --all --for 10m --fail-fast
```

The script would have just five responsibilities.

1. Assign its client a recognizable label, such as `tyse-r2`.
2. Register a handler for `client_perform_requested`.
3. Print the complete received event for inspection.
4. Maintain a local request counter.
5. Answer each recognized request through `rex.call("client.reply", ...)`, using the received `call_id`.

I would also register a handler for the documented `client_joined` event. This provides a control experiment confirming that the Lua event loop is actually receiving ordinary server events.

### Participant B — A simulated `fontfind`

An ordinary shell command would discover the receiver.

```sh
rex client ls --all --json
```

The `--all` flag is worth remembering because Rex normally hides command-line clients in its human-readable listing.

Having obtained the receiver's full client ID, we would submit a request through:

```sh
rex api call client.perform -
```

With an illustrative request:

```json
{
  "client_id": "client:<receiver-id>",
  "action": "tyse.echo",
  "args": {
    "message": "Hello from fontfind"
  },
  "timeout_ms": 3000
}
```

The Lua script would reply with the received message and its counter.

The expected result at the sender would be:

```json
{
  "performed_by": "client:<receiver-id>",
  "result": {
    "message": "Hello from fontfind",
    "count": 1
  }
}
```

A second invocation with another message should return `count: 2`.

The counter is important. It demonstrates that we reached the same running Lua instance and that it retained private state across independent CLI invocations.

## 4. Proposed R2.A test cases

| ID | Experiment | Expected observation |
|---|---|---|
| R2.1 | Start the receiver | Script remains running |
| R2.2 | Discover the receiver from another terminal | Recognizable client with a unique ID |
| R2.3 | Connect another CLI client | Ordinary `client_joined` event reaches Lua |
| R2.4 | Invoke `tyse.echo` through `client.perform` | Directed event reaches Lua with arguments and call ID |
| R2.5 | Issue `client.reply` from the handler | Sender receives the correct structured result |
| R2.6 | Repeat with another message | Counter increments |
| R2.7 | Start a second receiver and address each separately | Independent counters and correctly routed replies |
| R2.8 | Stop a receiver and address its former ID | Explicit failure |

**R2.1–R2.6 would suffice for the initial feasibility experiment.**

R2.7 would be particularly satisfying because it would demonstrate the precise addressing semantics required by two independent typesetting projects running simultaneously.

## 5. How to interpret unsuccessful results

An unsuccessful experiment could still tell us a great deal.

| Observation | Interpretation |
|---|---|
| Receiver absent from client listing | Investigate how the standalone Lua runtime establishes and retains its connection |
| Ordinary events arrive, directed events do not | The Lua event dispatcher may filter directed client requests |
| `client.perform` immediately returns `not_supported` | Inspect the receiver's advertised actions and investigate explicit registration |
| Directed event arrives, but `client.reply` fails | Investigate connection identity, call ID and request lifetime |
| Reply succeeds, but sender times out | Investigate correlation and timeout semantics |
| Complete round trip succeeds | Lua can serve as a persistent interaction recipient |

If `rex.on` fails to deliver directed events, I would make one further attempt using `rex.wait` for the same event. Both are documented Lua interfaces for receiving events, although they may share the same underlying dispatcher.

I would keep these diagnostic steps within R2.A.

## 6. R2.B — Explicit registration and font selection

If R2.A succeeds, we can investigate the original registration question.

The receiver would advertise a meaningful action through `client.keymap`:

```text
tyse.font.select
```

Another client should then be able to discover that capability through `client.inspect`.

At this point we can reuse almost everything from R1, including [candidates.json](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/r1/candidates.json) and its answer vocabulary.

The request would be conceptually:

```json
{
  "client_id": "client:<receiver-id>",
  "action": "tyse.font.select",
  "args": {
    "key": "font.body",
    "subject": "book",
    "text": "Choose the body typeface",
    "options": [
      {
        "id": "face-1",
        "label": "Example Serif",
        "description": "System"
      },
      {
        "id": "face-2",
        "label": "Example Serif",
        "description": "Project"
      }
    ]
  }
}
```

The receiver would apply a simple project preference held in a Lua variable and return our familiar answer.

```json
{
  "outcome": "answered",
  "answer": {
    "selected": "face-2"
  }
}
```

Rex would wrap this answer in the `result` field of its `client.perform` response.

### Proposed R2.B test cases

| ID | Experiment | Expected observation |
|---|---|---|
| R2.9 | Advertise `tyse.font.select` | Action visible through `client.inspect` |
| R2.10 | Invoke an unadvertised action | Rex rejects it |
| R2.11 | Submit the R1 font fixture | Receiver returns its preferred font |
| R2.12 | Reverse candidate order | Preference still selects the correct ID |
| R2.13 | Run two receivers with different preferences | Same question produces different answers according to recipient |
| R2.14 | Remove the preferred candidate | Receiver explicitly declines to decide |

R2.13 would be the most interesting architectural demonstration of the series.

## 7. A limitation worth keeping in mind

The installed Rex server imposes a default timeout of 10 seconds and a maximum of 30 seconds for `client.perform`. Requests to each recipient are processed sequentially. A timed-out request may still be performed later. [Rex Server API](https://www.superlogical.com/rex/docs/reference/api)

There is another relevant restriction. Native Rex prompts currently require a configured action's `run` callback. Standalone Lua event handlers cannot directly present them. [Rex Custom UI](https://www.superlogical.com/rex/docs/customize/custom-ui)

This suggests an interesting possible division of responsibilities between R1 and R2.

```text
                 tool.Chain
                      │
                      ▼
            Local tool preferences
                      │
                  unhandled
                      ▼
          Running project supervisor      R2
                      │
                  unhandled
                      ▼
             Native Rex picker            R1
```

The running supervisor could answer questions requiring access to project-specific state. The native picker could handle decisions that genuinely require a person.

D1 already provides the necessary delegation semantics for this arrangement.

## My recommendation

I would proceed in three small steps.

| Experiment | Purpose | Implementation effort |
|---|---|---|
| **R2.A** | Establish directed Lua request and reply | One Lua script and shell commands |
| **R2.B** | Establish capability registration and project-specific font selection | Extend the same Lua script |
| **R2.C** | Connect the established mechanism to `tool.Interactor` | Adapt the R1.B Go experiment |

For now, I would conduct **R2.A alone**.

It addresses the most consequential uncertainty with very little investment. A positive result could substantially reduce the need for our own interprocess delegation infrastructure. A negative result would tell us exactly where Rex's current Lua interfaces fall short.

No implementation has been performed, and neither the workspace nor your Rex configuration has been changed.

