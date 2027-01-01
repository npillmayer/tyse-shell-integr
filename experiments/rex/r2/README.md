# R2 · Send directed requests to a running Rex Lua script

Can `fontfind` discover an action on a running Lua script, address that
particular script and get its project-specific decision? **Yes on Rex
1.0.1, API revision 31.** We tested on macOS with a disposable Rex
server and no graphical client.

[receiver.lua](receiver.lua) stands in for a running Hugo adapter. The
sender simulates `fontfind` using the Rex CLI in A and B and Go in C.

- **R2.A** starts the script without arguments. Its echo counter shows
  whether independent senders reached the same Lua instance.
- **R2.B** starts it with a private preference such as `prefer=face-2`.
  The script advertises `tyse.font.select` through `client.keymap`.
  [font_policy.lua](font_policy.lua) shares the action schema and selection
  rule with [R3.B](../r3/README.md#r3b-supervised-workflow). The
  sender supplies the [R1 question](../r1/candidates.json). Two receivers
  select different IDs for the two faces labelled **Example Serif**.
- **[R2.C](#r2c-go-delegation)** runs the R1.B Go caller against these
  receivers. Run `sh ./check-go.sh` in this directory with Go 1.25 or
  later, `rex` and `jq` on PATH.

[R1](../r1/README.md) calls a configured Lua action by name. Here we start
a standalone script with `rex do`, discover its **client ID** and send
requests to that ID. The automated tests need no session, font files or
changes to your regular Rex server.

## Run the R2.A and R2.B automated tests

Use a Unix shell, `jq` and the Rex CLI. If Rex.app is installed in
Applications and `rex` is missing from PATH, run this in each test shell.

```sh
export PATH="/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS:$PATH"
```

From the repository root, run

```sh
cd experiments/rex/r2
rex version
sh ./check.sh
```

For just R2.B, run **`sh ./check.sh font`**. For just R2.A, use
`sh ./check.sh echo`. Without an argument the script runs all 14 cases.

[check.sh](check.sh) creates an empty configuration, a private Unix socket
and a temporary home. It runs two time-limited receivers per experiment.
Allow about 25 seconds for the full run. Expect one `PASS` line per case
and exit status 0. **The `not_found` diagnostic during
R2.8 is expected.** The script checks the previous ID and error code,
then proves the server is still reachable by asking B.

| Case | What the check does | Expected observation |
| --- | --- | --- |
| R2.1 | Start receiver A | The Lua script stays alive and listens as `tyse-r2`. |
| R2.2 | List CLI clients and inspect A | One connected client has that label and advertises no actions. |
| R2.3 | Connect another CLI client | A logs `joined` and the new client's ID. This checks ordinary event delivery. |
| R2.4 | Address `tyse.echo` to A | A logs the full `client_perform_requested` event with the message and a `call_id`. |
| R2.5 | Answer from the handler | The reply uses that `call_id`. The sender gets A's ID, the original message and count 1. |
| R2.6 | Send another message to A | A replies with count 2. |
| R2.7 | Start B and send once to B, then to A | B replies with 1 and A with 3. Each `performed_by` matches the intended client. |
| R2.8 | Let A exit, then call its old ID and B | The old ID fails with `not_found`. B replies with 2. |
| R2.9 | Inspect the receiver that prefers `face-2` | `client.inspect` lists `tyse.font.select` as a client action with its argument schema. |
| R2.10 | Ask that receiver for `tyse.echo` | Rex returns `not_supported`. No `request` reaches the Lua handler. |
| R2.11 | Send the original R1 question | The answer is `face-2`, **Example Serif · Project**. |
| R2.12 | Reverse the options | The same ID wins in its new position. |
| R2.13 | Send the same question to two different client IDs | The project receiver selects `face-2` and the system receiver selects `face-1`. Check both `performed_by` fields. |
| R2.14 | Remove `face-2` from the offered options | The project receiver returns `unhandled` with no answer, even though `face-1` has the same label. |

The first line prints the temporary directory. R2.A writes `a.log`,
`b.log` and `stale.log`. R2.B saves the advertised schema in `inspect.json`,
the two receiver logs in `project.log` and `system.log`, and the rejection
diagnostics in `unadvertised.log`, `invalid.log` and `duplicate.log`.
Both use `server.log`. Each `request` line includes the requester's connection
metadata and message. Use test data and discard the directory when finished.

## Start a disposable server for either manual experiment

In both terminals start in `experiments/rex/r2` with `rex` on PATH.
Use a fresh server for each run so the counters start at zero.

In **terminal 1**, start a server in the background.

```sh
scratch=$(mktemp -d /tmp/tyse-r2.XXXXXXXX)
printf 'scratch=%s\n' "$scratch"
: > "$scratch/init.lua"
HOME="$scratch" rex server run --config "$scratch/init.lua" \
  --state-dir "$scratch" --listen "unix://$scratch/server.sock" \
  --exit-empty --restore=false --no-fs > "$scratch/server.log" 2>&1 &
server=$!
```

Wait for `test -S "$scratch/server.sock"` to succeed. If the socket
does not appear, inspect `"$scratch/server.log"`.

In **terminal 2**, copy and run the `scratch=...` assignment printed in
terminal 1. Define a helper that addresses only that socket, with automatic
server startup off.

```sh
r2_rex() {
    rex --autostart=false -S "unix://${scratch:?copy scratch from terminal 1}/server.sock" "$@"
}
```

Continue with [R2.B](#r2b-font-selection) or [R2.A](#r2a-echo). Use
different labels for each receiver. Labels help with discovery but Rex
allows duplicates. Send requests to the full client IDs.

## R2.A echo

### Terminal 1 · Start receiver A (R2.1)

```sh
rex --autostart=false -S "unix://$scratch/server.sock" \
  do ./receiver.lua --all --for 10m --fail-fast
```

Wait for `listening as tyse-r2` and the Rex handler count. Leave A running.

### Terminal 2 · Discover the receiver (R2.2–R2.3)

```sh
r2_rex client ls --all --json
r2_rex client inspect tyse-r2 --json
a=$(r2_rex client inspect tyse-r2 --json | jq -er '.client.client_id')
```

Look for `joined client:…` in terminal 1. Check for one `tyse-r2` and keep
its full ID in `a`. Avoid a session filter when listing clients.

### Terminal 2 · Send two messages (R2.4–R2.6)

```sh
r2_echo() {
    jq -cn --arg id "$1" --arg message "$2" \
      '{client_id:$id, action:"tyse.echo", args:{message:$message}, timeout_ms:3000}' |
      r2_rex api call client.perform -
}
r2_echo "$a" 'Hello from fontfind'
r2_echo "$a" 'A second message'
```

The first result should look like this, with the actual ID from `a`.

```json
{
  "performed_by": "client:<receiver-A-id>",
  "result": {"message": "Hello from fontfind", "count": 1}
}
```

In terminal 1 compare the `call_id` in each `request` and `replied` pair.
The second call should return the new message and count 2.

### Terminal 2 · Distinguish A from B (R2.7)

```sh
r2_rex do ./receiver.lua label=tyse-r2-b --all --for 2m --fail-fast \
  > "$scratch/b.log" 2>&1 &
pid_b=$!
```

Once `cat "$scratch/b.log"` shows B listening, run

```sh
b=$(r2_rex client inspect tyse-r2-b --json | jq -er '.client.client_id')
r2_echo "$b" 'Only for B'
r2_echo "$a" 'Back to A'
```

Expect B's first reply and A's third. Compare both `performed_by` values.

### Both terminals · Disconnect A (R2.8)

While B is still running, press Ctrl-C in **terminal 1** to end A.
In **terminal 2** reuse the saved IDs.

```sh
r2_echo "$a" 'Too late'
r2_echo "$b" 'B is still here'
wait "$pid_b"
```

A's call should fail with `code=not_found` and B should return count 2.
After B reaches its two-minute limit, run `wait "$server"` in terminal 1.
The disposable server exits when the last connection closes.

## R2.B font selection

Start with the [disposable server setup](#start-a-disposable-server-for-either-manual-experiment)
above. The sender uses `r2_rex` from terminal 2 throughout.

### Register and inspect the action (R2.9)

In **terminal 1**, start a receiver for the book project.

```sh
rex --autostart=false -S "unix://$scratch/server.sock" \
  do ./receiver.lua label=tyse-project prefer=face-2 --all --for 10m --fail-fast
```

Once it prints `listening as tyse-project`, run the following in
**terminal 2**. The first command shows the client ID and the JSON
Schema for the action. The preference stays in the Lua process.

```sh
r2_rex client inspect tyse-project --json
project=$(r2_rex client inspect tyse-project --json | jq -er '.client.client_id')
r2_rex -C "$project" actions | grep -F tyse.font.select
```

### Check what Rex rejects (R2.10)

The receiver advertises only `tyse.font.select`. Try the echo from R2.A.

```sh
jq -cn --arg id "$project" \
  '{client_id:$id, action:"tyse.echo", args:{message:"Unadvertised"}, timeout_ms:3000}' |
  r2_rex api call client.perform -
```

Expect a nonzero exit and `code=not_supported`. Terminal 1 may show
`joined` but should have no `request` line yet.

### Select a face and reverse the rows (R2.11–R2.12)

Use the R1 fixture as the entire `args` object. The helper adds only the
address, action and timeout. These commands leave the fixture unchanged.

```sh
fixture=../r1/candidates.json
r2_select() {
    jq -c --arg id "$1" \
      '{client_id:$id, action:"tyse.font.select", args:., timeout_ms:3000}' |
      r2_rex api call client.perform -
}
r2_select "$project" < "$fixture"
jq '.options |= reverse' "$fixture" | r2_select "$project"
```

Both replies should contain the project receiver's ID and the same decision.

```json
{
  "performed_by": "client:<project-id>",
  "result": {"outcome": "answered", "answer": {"selected": "face-2"}}
}
```

For comparison, try the shorter Rex CLI form. It prints just the
`result` object, matching the successful R1 answer format.

```sh
r2_rex -C "$project" do tyse.font.select --args - --json < "$fixture"
```

### Compare two private preferences (R2.13)

Keep the first receiver running. In **terminal 2** start a second one
in the background. It prefers **Example Serif · System**.

```sh
r2_rex do ./receiver.lua label=tyse-system prefer=face-1 --all --for 2m --fail-fast \
  > "$scratch/system.log" 2>&1 &
pid_system=$!
```

Once `cat "$scratch/system.log"` shows the second receiver listening,
send the same question to both.

```sh
system=$(r2_rex client inspect tyse-system --json | jq -er '.client.client_id')
r2_select "$project" < "$fixture"
r2_select "$system" < "$fixture"
```

Check that `performed_by` changes along with `answer.selected`.
The project receiver returns `face-2` and the system receiver returns `face-1`.

### Remove the preferred candidate (R2.14)

```sh
jq '.options |= map(select(.id != "face-2"))' "$fixture" | r2_select "$project"
```

Expect status 0 and `"result":{"outcome":"unhandled"}`. The policy
applies only to `font.body` for `book` when the preferred ID is offered.
The [D2 convention](../../../tool/stream/message.go) lets a caller
distinguish a policy with no decision from a failed request. The script
never substitutes another face or opens a picker.

The automated checks also change the subject, omit the required options
and duplicate an ID. A different subject returns `unhandled`. Rex rejects
missing options with `bad_request` before delivery. Lua rejects duplicate
IDs with `refused` after delivery.

When finished, press Ctrl-C in terminal 1. In terminal 2, run
`wait "$pid_system"` to let the second receiver finish. Then run
`wait "$server"` in terminal 1. You can discard the temporary directory.

## R2.C Go delegation

The [Go caller](../r1/main.go) still uses `tool.Choose` to recover the
original face and its Go-only opener. It checks `-prefer` locally first.
If that ID is absent, it delegates according to these flags.

| Flags | Where the question goes |
| --- | --- |
| No `-client` | The configured R1.A picker, as in R1.B. |
| `-client ID` | Only that receiver's `tyse.font.select` action. An explicit `unhandled` leaves the caller with `*tool.InputRequired`. |
| `-client ID -fallback-picker` | The receiver first. Only `{"outcome":"unhandled"}` passes the original question on to the native picker. |

[RexPicker](../r1/picker.go) sends the question through stdin with
`rex -C ID do tyse.font.select --args - --json`. Only the supervisor call
receives `-C`. The picker uses `tyse_pick_font` or the name supplied with
`-action`. Both use the same `-rex` executable and optional `-server` address.
Directed calls and calls to an explicit server disable automatic server
startup. With the disposable server and receiver from R2.9 still
running, try this in terminal 2.

```sh
go run ../r1 -server "unix://$scratch/server.sock" -client "$project"
```

Expect `face-2  Example Serif (Project)`. A stale ID, a failed action,
an invalid answer, dismissal or cancellation stops the chain. The command
prints only a successful selection to stdout. Unanswered questions and
failures produce a diagnostic on stderr and exit status 1.

### Run R2.15–R2.26

From `experiments/rex/r2`, choose either level of testing.

- **Offline** — `go test -race -count=1 -v ../r1` runs the [Go delegation
  cases](../r1/delegation_test.go) and [R1.B regressions](../r1/picker_test.go).
  A stand-in executable checks the CLI arguments, request contents and
  invocation order. Run one case with `go test -count=1 -v -run '^TestR2_20' ../r1`.
- **Live Rex** — `sh ./check-go.sh` runs the Go tests, builds the simulated
  `fontfind` in a temporary directory, then starts a [private server](test-server.sh)
  and three unchanged R2.B receivers. [The script](check-go.sh) loads the
  real R1.A action and replaces only `rex.ui.pick` in the temporary config.
  The simulated choice is the fourth row, `face-4`. Allow about 20 seconds.
  The diagnostics for R2.19 and R2.22 are expected. Check for exit status 0.

| Case | Exercise | Expected observation |
| --- | --- | --- |
| R2.15 | Target the project receiver | The original `face-2` resource, **Example Serif · Project**. |
| R2.16 | Target the system receiver | The original `face-1` resource, **Example Serif · System**. |
| R2.17 | Add `-prefer face-3` | Local success, even with no working Rex executable. |
| R2.18 | Add `-prefer face-99` | Exactly one supervisor request. |
| R2.19 | Ask the receiver whose own preference is `face-99` | `*tool.InputRequired` retains the complete selection. The CLI reports `tool: input required for "font.body"`. |
| R2.20 | Repeat with `-fallback-picker` | One supervisor request and one picker invocation with the same question. |
| R2.21 | Enable fallback with a matching supervisor preference | Supervisor answers directly. No picker. |
| R2.22 | Reuse the full client ID after the supervisor has exited | Provider failure. No picker. |
| R2.23 | Return an unoffered ID | `tool.ErrInvalidAnswer`. No picker. |
| R2.24 | Send malformed or contradictory replies | `tool.ErrInvalidAnswer`. No picker. |
| R2.25 | Cancel after the child has read stdin | Go returns `context.Canceled` promptly. No picker. |
| R2.26 | Omit `-client` and rerun R1.B | The original picker and all R1.B cases still work. |

R2.23–R2.25 use the offline executable so the tests can force bad replies
and hold a call open. Cancellation stops the local wait. The test makes no
claim about stopping work already delivered to Lua. The live run prints its
temporary directory. Inspect `project.log`, `system.log`, `missing.log` and
`picker.log` before discarding it.

### Try the graphical fallback

Use your regular Rex server with the [R1.A action loaded](../r1/README.md#r11--load-and-discover-the-action)
and one eligible graphical client. Use two terminals on that server's
machine in `experiments/rex/r2`. Keep the receiver's log private because
the script prints request and connection details.

In **terminal 1**, start a supervisor whose preference is absent from the
fixture. Wait for `listening as tyse-r2-fallback`.

```sh
rex do ./receiver.lua label=tyse-r2-fallback prefer=face-99 --all --for 10m --fail-fast
```

In **terminal 2**, save its full client ID and build the caller.

```sh
client=$(rex client inspect tyse-r2-fallback --json | jq -er '.client.client_id')
testdir=$(mktemp -d)
go build -o "$testdir/fontfind" ../r1
"$testdir/fontfind" -client "${client:?check receiver ID}"
"$testdir/fontfind" -client "$client" -fallback-picker
```

The first call reports that input is required. The second should open
one picker. Select **Example Serif · Project** and expect `face-2  Example
Serif (Project)`. Repeat the last command and press Escape to check that
dismissal ends the interaction. Stop the receiver with Ctrl-C in terminal 1
and repeat the last command with the saved ID. Expect a provider error
without a prompt. If you loaded the picker just for this test, follow the
[R1 unload instructions](../r1/README.md#interpret-results-and-unload).

## What this establishes

The [Rex server API](https://www.superlogical.com/rex/docs/reference/api)
forwards a request to a client with no advertised actions. This lets us
test delivery separately from declaring actions through `client.keymap`.
The [Lua event handler](https://www.superlogical.com/rex/docs/automate/lua-events)
receives `event.action`, `event.args` and `event.call_id` directly.
It uses `rex.call("client.reply", ...)` on the receiving connection. A
separate CLI invocation would create a different connection.

A `joined` line alone only proves ordinary events arrive. If a call times
out, check for `request` first, then `replied`, then inspect the sender's
result. Registration of a handler alone cannot establish delivery because
Rex accepts unknown event names.

In R2.A the receiver answers unknown actions with `not_supported` and
rejects a missing or non-string message with `refused`. Neither advances
the counter. In R2.B Rex itself filters actions and checks the advertised
schema before delivery. R2.C uses both the client action and the native
action through the same Go adapter. The Lua supervisor owns its preferences
and the Go caller owns its resources throughout.
