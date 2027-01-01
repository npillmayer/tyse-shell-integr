# R3 · Orchestrating the Hugo adapter and fontfind with Rex Lua

Can a single Rex Lua script launch `fontfind`, answer its question while
it runs and return the decision to the Hugo adapter? **Yes, on Rex 1.0.1
with API revision 31.** Both modes prepare the same book and produce
the same publication JSON.

- **R3.A** gives `fontfind` the project's preferred ID as a command argument.
- **[R3.B](#r3b-supervised-workflow)** keeps that preference in Lua. The Go
  child asks its parent to choose via a directed Rex action.

[workflow.lua](workflow.lua) runs the [mock Hugo adapter](hugo-adapter.sh)
twice and the [R1.B/R2.C Go caller](../r1/main.go) once. All four faces
come from the [R1 fixture](../r1/candidates.json). The experiment reads no
font files, launches no real Hugo build and creates no publication files.

## Run the tests

Use a Unix shell, Go 1.25 or newer, `jq` and the Rex CLI. We tested on
macOS with Rex 1.0.1, API revision 31. If `rex` is missing from PATH and
Rex.app is in Applications, run this in the current shell first.

```sh
export PATH="/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS:$PATH"
```

From the repository root, run

```sh
cd experiments/rex/r3
rex version
sh ./check.sh supervised
```

Expect ten `PASS` lines for R3.8–R3.17 and exit status 0. Use
`sh ./check.sh sequential` for the seven R3.A cases or `sh ./check.sh`
for all 17. To run one case, pass its ID, for example `sh ./check.sh R3.17`.

[check.sh](check.sh) builds the Go caller, checks its text and JSON
output, then runs the workflow on
a disposable Rex server with a private Unix socket, temporary home and
empty configuration. The server exits automatically. No graphical client,
session, receiver or configuration changes are required.

The first line prints the temporary log directory. Each case records
the commands that started in `trace`, the workflow's `stdout` and `stderr`,
and, when applicable, the child's `argv` and PID and the adapter's input
in `decision.json`. R3.17 has separate `project` and `system` directories.
Every failure case checks for a nonzero status, empty stdout and no
`finish` invocation. Temporary wrappers inject the faults and record
the arguments. The server log is in `server.log`. Discard the directory
when finished.

## R3.B supervised workflow

1. Lua runs `hugo-adapter.sh prepare`. The result names the project
   `book`, the requirement `font.body` and the preferred ID `face-2`.
2. Lua registers a `client_perform_requested` handler and advertises
   `tyse.font.select` via `client.keymap`. It assigns a temporary label
   and looks up exactly one connected client with that label in
   `client.list`. The full ID identifies this connection. `rex.client_id`
   would describe the target selected by `-C`.
3. Lua starts `fontfind -server ADDRESS -client ID -json` with
   `rex.exec.start` at script scope. The child receives no project
   preference. The Go caller uses [R2.C](../r2/README.md#r2c-go-delegation)
   to send the four candidates to the given ID on the same server.
4. Lua applies the [R2.B policy](../r2/font_policy.lua) to that project,
   key and list of offered IDs. It calls `client.reply` on the receiving
   connection with the original call ID. Go validates the choice and
   writes `{"selected":"face-2"}`. A policy miss returns `unhandled`.
   The experiment leaves native picker fallback disabled.
5. A 20 ms timer checks `child:running()`. Calling `child:wait()` only
   after exit leaves Lua free to answer the request. This also handles a
   child that never asks a question. On success Lua passes the ID from
   the **child's stdout** to `finish`, checks the publication, writes one
   JSON result and stops. A failed child stops the workflow before `finish`.

### Test cases

Each row can be run with `sh ./check.sh` followed by the case ID.

| Case | What the test does | Evidence to look for |
| --- | --- | --- |
| R3.8 | Hold the child and inspect its `-client` target independently. | `inspect.json` shows the workflow's PID, its temporary label and the advertised action. |
| R3.9 | Hold the child until a Lua timer fires. | `waiting` appears before the request. The dispatcher is active while the child is alive. |
| R3.10 | Let Go ask for a choice. | One `request` while running and one `replied answered` with the same call ID and `face-2`, both before `completed`. |
| R3.11 | Complete all three stages. | `decision.json` contains `font.body` and `face-2`. The publication matches R3.1. |
| R3.12 | Set `prefer=face-1` for preparation. | The result changes to `face-1`. The child still receives only the server, client ID and JSON flag. |
| R3.13 | Set `prefer=face-99`. | Lua replies `unhandled`. Go reports input required for `font.body` and exits 1. |
| R3.14 | Give only the child `local_prefer=face-3`. | Go chooses `face-3` locally. Lua detects completion and finishes with no request or reply. |
| R3.15 | Make the child wrapper exit 29. | Stderr contains `cannot load fonts` and the child's exit status. |
| R3.16 | Substitute a 15-second sleep for the child and send SIGINT to the workflow once it is running. | Rex exits 130 and the direct child PID is gone. |
| R3.17 | Hold two children on one server until both workflows are running, then release them together. | Each workflow gets a distinct client ID and one exchange. The project selects `face-2` and the system selects `face-1`. |

After a supervised run, set `logs` to the printed path and inspect the
order of events and the two independently produced results.

```sh
cat "$logs/R3.9/stderr"
cat "$logs/R3.12/argv"
jq . "$logs/R3.11/decision.json" "$logs/R3.11/stdout"
jq . "$logs/R3.17/project/stdout" "$logs/R3.17/system/stdout"
```

### Run R3.B directly

Stay in `experiments/rex/r3` so Lua can load the shared policy. Run these
commands in one shell for a single supervised run on a disposable server.
No separate receiver or Lua configuration is needed.

```sh
bin=$(mktemp -d /tmp/tyse-r3-run.XXXXXXXX)
go build -o "$bin/fontfind" ../r1
address="unix://$bin/server.sock"
: > "$bin/init.lua"
HOME="$bin" rex server run --config "$bin/init.lua" --state-dir "$bin" \
  --listen "$address" --exit-empty --restore=false --no-fs > "$bin/server.log" 2>&1 &
server=$!
```

Once `test -S "$bin/server.sock"` succeeds, run

```sh
rex --autostart=false -S "$address" do ./workflow.lua --all --fail-fast --for 12s \
  mode=supervised "server=$address" "fontfind=$bin/fontfind" trace=true
wait "$server"
```

Use the same address for `-S` and `server=` so the Go child's Rex CLI
connects to the workflow's server. The server exits after disconnection.
To repeat with another preference, start a fresh server and add
`prefer=face-1` to the `rex do` command.

Each child has a five-second timeout. The `--for 12s` limit bounds the
listener if the workflow stalls. Normal completion calls `rex.stop` as
soon as the adapter finishes.

The default stdout is one JSON object. The listener and `trace=true`
diagnostics go to stderr. **Omit `--json` in supervised mode.** Rex
prints an extra `null` for the script's initial return when that flag is
present. The timer writes the publication later.

```json
{"outcome":"prepared","project":"book","body_font":"face-2"}
```

## R3.A sequential workflow

Run `sh ./check.sh sequential` for the baseline cases.

| Case | Input or fault | Stages that must start | Expected observation |
| --- | --- | --- | --- |
| R3.1 | Default preference | prepare → fontfind → finish | The prepared book uses `face-2`, Example Serif from the project. |
| R3.2 | Change the preference to `face-1` | prepare → fontfind → finish | Same label, different ID. The book uses the system face. |
| R3.3 | Preparation exits with status 23 | prepare | Both the adapter's diagnostic and the failing stage are visible on stderr. |
| R3.4 | Preparation exits successfully with truncated JSON | prepare | Lua rejects the malformed preparation result. |
| R3.5 | Request the unavailable `face-99` | prepare → fontfind | The Go caller fails and Lua skips `finish`. |
| R3.6 | Preparation also writes a diagnostic | prepare → fontfind → finish | The diagnostic reaches stderr. Stdout still contains exactly the R3.1 result. |
| R3.7 | Substitute a 15-second sleep for preparation and allow one second | prepare | Lua reports the timeout and the child PID is gone. |

After a full run, set `logs` to the printed directory and inspect the
failed selection.

```sh
cat "$logs/R3.5/trace"
cat "$logs/R3.5/stderr"
jq . "$logs/R3.6/stdout"
```

The trace for R3.5 should end at `fontfind`.

### Run R3.A directly

Stay in `experiments/rex/r3`. These commands use an already running local
Rex server. The first example leaves the preference to the mock adapter.
The second passes the adapter a different preference. Use the experimental
Go binary built here, since it understands the R1 fixture and flags.

```sh
bin=$(mktemp -d)
go build -o "$bin/fontfind" ../r1
rex --autostart=false do ./workflow.lua "fontfind=$bin/fontfind" --json
rex --autostart=false do ./workflow.lua "fontfind=$bin/fontfind" prefer=face-1 --json
```

The first command's publication result is

```json
{"outcome":"prepared","project":"book","body_font":"face-2"}
```

Rex may pretty-print JSON and reorder fields. The second result changes
`body_font` to `face-1`. Supply `timeout=2` to give **each command** two
seconds. The default is five seconds per command. Use `adapter=/path/to/executable`
to substitute another implementation of the two mock operations.

### Inspect the data exchanged

| Command | Input | Successful stdout |
| --- | --- | --- |
| `hugo-adapter.sh prepare` | Optional preferred ID as an argument | `{"project":"book","font":{"key":"font.body","preferred":"face-2"}}` |
| `fontfind -prefer face-2 -json -rex false` | Preferred ID from the plan | `{"selected":"face-2"}` |
| `hugo-adapter.sh finish` | `{"project":"book","font":{"key":"font.body","selected":"face-2"}}` on stdin | The prepared publication result above |

Lua checks the child exit status before decoding stdout, forwards stderr
separately, and passes the selected ID from the Go result to `finish`.
The mock adapter validates the project, key and ID against the fixture.
Lua checks that the final publication agrees with the decision.

The Go flag `-json` controls only the application's success output.
Without it, the R1.B caller still prints the ID and the resource's label.
Rex's own `--json` formats the Lua return value.

For this unattended baseline, `-rex false` uses the Unix `false` command
as a stand-in for an unavailable picker. If the preferred ID is missing,
the existing Go caller attempts its fallback and gets a nonzero status.
This keeps the experiment from opening a native prompt.
