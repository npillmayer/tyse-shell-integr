I think R1 is an excellent opportunity to establish how little Rex-specific functionality our Go tools might actually need.

Unlike R2, where the Lua runtime's ability to receive directed client requests remains uncertain, **R1 appears to be explicitly supported by Rex's documented interfaces**.

I have checked the documentation against your installed Rex 1.0.1 CLI. Native prompts require control API revision 17, and your installation supports revision 31.

I would divide R1 into two small experiments, with the first requiring no Go programming whatsoever.

## 1. The experimental question

> Can an ordinary command-line application supply a structured question to Rex, have Rex present a native selection interface, and receive the selected resource ID as structured data?

The application should remain unaware of:

- Which Rex application presents the picker.
- How the picker is rendered.
- Whether the user filters the list.
- Which keyboard shortcuts the user employs.
- How Rex communicates with its graphical clients.

The application supplies the question and consumes the answer.

This corresponds almost perfectly to our D1 `Interactor` abstraction.

## 2. The communication arrangement

```text
    fontfind                  Rex Server              Rex Mac App
 ┌───────────────┐        ┌─────────────────┐       ┌─────────────────┐
 │               │        │                 │       │                 │
 │ Candidates    │        │ Lua action      │       │ Native picker   │
 │               │        │                 │       │                 │
 │ tool.Choose() │───────▶│ tyse_pick_font  │──────▶│ Example Serif   │
 │               │ JSON   │                 │       │   System        │
 │               │        │ rex.ui.pick()   │       │ Example Serif   │
 │               │        │                 │       │   Project      │
 │               │◀───────│                 │◀──────│                 │
 │ face-2        │ JSON   │                 │       │ User selection  │
 └───────────────┘        └─────────────────┘       └─────────────────┘
         │
         ▼
   Original Go
   font resource
```

The communication between `fontfind` and Rex would use an ordinary, short-lived invocation of the Rex CLI.

The communication between the Rex server and its graphical clients would be handled entirely by Rex.

There is no requirement for our own persistent communication channel, event listener or RPC protocol.

## 3. R1.A — A pure Rex experiment

I would begin with just two experimental artefacts.

```text
experiments/rex/r1/
    ├── pick_font.lua
    └── candidates.json
```

We would simulate `fontfind` simply by supplying a JSON file to the Rex CLI.

### 3.1 The question

I suggest reusing our fictional D1 font candidates, including their deliberately identical display names.

The experimental `candidates.json` would contain:

```json
{
  "key": "font.body",
  "text": "Choose the body typeface",
  "subject": "book",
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
    },
    {
      "id": "face-3",
      "label": "Libertinus Serif",
      "description": "System"
    },
    {
      "id": "face-4",
      "label": "Noto Serif",
      "description": "Google Fonts"
    }
  ]
}
```

The first two entries test resource identity. The other entries allow us to explore native filtering and selection from a more representative list.

All four entries would be fictional fixtures. No font downloads or installations would occur.

### 3.2 The Lua action

The action would be named `tyse_pick_font`.

Its conceptual declaration would be:

```lua
rex.action{
    name  = "tyse_pick_font",
    title = "Choose a typeface",

    args = {
        key     = "string",
        text    = "string",
        subject = "string?",
        options = "array",
    },

    run = function(ctx, args)
        -- Translate the options into Rex picker items.
        -- Present the native picker.
        -- Return a structured outcome.
    end,
}
```

This is the entire responsibility of the action.

Rex custom actions support typed arguments, including arrays and objects, and return values that the CLI can print as JSON.

