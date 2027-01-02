# O5 — TySE status in Rex

What does Rex receive from the flat O4.A reporter and the hierarchical O4.B
reporter? What does the Mac app show when a different tab has focus?

O5.A and O5.B below cover the terminal API and the native display.
**[O5.C — Observe and react in Lua](LUA.md)** follows the same runs with a
live Rex script. It includes four examples, 32 test cases and a comparison
with the CLI event stream.

[statusdemo](statusdemo/main.go) simulates a publication using ordinary
[tool operations](../../../tool/operation.go). It selects the existing
[flat](../../../tool/osc7501/reporter.go) or [tree](../../../tool/osc7501/tree.go)
reporter, or runs the same workflow with reporting disabled. It creates no PDF
and reads no fonts. The command writes plain checkpoint labels to stdout and
OSC 7501 to terminal-connected stderr. The labels help locate each step.
An indicator in the tab header, a record returned by Rex and an event from
Rex are three different observations.

## Quick start

Run these commands from the module root. Use Go 1.25 or newer, a Unix shell,
`jq` and the Rex CLI. The scripts look for `rex` on `PATH` and then in the
standard Mac application bundle.

```sh
go test ./experiments/rex/o5/statusdemo
sh experiments/rex/o5/check.sh
sh experiments/rex/o5/check-lua.sh
```

The Go tests need no Rex installation. Each integration check runs a real
Rex server and terminal emulator with a private Unix socket, temporary home,
empty configuration and restoration disabled. It starts no graphical client.
It stops its subscriber and server on exit, leaving the printed log directory
for inspection. It never uses an existing session. A sandbox that prohibits
Unix socket binding must allow the check to run locally.

Expect eight `PASS` lines per script. Use `sh experiments/rex/o5/check.sh flat` for the
control and four flat runs, or `sh experiments/rex/o5/check.sh tree` for
two publication outcomes and the sibling test. `check-lua.sh` accepts the
same arguments. The complete run exercises
the same two terminal blocks across repeated invocations.

| Mode | Scenario | Outcomes | Purpose |
| --- | --- | --- | --- |
| off | publication | success | Baseline in a fresh terminal |
| flat | publication | success, failed, cancelled, timeout | Default record, transitions and return to prompt |
| tree | publication | success, failed | Ownership of `book`, nested progress, fallback and cleanup |
| tree | siblings | success | Independent progress and late child updates |

## Conduct the graphical experiment

Use a dedicated Rex session with a **Typesetting** tab and an **Observer**
tab. The Observer tab can be split to show snapshots and events side by side.
Use a fresh Typesetting tab for each mode, then reuse it for repetitions
within that mode. The flat and named records have different lifetimes.
The tree reporter clears the `book` branch on startup, so reserve that branch
for this demo. No Lua actions, changes to `init.lua` or Remote Control are
needed.

1. In the Typesetting tab, starting at the module root, build once and print
   the two commands for observing this tab. The helper loads the CLI path.

   ```sh
   cd experiments/rex/o5
   . ./rex.sh
   demo="$(mktemp -d /tmp/tyse-o5-demo.XXXXXXXX)/statusdemo"
   go build -o "$demo" ./statusdemo
   rex block inspect "$REX_BLOCK" --json |
     jq -r '"sh watch.sh \(.session_id) \(.block.block_id)",
            "sh watch.sh \(.session_id) \(.block.block_id) --events"'
   ```

   Keep this shell open. The printed commands use full IDs. If `REX_BLOCK`
   is unavailable, use `rex whoami --json` and `rex block ls --json` to identify
   the intended terminal. Repeat step 1 in each new Typesetting tab.

2. In each Observer pane, change to `experiments/rex/o5` in the same checkout.
   Run the first printed command in one pane and the second in the other.
   Start the event stream before launching the demo. The stream sees future
   changes. The first command shows the current records, even if started late.
   Stop either watcher with Control-C in its own pane.

3. Back in the Typesetting tab, run **one** of the commands below. Quickly
   switch to Observer. A0 gives you time to switch before the first report.
   In each run, compare the inactive tab header with the current snapshot.
   Inspect the session picker from another session while the test runs.

   ```sh
   "$demo" --mode=off
   "$demo" --mode=flat
   "$demo" --mode=tree
   "$demo" --mode=tree --scenario=siblings --delay=10s
   ```

