# R1 · Pick a font through Rex

Can a CLI send a list of candidates to a native Rex picker and recover the
chosen resource ID? [candidates.json](candidates.json) stands in for
`fontfind`. [pick_font.lua](pick_font.lua) registers one action,
`tyse_pick_font`. It presents a text list and returns a decision. All four
candidates are fixtures. The experiment reads no font files and performs
no downloads.

**R1.A** exercises the Lua action directly. **[R1.B](#r1b--run-the-go-caller)**
calls the same action from Go through D1's `tool.Choose`. You can run
all the Go tests offline before setting up Rex.

The key check is to choose **Example Serif · Project** twice, with the rows
in different orders. Both selections must return `face-2`. See the
[experiment plan](../../../doc/EXPERIMENT-R1.md) for the larger context.

## Prepare

Start at the repository root on the Rex server's machine. The examples
use macOS or Linux, Rex 1.0.1 and a shell such as zsh or bash. Two
fixture variations use `jq`.

If `rex` is missing from your PATH on a Mac with Rex.app in Applications,
add its bundled CLI to the current shell first.

```sh
export PATH="/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS:$PATH"
```

Check the action and its response handling without connecting to a server.

```sh
cd experiments/rex/r1
rex version
rex config check ./pick_font.lua
rex config check ./check_picker.lua
```

The first config check should report one action. The second runs
[offline tests](check_picker.lua) with a simulated picker and prints
`R1.A simulated picker checks passed`. Zero registered actions is expected
for that check. It intercepts registration to test the callback. Keep
`check_picker.lua` out of your server configuration.

## R1.1 · Load and discover the action

Use a local server with one connected Rex app that supports prompts.
Rex may present a question on several eligible devices. The first selection
or cancellation ends the prompt everywhere. Use the fictional fixture
throughout this experiment. [Rex Custom UI](https://www.superlogical.com/rex/docs/customize/custom-ui)
describes the picker and its client requirements.

1. Locate the server's [configuration file](https://www.superlogical.com/rex/docs/customize/config).
   The default is `~/.config/rex/init.lua` or `$XDG_CONFIG_HOME/rex/init.lua`.
   If the **server** uses `REX_CONFIG` or an explicit config path, set
   `config` below to that path. Changing a CLI environment variable alone
   cannot move the running server's configuration.

   ```sh
   config="${XDG_CONFIG_HOME:-$HOME/.config}/rex/init.lua"
   config_dir="$(dirname "$config")"
   mkdir -p "$config_dir"
   ln -s "$PWD/pick_font.lua" "$config_dir/tyse_r1_pick_font.lua"
   ```

   If the link name already exists, check where it points before proceeding.
   The link lets Rex read this checkout each time it reloads.

2. Open `$config` in your editor, creating it if needed. Keep existing
   settings and add this line once at the top level, before any final
   `return`.

   ```lua
   require("tyse_r1_pick_font")
   ```

3. Check the combined configuration, reload it and list server actions.

   ```sh
   rex config check "$config" && rex config reload
   env -u REX_CLIENT rex actions | grep -F tyse_pick_font
   ```

   Expect one entry titled **Choose a typeface** with `key`, `text`,
   `options` and optional `subject`. Resolve configuration errors before
   continuing. Reload again after editing the Lua file.

Invoke the configured action **by name**. Native prompts run inside the
action's `run` callback. Running the Lua file as a standalone script or
calling the action through `rex.invoke` cannot present this picker.

## R1.2–R1.8 · Exercise the picker

Stay in `experiments/rex/r1`. Each command opens one prompt. The picker
waits up to 45 seconds. The CLI has 60 seconds so the picker can report
its own timeout. The [Rex CLI](https://www.superlogical.com/rex/docs/reference/cli)
accepts a JSON object from a file or stdin. The [action result](https://www.superlogical.com/rex/docs/customize/actions)
is one JSON object on stdout. Compare fields independently of whitespace
and field order.

**R1.2 — File input.** Expect the title **Choose the body typeface** and
four rows with source subtitles. Choose the first **Example Serif**
with subtitle **System**. Expect `answer.selected` to be `face-1`.

```sh
rex --timeout 60s do tyse_pick_font --args @candidates.json --json
```

**R1.3 and R1.4 — Stdin and identical labels.** Expect the same four
rows. Choose the second **Example Serif**, subtitled **Project**.

```sh
rex --timeout 60s do tyse_pick_font --args - --json < candidates.json
```

Expected result

```json
{"outcome":"answered","answer":{"selected":"face-2"}}
```

**R1.5 — Reverse the rows.** Choose **Example Serif · Project** again.
It is now the third row. Expect the same `face-2` result.

```sh
jq '.options |= reverse' candidates.json |
  rex --timeout 60s do tyse_pick_font --args - --json
```

Repeat the R1.2 command once per row of this table.

| Case | What to do in the picker | Expected JSON |
| --- | --- | --- |
| R1.6 | Type `Noto` and select **Noto Serif** | `{"outcome":"answered","answer":{"selected":"face-4"}}` |
| R1.7 | Press Escape with an empty filter | `{"outcome":"dismissed"}` |
| R1.8 | Leave the prompt open for 45 seconds | `{"outcome":"timeout"}` |

## R1.9 · Reach a server with no graphical client

Use a disposable local server to leave your regular apps connected.
Run this from the same directory. It uses a private Unix socket, an
isolated home and state directory, and the action itself as the complete
configuration. The server exits automatically after the CLI disconnects.

```sh
(
  scratch=$(mktemp -d /tmp/tyse-r1.XXXXXXXX) || exit 1
  export HOME="$scratch"
  address="unix://$scratch/server.sock"
  rex server run --config "$PWD/pick_font.lua" --state-dir "$scratch" \
    --listen "$address" --restore=false --no-fs --exit-empty &
  server=$!
  for attempt in {1..100}
  do
    test -S "$scratch/server.sock" && break
    kill -0 "$server" 2>/dev/null || exit 1
    sleep 0.05
  done
  rex --autostart=false -S "$address" --timeout 60s do tyse_pick_font \
    --args @candidates.json --json
  result=$?
  wait "$server"
  printf 'Disposable server directory %s\n' "$scratch" >&2
  exit "$result"
)
```

Expect `{"outcome":"unavailable","reason":"no_client"}`. The server may
log diagnostics to stderr and take a few seconds to exit. You can discard
the printed temporary directory afterwards. A connection error means the
server was unreachable and the test is inconclusive.

## R1.10 · Reject duplicate IDs

Run this against the configured server. The fixture on disk stays intact.

```sh
jq '.options[1].id = .options[0].id' candidates.json |
  rex --timeout 60s do tyse_pick_font --args - --json
printf 'Exit status %s\n' "$?"
```

Expect a nonzero exit status, a diagnostic containing
`duplicate option ID at index 2` and no picker. This is invalid input.
A dismissed or timed-out prompt instead produces a normal JSON result.

## R1.B · Run the Go caller

With no `-client` the command uses the R1.B behaviour below.
[R2.C](../r2/README.md#r2c-go-delegation) runs this same binary with a
Lua supervisor and an optional native fallback.

Use `-json` for a machine-readable success result such as
`{"selected":"face-2"}`. The selection logic and error handling stay the
same. [R3.A](../r3/README.md) passes this result to a mock Hugo adapter.

Use Go 1.25 or later. Run the commands below in `experiments/rex/r1`.
[main.go](main.go) embeds the same [four candidates](candidates.json)
and gives each face a Go function that stands in for opening the font.
Rebuild after editing the fixture.

The project preference gets the first chance to answer the book's
`font.body` question. If the ID is absent, `tool.Chain` passes the question
to [RexPicker](picker.go). It sends the prompt and option descriptions
through stdin using the R1.3 command. A successful answer supplies one ID.
`tool.Choose` checks that ID against the original candidates and returns
the corresponding Go pointer. Only then does the caller invoke the opener.

### Automated cases

```sh
go test -race -count=1 -v .
```

The [tests](picker_test.go) launch a copy of the test executable in place
of Rex. They check the command arguments and stdin against the fixture,
count requests, and control stdout, stderr and process exit. Each numbered
test corresponds to a case below. For example, run just R1.17 with
`go test -count=1 -v -run '^TestR1_17' .`.

### Try the native picker

Load the action as in [R1.1](#r11--load-and-discover-the-action) and
connect one graphical client. Build the command in a temporary directory
so you can inspect its exit status directly.

```sh
r1dir=$(mktemp -d)
r1="$r1dir/r1"
go build -o "$r1" .
```

The command looks for `rex` on PATH. Use `-rex /absolute/path/to/rex` to
choose another executable. On success it prints the ID and the opener's
result on stdout and exits with status 0. For the failures below, expect
empty stdout, a diagnostic on stderr and status 1. Run
`printf 'Exit status %s\n' "$?"` immediately after a command to check.

| Case | Command and action | Expected observation |
| --- | --- | --- |
| R1.11 | Run `"$r1"` and select **Example Serif · Project** | One prompt, then `face-2  Example Serif (Project)`. The automated test checks pointer identity. |
| R1.12 | Run `"$r1" -prefer face-3 -rex "$r1dir/missing-rex"` | No prompt. The preference yields `face-3  Libertinus Serif (System)` even with the missing executable. |
| R1.13 | Run `"$r1" -prefer face-99` and select **Example Serif · Project** | Exactly one prompt and the same result as R1.11. |
| R1.14 | Run `"$r1"` and press Escape with the filter empty | `tool: prompt dismissed`. No second prompt. |
| R1.15 | Run `"$r1" -action tyse_missing_r1`, then `"$r1" -rex "$r1dir/missing-rex"` | Each reports `Rex picker failed` with the cause. Neither selects a face. |
| R1.16 | Run `go test -count=1 -v -run '^TestR1_16' .` | All subtests pass. The stand-in sends malformed replies and an unoffered ID. Each must produce `tool.ErrInvalidAnswer`. No Lua edits required. |
| R1.17 | Run `"$r1" -cancel-after 3s` and leave the picker open | The Go caller returns `context canceled` after about three seconds. Record the prompt's lifetime separately. |

For **R1.17**, note when the caller exits and when the native picker closes.
Cancellation stops the local CLI process. Whether Rex also withdraws the
prompt is an observation to make on the connected client. If the prompt
remains, let it time out before starting another test. For comparison,
leave `"$r1"` running without cancellation for 45 seconds. Expect a picker
timeout wrapping `context.DeadlineExceeded`. The CLI has a 60-second timeout
and Go bounds the process wait with a 65-second context.

An unsupported question kind, such as a confirmation, or an explicit
`unhandled` decision passes on to another handler. Dismissal, timeout,
`unavailable`, `busy`, `unsupported` and `failed` all stop the chain.
The tests cover these outcomes without a client. To compare terminal
environments, repeat R1.11 from a Rex terminal and an ordinary terminal
connected to the same server. Record which client displayed the question.

## Interpret results and unload

Only `answered` carries a selected ID. The action maps `id`, `label` and
`description` to Rex's item ID, title and subtitle. The caller retains
`key` and `subject` as context for the decision. Two other possible picker
outcomes are `busy` and `unsupported`. A `failed` result includes Rex's reason
and any available detail. A missing action, broken CLI invocation or invalid
result is an execution failure. Never infer a default font from any of these.

Record the Rex versions, client count, test case, observed choice, stdout,
stderr and exit status. Note whether the two Project selections returned
the same ID and which devices displayed the prompt.

To unload, remove the `require("tyse_r1_pick_font")` line you added, run
`rex config check "$config" && rex config reload`, and confirm the action
is absent from `env -u REX_CLIENT rex actions`. Remove only the symlink
you created beside `init.lua`. The repository files can stay in place.