Source: [Rex Custom Actions](https://www.superlogical.com/rex/docs/customize/actions).

### 3.3 Mapping D1 selections to Rex

Looking at the [Rex Custom UI documentation](https://www.superlogical.com/rex/docs/customize/custom-ui), the correspondence is particularly encouraging.

| Our D1 vocabulary | Rex picker vocabulary |
|---|---|
| `Selection.Text` | `title` |
| `Selection.Options` | `items` |
| `Option.ID` | `id` |
| `Option.Label` | `title` |
| `Option.Description` | `subtitle` |
| `Selected` | Returned item ID |

Rex additionally provides:

| Rex picker field | Possible application |
|---|---|
| `placeholder` | Hint for filtering font names |
| `detail` | Font style, weight or provenance |
| `icon` | Resource category |
| `multiple` | Multiple font selection |
| `selected` | Preselection in multiple-selection mode |
| `timeout` | Limit the duration of a question |

For R1, I would restrict ourselves to single selection, a title, an ID and a subtitle.

A conceptual representation of the resulting native picker might be:

```text
┌───────────────────────────────────────────────┐
│ Choose the body typeface                      │
│                                               │
│ Filter typefaces…                             │
├───────────────────────────────────────────────┤
│   Example Serif                               │
│   System                                      │
│                                               │
│ ▸ Example Serif                               │
│   Project                                     │
│                                               │
│   Libertinus Serif                            │
│   System                                      │
│                                               │
│   Noto Serif                                  │
│   Google Fonts                                │
└───────────────────────────────────────────────┘
```

This would be a native Rex list picker specialized through its contents. Whether Rex can eventually present actual font specimens is a separate investigation.

### 3.4 Invoking the action

The proposed invocation would be:

```sh
rex --timeout 60s do tyse_pick_font \
    --args @candidates.json \
    --json
```

And the equivalent invocation using stdin:

```sh
rex --timeout 60s do tyse_pick_font \
    --args - \
    --json < candidates.json
```

Both argument mechanisms are supported by the installed CLI and the [Rex CLI reference](https://www.superlogical.com/rex/docs/reference/cli).

The second form is especially relevant to us. A Go application can supply its request through the subprocess's stdin and collect the answer through its stdout.

We should explicitly increase the CLI timeout for this experiment. Your installed CLI normally uses a 10-second timeout, which is rather short for human interaction. I would give the picker a 45-second timeout and the CLI a 60-second timeout.

### 3.5 The expected result

Suppose the user selects the second entry.

I would have the Lua action return the same interaction vocabulary we established in D2.

```json
{
  "outcome": "answered",
  "answer": {
    "selected": "face-2"
  }
}
```

This gives us a convenient degree of compatibility with our existing work.

There is no need for a request ID or a JSON-RPC envelope here. Each invocation of the Rex CLI already establishes an individual request-and-reply relationship.

## 4. An important Rex-specific prerequisite

There is one constraint which affects how we conduct R1.

Rex distinguishes between Lua code loaded as configuration and standalone Lua scripts executed through `rex do`.

Native UI functions are restricted to configured actions and their directly called functions. The documented restrictions include event handlers, standalone scripting contexts and actions nested through `rex.invoke`.

See [Where You Can Ask](https://www.superlogical.com/rex/docs/customize/custom-ui).

Consequently, I would expect the following two arrangements to behave differently.

| Invocation | Expected suitability |
|---|---|
| `rex do tyse_pick_font` | Appropriate for this experiment |
| `rex do ./pick_font.lua` | Standalone script with restricted UI functionality |

The experimental action would therefore have to be loaded through the Rex server's Lua configuration.

I would keep its source in our repository and arrange for the configuration to load it temporarily. An isolated experimental Rex configuration would also be an option, provided we have a graphical client connected to that server.

Rex documents configuration checking and reloading in its [Configuration File guide](https://www.superlogical.com/rex/docs/customize/config).

This is the principal practical difference between R1 and R2.

## 5. Handling unsuccessful interactions

I would consider this equally important to successful font selection.

Rex has a surprisingly useful vocabulary for describing why a native prompt did not produce an answer.

Its `rex.ui.pick` function can return `nil` accompanied by a reason.

I propose the following experimental mapping.

| Rex result | Our JSON outcome | Potential D1 interpretation |
|---|---|---|
| Selected item ID | `answered` | `tool.Selected(id)` |
| `cancelled` | `dismissed` | `tool.ErrDismissed` |
| `timeout` | `timeout` | Deadline error |
| `no_client` | `unavailable` | Interaction provider unavailable |
| `unsupported` | `unsupported` | Unsupported interaction |
| `busy` | `busy` | Temporarily unavailable |
| `failed` | `failed` | Provider error |

Source: [Rex Custom UI — When There Is No Answer](https://www.superlogical.com/rex/docs/customize/custom-ui).

For example, pressing Escape should produce a structured response:

```json
{
  "outcome": "dismissed"
}
```

If there is no graphical client available:

```json
{
  "outcome": "unavailable",
  "reason": "no_client"
}
```

I would deliberately preserve the reason supplied by Rex during the experiment. We can decide later which distinctions deserve representation in our general-purpose Go library.

A failure to launch the Rex CLI, a missing action or invalid JSON output would constitute a separate category of execution failure.

None of these conditions should implicitly select a font.

## 6. R1.B — Connecting our existing Go API

Once R1.A succeeds, I would introduce a very small experimental Go application.

```text
experiments/rex/r1/
    ├── pick_font.lua
    ├── candidates.json
    ├── main.go
    └── README.md
```

It would simulate the relevant portion of `fontfind` and reuse D1 directly.

The only new Go abstraction required would be an implementation of our existing `tool.Interactor` interface.

Conceptually:

```go
type RexPicker struct {
    Executable string
    Action     string
}

func (picker RexPicker) Ask(
    ctx context.Context,
    req tool.Request,
) (tool.Answer, error)
```

Its responsibilities would be limited to:

1. Recognize a `tool.Selection`.
2. Translate the selection into JSON.
3. Invoke the configured Rex action.
4. Decode the structured result.
5. Return the corresponding D1 answer or error.

Initially, I would keep this implementation private to the experiment.

### Illustrative application usage

Our simulated font finder would then use the following API.

```go
picker := RexPicker{
    Executable: "rex",
    Action:     "tyse_pick_font",
}

face, err := tool.Choose(
    ctx,
    picker,
    tool.Prompt{
        Key:     "font.body",
        Text:    "Choose the body typeface",
        Subject: "book",
    },
    candidates,
    describe,
)
```

The candidates would retain their Go-local resources, just as in D1 and D2.

Only their descriptions would be sent to Rex.

The returned ID would be validated against the original candidates by the existing [tool.Choose implementation](/Users/npi/prg/go/tyse-shell-integr/tool/question.go#L88).

### Combining Rex with project policy

We could immediately conduct another interesting experiment with D1's existing delegation mechanism.

```go
ui := tool.Chain(
    projectPreferences,
    picker,
)
```

If the project already specifies an available preferred font, the policy answers directly.

If it has no applicable preference, the native Rex picker appears.

This is one of the benefits of the D1 model. We can introduce a sophisticated graphical interaction provider without changing the application logic.

## 7. Proposed R1 test cases

### R1.A — Rex and Lua

| ID | Experiment | Expected observation |
|---|---|---|
| R1.1 | Load the experimental Lua action | Action discoverable through `rex actions` |
| R1.2 | Supply a question through a JSON file | Native picker appears with four candidates |
| R1.3 | Supply the same question through stdin | Identical picker |
| R1.4 | Select the second identically labelled font | Returned ID is `face-2` |
| R1.5 | Reverse candidate order and repeat | Identity remains correct |
| R1.6 | Filter candidates by typing | Correct selection after filtering |
| R1.7 | Dismiss with Escape | Explicit `dismissed` outcome |
| R1.8 | Allow picker timeout to expire | Distinguishable timeout outcome |
| R1.9 | Invoke without an eligible graphical client | Explicit unavailable outcome where the server remains accessible |
| R1.10 | Supply duplicate option IDs | Predictable validation failure |

### R1.B — Go integration

| ID | Experiment | Expected observation |
|---|---|---|
| R1.11 | Invoke the picker through `tool.Choose` | Original Go resource returned |
| R1.12 | Project preference matches | No Rex prompt |
| R1.13 | Project preference unavailable | Rex prompt appears once |
| R1.14 | User dismisses the picker | No subsequent fallback prompt |
| R1.15 | Action missing or CLI unavailable | Explicit provider failure |
| R1.16 | Malformed answer or unknown ID | `ErrInvalidAnswer` |
| R1.17 | Cancel the Go context while waiting | Caller terminates predictably, with prompt lifetime recorded separately |

I would regard R1.1–R1.7 and R1.11 as sufficient for an initial proof of feasibility. The remaining cases would help qualify the approach for practical use.

## 8. Two additional observations worth making

### Which graphical client receives the picker?

Rex currently presents native prompts to eligible connected applications. Several devices may receive the same prompt, and the first answer or cancellation determines its outcome.

This is documented under [Which Apps Are Asked](https://www.superlogical.com/rex/docs/customize/custom-ui).

For R1, I would start with a single connected Mac application.

A later experiment with two clients would help us understand whether this behaviour is desirable for our typesetting workflow.

### Does `fontfind` need to run inside a Rex terminal?

This is a particularly interesting question for our architecture.

Since the command invokes Rex through its CLI, we may be able to obtain native Rex interaction even when the requesting program runs outside a Rex terminal.

I would compare:

- Invocation from a Rex terminal.
- Invocation from an ordinary macOS terminal with access to the same Rex server.
- Invocation from a Go subprocess with explicitly configured environment variables.

If all three work, Rex becomes an optional interaction provider for the entire toolchain, independently of where individual tools were launched.

## 9. What I would leave out

For R1 I would deliberately defer:

- Actual font discovery and catalog enumeration.
- Modifications to the `fontfind` repository.
- Font specimen rendering.
- Downloading or installing fonts.
- Persistent font preferences.
- An automatic Rex availability detector.
- Client registration and event subscriptions.
- D2 stream communication.
- JSON-RPC.
- A reusable public Rex integration package.

We can make informed decisions about these after seeing the native interaction in practice.

## 10. A possible architectural consequence

Although I have used `tyse_pick_font` as the experimental action name, I suspect we may discover that almost nothing in the Lua action is font-specific.

It may be sufficient to eventually provide a small family of general-purpose Rex actions.

| Lua action | Go counterpart |
|---|---|
| `tyse_select` | `tool.Choose[T]` |
| `tyse_confirm` | `tool.Confirm` |
| `tyse_select_many` | A future `tool.ChooseMany[T]` |
| `tyse_input` | A future `tool.Input` |

A single set of Lua actions could then serve all our tools.

```text
   fontfind       tyse-hugo        TySE        PDF preview
       │              │             │              │
       └──────────────┴──────┬──────┴──────────────┘
                             │
                     tool.Interactor
                             │
                      Rex interactor
                             │
                         rex do
                             │
                  ┌─────────────────────┐
                  │ Shared Lua actions  │
                  │                     │
                  │ select              │
                  │ confirm             │
                  │ input               │
                  └─────────────────────┘
                             │
                       Native Rex UI
```

This would be a rather economical integration.

**My recommendation is to conduct R1.A first, using a single Lua action and a JSON fixture.** It would establish the most important fact before we invest in any additional Go infrastructure. Only once we have observed the picker and its actual return values would I proceed to R1.B.

No implementation has been performed, and neither your Rex configuration nor any repository files have been changed.