4. Repeat with the outcomes you want to compare. For each run, leave the
   reporting tab unfocused through A10 and the subsequent shell prompt.
   Observe the indicator, return to that tab without typing, then press a
   harmless key such as Return. Check the observer again after each action.
   Use separate runs to compare staying focused, switching sessions and
   leaving Rex in the background.

   ```sh
   "$demo" --mode=flat --outcome=failed
   "$demo" --mode=flat --outcome=cancelled
   "$demo" --mode=flat --outcome=timeout
   "$demo" --mode=tree --outcome=failed
   ```

The default delay is five seconds per checkpoint, about 85 seconds for a
publication. Use `--delay=1s` for a quick pass or `--delay=12s` for close
inspection. The final state is held for one interval before exit. Success
returns 0, failure 1, simulated cancellation 130 and simulated timeout 124.
A demo or configuration error returns 2. Use `--outcome=cancelled` to exercise
the reporter. Interrupting the process externally may bypass `Finish`.

### Inspect a single terminal

[watch.sh](watch.sh) accepts the full session and terminal block IDs. It
polls once per second by default. In the commands below, `session` and `block`
stand for the two IDs printed in step 1.

```sh
sh watch.sh "$session" "$block"           # current table, refreshed
sh watch.sh "$session" "$block" --once    # one table
sh watch.sh "$session" "$block" --json    # one complete Rex response
sh watch.sh "$session" "$block" --events  # filtered JSON lines
```

The script checks for the `program_status` method before querying it.
Event mode unwraps the session and block envelopes, checks both IDs and the
terminal creator, and selects only `program_status_changed` and
`program_status_removed`. A polling display can miss a short-lived record.
Compare the event stream before concluding that Rex missed it.

To inspect the raw responses directly, use the Rex CLI.

```sh
rex block inspect -s "$session" "$block" --json
rex block call -s "$session" -b "$block" program_status
rex events -s "$session" --json
```

The last command includes unrelated events in that session. Prefer the
filtered watcher for a shared workspace. The intended transport is a real
terminal. Capturing the demo's stderr in a subprocess pipe bypasses the
terminal emulator. Flat and tree modes reject regular files and pipes on
stderr. The default mode is `off`.

## Checkpoints and test cases

Checkpoint labels mark the workflow. Case numbers refer to the questions
being tested. The publication sequence is identical across modes. In flat
mode the B checkpoints have no separate child records. A11 means the shell
prompt after exit, so the demo itself prints through A10.

| Checkpoint | Expected observation |
| --- | --- |
| A0 | Before the reporter starts. A previous command's final record may still be present. |
| A1 | `Building book` is working. Flat uses the default record. Tree uses `book`. |
| A2, A3, A4 | `Preparing HTML` first has no percentage, then 25% and 50%. |
| B2 | Tree retains the successful `book/1` preparation while the root works. |
| A5 | `Discovering fonts` replaces the percentage. |
| B3 | `book/2` is typesetting and `book/2/1` is resolving fonts. Four records in total. |
| B4 | Six records. `book/2/1/1` failed, `book/2/1/2` is working and the root is still working. |
| B5 | Successful fallback. Both lookup records disappear. `book/2/1` is done. |
| A6 | `Discovering fonts — 147 fonts`, with no percentage. |
| A7, B6 | Painting starts. At B6 only `book/2` has 42%. Its title remains `Typesetting`. |
| A8, A9 | 100% still means working. `Writing PDF` removes the percentage. |
| B7 | `book/2` is done, its descendants are gone and `book/3` validates the PDF. |
| A10, A11 | Only the final root remains. Inspect both before exit and after the prompt. Rex may retire `idle` on return to the prompt. |

In the sibling scenario, A0 and A1 are followed by S1–S5 and A10.
Two children named `Typesetting` have distinct IDs. S1 shows 25% and 75%,
S2 shows 35% and 75%, S3 shows 35% and 80%, and S4 changes only the
parent message to `Comparing proofs`. S5 finishes the parent early.
A10 follows late child reports. Only the completed parent should remain.

### O5.A — Flat status

The script checks the API side of these cases. Record the corresponding
native appearance separately. O5.A.13 requires the graphical client.

| Case | Stimulus | What to check |
| --- | --- | --- |
| O5.A.1 | Off in a fresh terminal | No OSC status or status events. Note ordinary activity indicators. |
| O5.A.2 | A1 | One default record. Check the unfocused tab. |
| O5.A.3 | A2 | Phase text replaces the operation name in the message. |
| O5.A.4 | A3–A4 | Check 25% and 50% in the API and look for a visible percentage. |
| O5.A.5 | A5 | Previous progress is absent. |
| O5.A.6 | A6 | The count and Unicode dash survive decoding. |
| O5.A.7 | A8 | 100% still has state `working`. |
| O5.A.8 | Successful A10 | `done` with completion text. |
| O5.A.9 | Failed A10 | `error` with failure text. |
| O5.A.10 | Cancelled A10 | `idle` with cancellation text. |
| O5.A.11 | Timeout A10 | `error` with timeout text. |
| O5.A.12 | A11 | Compare the stored record and indicator with A10. |
| O5.A.13 | Refocus, then type | Check dismissal of the indicator and removal of the record separately. |
| O5.A.14 | Repeat in the same terminal | The next A1 replaces the previous result. |

