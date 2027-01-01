I think R2.C could be a remarkably small extension of R1.B. The most useful discovery from R2.B is that Rex already hides the distinction between invoking a configured Lua action and invoking an action offered by a running client.

I have revisited the Go implementation, our R2.B receiver, the installed Rex CLI and your new [REX-INTEGR.md](/Users/npi/prg/go/tyse-shell-integr/doc/REX-INTEGR.md). The opt-in principle described there fits this experiment particularly well.

## 1. The experimental question

> Can `fontfind` delegate a selection to a running project supervisor, retain ownership of its Go resources, and continue with another interaction provider if the supervisor has no applicable preference?

We have already established most of the individual ingredients.

| Capability | Established by |
|---|---|
| Retaining Go-local font resources | D1 |
| Combining interaction providers | D1 |
| Sending selection descriptions through JSON | R1.B |
| Invoking Rex from Go | R1.B |
| Addressing a running Lua script | R2.A |
| Registering application-specific actions | R2.B |
| Maintaining independent project preferences | R2.B |
| Returning an explicit `unhandled` outcome | R2.B |

R2.C would establish that these capabilities compose successfully.

## 2. How little communication machinery we actually need

Compare the two Rex invocations.

**R1.B — Native picker**

```sh
rex do tyse_pick_font --args - --json
```

**R2.C — Running project supervisor**

```sh
rex -C "$client" do tyse.font.select --args - --json
```

Both accept the same JSON question on stdin. Both return the same successful answer format on stdout.

```json
{
  "outcome": "answered",
  "answer": {
    "selected": "face-2"
  }
}
```

The additional outcome introduced by R2.B is:

```json
{
  "outcome": "unhandled"
}
```