### O5.B — Hierarchical status

| Case | Stimulus | What to check |
| --- | --- | --- |
| O5.B.1 | A1 | Compare the named root with the flat default record. |
| O5.B.2 | B3 | Parent and active child can be queried independently. |
| O5.B.3 | B2 | Completed preparation coexists with the working root. |
| O5.B.4 | B3 | The grandchild keeps its full path. |
| O5.B.5 | B6 | Compare the renderer's title and current activity. |
| O5.B.6 | B4 | Does a recoverable failure trigger a session-wide indication? |
| O5.B.7 | B5 | Check the removal events and whether the indication clears. |
| O5.B.8 | B6 | Does nested progress affect the tab header? |
| O5.B.9 | S1–S4 | Does the displayed activity follow the latest update, a leaf or the root? |
| O5.B.10 | S1 | Identical titles have different IDs and independent progress. |
| O5.B.11 | B7 | Finishing the renderer retires only its descendants. |
| O5.B.12 | Successful A10 | Only `book` remains, with state `done`. |
| O5.B.13 | Failed A10 | Validation failure leaves only `book` in `error`. |
| O5.B.14 | Repeat in the same terminal | A previous `book` is cleared before the new root appears. |
| O5.B.15 | S5 to A10 | Late child observations cannot revive the retired records. |

### Native observation sheet

Record the Rex app and server versions, platform, mode, outcome and delay.
Note what appears, when it changes, and whether the inspector agrees.
An empty cell here means the graphical check is still open.

| Surface or transition | Off | Flat | Tree |
| --- | --- | --- | --- |
| Focused tab | | | |
| Unfocused tab spinner | | | |
| Percentage, phase text, title | | | |
| Grouping and sibling priority | — | — | |
| Child completion, error and recovery | — | — | |
| Session picker after switching sessions | | | |
| Rex in the background | | | |
| Final failure versus success | | | |
| Return to shell prompt | | | |
| Refocus before typing | | | |
| First key after refocus | | | |

## What the automated run established

With the bundled Rex 1.0.1 CLI and server, API revision 31, on macOS, the
eight runs passed without a graphical client. The server returned the default
record without an `id` field and used an empty ID in its change events. It
retained all six records at B4, including the failed lookup alongside the
working root. At B6 only the renderer carried 42%. The successful tree run
on a fresh terminal produced 26 changes and six removals. The next tree run
also removed the previous root. The final `done`, `error` and, on this
version, `idle` records survived the prompt. Event replay agreed with the
final query. These observations establish reception and storage. The native
display and dismissal behaviour require the separate checks above.

### Reading a run directory

[check.sh](check.sh) creates an interactive `/bin/sh` with a controlled
prompt that announces OSC 133 A. It subscribes before sending each command.
At each checkpoint the demo waits up to 30 seconds for a private release
file. The driver waits for the plain marker in the terminal, queries
`program_status` and releases that checkpoint. No keystroke is needed while
the demo is running. It verifies the command's actual exit code independently.

The top level contains the CLI version, block and session IDs, advertised
terminal methods and server log. Each run has its own subdirectory.

| File | Contents |
| --- | --- |
| `A0.json` through `A11.json`, `B*.json` or `S*.json` | Complete status responses at the applicable checkpoints |
| `events.jsonl` | Raw, session-scoped CLI events |
| `status.jsonl` | Status changes and removals for the selected block |
| `screen` | Terminal text including markers, exit status and prompt |
| `watch.txt` | One watcher snapshot at B6 for publication runs |
| `events.err` | Subscriber diagnostics. `Error: interrupted` is normal when the driver stops the stream. |

[expect.jq](expect.jq) compares IDs, application, title, state, message and
progress with the expected records. [verify-events.jq](verify-events.jq)
checks significant transitions and removals and replays the filtered stream
from A0 to compare with A11. It ignores timestamps and foreground process
metadata. The temporary directory can be discarded after inspection.

See the [Program Status Protocol](https://www.superlogical.com/rex/docs/build/program-status),
[Rex terminal methods](https://www.superlogical.com/rex/docs/reference/lua)
and [event envelopes](https://www.superlogical.com/rex/docs/reference/events).