The higher-level `rex do` command handles the underlying `client.perform` request, including the response envelope and request correlation. We verified this experimentally in R2.B. The addressing mechanism is also documented in the [Rex CLI reference](https://www.superlogical.com/rex/docs/reference/cli).

Consequently, we can reuse nearly the entire [R1.B RexPicker implementation](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/r1/picker.go).

## 3. Minimal Go API extension

Our current experimental adapter looks like this.

```go
type RexPicker struct {
    Executable string
    Action     string
}
```

I would tentatively extend it as follows.

```go
type RexPicker struct {
    Executable string
    Server     string
    ClientID   string
    Action     string
}
```

| Field | Meaning |
|---|---|
| `Executable` | Rex executable, as before |
| `Server` | Optional explicit Rex server address |
| `ClientID` | Optional target client |
| `Action` | Name of the selection action |

`ClientID` is the essential addition. `Server` is desirable for conducting reproducible experiments against our disposable servers.

An empty `ClientID` retains the R1.B behaviour.

### Native picker

```go
picker := RexPicker{
    Executable: "rex",
    Action:     "tyse_pick_font",
}
```

### Project supervisor

```go
supervisor := RexPicker{
    Executable: "rex",
    ClientID:   projectClient,
    Action:     "tyse.font.select",
}
```

Both satisfy our existing `tool.Interactor` interface.

I would keep these types private to the experiment for now. We have no immediate reason to introduce a public Rex integration package.

### Changes inside `Ask`

Only three areas need substantive attention.

1. **Invocation.** Construct the CLI arguments with optional `-S` and `-C` flags before `do`.
2. **Action validation.** The current implementation deliberately rejects dots in action names. Permit the dotted client action while retaining the protection against accidentally executing scripts or inline Lua.
3. **Answer decoding.** Recognize the additional `unhandled` outcome.

The latter corresponds conceptually to this small addition to `decodeReply`:

```go
case "unhandled":
    return nil, tool.ErrUnhandled
```

We should retain strict validation of the response, rejecting contradictory answers such as an `unhandled` outcome accompanied by a selected ID.

Everything else in the adapter can remain essentially unchanged.

## 4. The particularly interesting experiment — delegation

I would make this the centrepiece of R2.C.

We already have an implementation of local project preferences in [R1.B's main.go](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/r1/main.go#L41). We can introduce the running Lua supervisor as another participant in the existing chain.

```text
                    fontfind
                       │
                  tool.Choose
                       │
                  tool.Chain
                       │
                       ▼
              Local preferences
                       │
                   unhandled
                       ▼
              Rex client action ─────────► Running Lua supervisor
                       │                          │
                       │◄─────────────────────────┘
                       │
                   unhandled
                       ▼
              Rex server action ─────────► Native font picker
                       │
                       ▼
              Original Go resource
```

The illustrative application code would be:

```go
ui := tool.Chain(
    localPreferences,
    supervisor,
    picker,
)

face, err := tool.Choose(
    ctx,
    ui,
    prompt,
    candidates,
    describe,
)
```

The actual font-selection logic remains unchanged.

The especially interesting aspect is that the three participants have quite different execution environments.

| Participant | Execution environment | State available |
|---|---|---|
| `localPreferences` | Current Go process | Command arguments and local settings |
| `supervisor` | Independent Lua process | Project-specific runtime state |
| `picker` | Rex server and graphical client | Human decision |

From `tool.Choose`'s perspective, all three are ordinary interactors.

This is precisely the abstraction we hoped to obtain from D1.

## 5. An important distinction — declining and failing

I would pay particular attention to failure semantics in R2.C.

Suppose the supervisor cannot select a font. There are several quite different reasons.

| Situation | Go interpretation | Continue delegation? |
|---|---|---|
| Supervisor selects a font | `tool.Selected` | No |
| Preferred font unavailable | `tool.ErrUnhandled` | Yes |
| Question outside project policy | `tool.ErrUnhandled` | Yes |
| Supervisor disconnected | Provider error | No |
| Action unknown | Provider error | No |
| Supervisor refuses invalid input | Provider error | No |
| Malformed reply | `tool.ErrInvalidAnswer` | No |
| Unknown selected ID | `tool.ErrInvalidAnswer` | No |
| Caller cancels | `context.Canceled` | No |
| Native picker dismissed | `tool.ErrDismissed` | No |

This is consistent with the existing D1 delegation model.

There is a subtle point here concerning your opt-in philosophy.

I suggest distinguishing two situations.

- **No supervisor configured.** Simply omit it from the interaction chain.
- **A supervisor was explicitly configured and has disappeared.** Report the failure.

Silently ignoring the disappearance of a configured project supervisor could lead to decisions being made without the intended project policy.

We can investigate more permissive fallback policies later. For R2.C, I would preserve the distinction so we can observe precisely what happens.

## 6. Proposed experimental command

I would extend our existing R1.B simulated font finder with three additional flags.

| Flag | Purpose |
|---|---|
| `-server` | Explicit Rex server address |
| `-client` | Delegate to this running Rex client |
| `-fallback-picker` | Enable the native picker after an unhandled delegated request |

The existing `-prefer`, `-rex`, `-action` and `-cancel-after` flags would remain available.

The following are illustrative invocations of the proposed experiment.

### A. Original R1.B behaviour

```sh
go run .
```

Present the native picker as before.

### B. Delegate to a running supervisor

```sh
go run . -client "$project"
```

The supervisor answers from its private preferences.

```text
face-2  Example Serif (Project)
```

### C. Override the supervisor locally

```sh
go run . -client "$project" -prefer face-3
```

Expected output:

```text
face-3  Libertinus Serif (System)
```

No Rex invocation should be necessary.

### D. Delegate with a native picker as fallback

```sh
go run . -client "$project" -fallback-picker
```

If the supervisor returns `unhandled`, the native R1.A picker appears.

### E. Delegate without a fallback

```sh
go run . -client "$project"
```

If the supervisor has no applicable preference, D1 should produce `*tool.InputRequired`, retaining the unanswered question.

This last case is particularly valuable. It demonstrates that a tool can participate in a graphical environment while retaining a meaningful unattended mode.

## 7. Proposed R2.C test cases

I would continue our existing numbering.

| ID | Experiment | Expected observation |
|---|---|---|
| R2.15 | Delegate to the R2.B project receiver | `face-2` and original Go resource |
| R2.16 | Delegate to the system receiver | `face-1` and original Go resource |
| R2.17 | Supply an applicable local preference | No Rex invocation |
| R2.18 | Supply an unavailable local preference | Supervisor receives exactly one request |
| R2.19 | Supervisor returns `unhandled`, no fallback configured | `*tool.InputRequired` |
| R2.20 | Supervisor returns `unhandled`, fallback configured | Fallback receives the original question exactly once |
| R2.21 | Supervisor answers, fallback configured | No fallback invocation |
| R2.22 | Supervisor has disconnected | Explicit provider failure |
| R2.23 | Supervisor returns an unknown font ID | `tool.ErrInvalidAnswer` |
| R2.24 | Supervisor returns a malformed answer | `tool.ErrInvalidAnswer` |
| R2.25 | Cancel the Go context during delegation | Prompt termination of the caller |
| R2.26 | Execute the original R1.B cases | Existing behaviour preserved |

### Three levels of testing

**Offline Go tests**

Extend the existing [R1.B test executable](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/r1/picker_test.go). It can check argument construction, JSON serialization, invocation order, error mapping and cancellation without requiring Rex.

**Live integration tests**

Extend the disposable-server approach from [R2.B's check.sh](/Users/npi/prg/go/tyse-shell-integr/experiments/rex/r2/check.sh). Launch two existing Lua receivers and invoke the compiled Go experiment against their client IDs.

A third receiver with `prefer=face-99` would provide a convenient source of genuine `unhandled` responses without changing our font fixture.

**Manual graphical tests**

Exercise the complete supervisor-to-native-picker fallback using a graphical Rex client and the R1.A action. This is the only part that requires human participation.

## 8. Where should R2.C live?

Although this is an R2 experiment, I would extend R1.B in place.

```text
experiments/rex/
├── r1/
│   ├── main.go             extended simulated fontfind
│   ├── picker.go           extended Rex adapter
│   ├── picker_test.go      existing tests
│   ├── delegation_test.go  new R2.C tests
│   ├── candidates.json     unchanged
│   └── pick_font.lua       unchanged
│
└── r2/
    ├── receiver.lua        unchanged
    ├── check.sh            existing integration tests
    ├── check-go.sh         new Go integration tests
    └── README.md           extended instructions
```

This avoids duplicating the Go implementation or prematurely extracting a shared package. The existing Lua receiver should already provide everything required.

## 9. What R2.C would teach us

If the experiment succeeds, we will have established the following arrangement.

```text
    Go application
          │
    tool.Interactor
          │
     Rex adapter
          │
       Rex CLI
          │
      Rex Server
          │
          ├── Configured Lua action
          │         └── Native interaction
          │
          └── Addressed Lua client
                    └── Project policy
```

We would have achieved cross-process interaction delegation with:

- No persistent Rex connection in `fontfind`.
- No application-specific socket protocol.
- No application-managed request correlation.
- No additional Go dependencies.
- No changes to D1 or D2.

One limitation would remain. The Lua supervisor owns its own private state. We would still need to investigate how an independently running **Go** Hugo adapter could expose its in-memory state to that supervisor, or become the recipient itself.

That is a separate experimental question.

**My recommendation is to implement R2.C as a small extension of R1.B, using the existing R2.B receiver unchanged.** The most valuable observation will be whether local policy, remote policy and native human interaction compose cleanly through our existing `tool.Chain`.

No implementation or configuration changes have been made.
