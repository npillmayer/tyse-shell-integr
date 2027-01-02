# O5.C — Observe TySE status and react in Rex Lua

**Can a Lua script react to either OSC 7501 reporter while TySE runs
independently?** Yes. On macOS with Rex 1.0.1, API revision 31, the script
received status changes and removals from the selected terminal. Its records
agreed with independent CLI queries at every checkpoint in eight runs.

One distinction matters for orchestration. At B4 a project font lookup
failed. Lua could see that failure while the build was still working. At B5
the lookup disappeared after a successful fallback. Only a later change of
the **root** to `done` produced `build_completed`. A script that treated
every error as a build failure would have reported the wrong result.

```text
statusdemo ── OSC 7501 on terminal stderr ──► Rex terminal block
                                               ├─ program_status query
                                               ├─ change and removal events
                                               │     └─ observe.lua → JSON lines
                                               └─ independent CLI observer for comparison
```

[observe.lua](observe.lua) runs as a standalone `rex do` client. It can
attach before or during a build. It never starts, pauses or replies to the
producer. Its reactions are JSON lines on its own stdout. The experiment
opens no previewer, sends no notifications and requires no configuration
changes. [O5.A/B](README.md) covers the separate question of native display.

## Run the automated experiment

From the module root, use a Unix shell, Go 1.25 or newer, `jq` and Rex.
[rex.sh](rex.sh) also finds the CLI in the standard Mac app bundle.

```sh
sh experiments/rex/o5/check-lua.sh
```

Expect eight `PASS` lines and exit status 0. Append `flat` for the off
control and four flat outcomes, or `tree` for two nested publications and
the sibling scenario. Each line covers a run with several assertions.
The [case list](#test-cases) maps them to the questions being tested.

[check-lua.sh](check-lua.sh) uses the [same harness](harness.sh) as O5.A/B.
It creates a temporary home, an empty configuration, a private Rex server
and real terminal blocks. It shuts down its clients and server on exit.
It needs permission to bind a local Unix socket. It leaves the log directory
printed at startup. No existing session or graphical client is needed.

## Four examples in Rex

### Prepare two tabs

Use a dedicated Rex session with a **Typesetting** tab and an **Observer**
tab. In Typesetting, from the module root, build the existing simulation
and print a pair of shell assignments.

```sh
cd experiments/rex/o5
. ./rex.sh
demo="$(mktemp -d /tmp/tyse-o5-demo.XXXXXXXX)/statusdemo"
go build -o "$demo" ./statusdemo
rex block inspect "$REX_BLOCK" --json |
  jq -r '"session=\(.session_id)\nblock=\(.block.block_id)"'
```

If `REX_BLOCK` is unavailable, identify the terminal with `rex whoami --json`
and `rex block ls --json`. Use the full `session:…` and `block:…` IDs.
In **each Observer pane**, run the following from the module root and paste
the two assignments from Typesetting.

```sh
cd experiments/rex/o5
. ./rex.sh
```

Keep Typesetting open. Use a fresh Typesetting tab and repeat the preparation
when switching from flat to tree. The tree reporter owns and clears the
`book` branch. Leave the demo's stderr connected to the terminal. It emits
simulated publication status and creates no PDF.

Run each observer in the foreground. Stop it with Control-C **in its own
pane**, or let `--for` expire. Except in example 3, start the observer first.
If you run trace or both mode without a filter, wait for the initial snapshot.
The filters below hide it. The automated check verifies the event subscription
before it starts the demo.

### 1. Follow one flat publication

In Observer, select the terminal's default record by omitting `root`.
The default mode prints reactions only, so it starts out quiet.

```sh
rex do -s "$session" ./observe.lua "target=$block" --fail-fast --for 3m |
  jq --unbuffered -c '[.reaction, .msg, .progress]'
```

In Typesetting, run the following commands in order.

```sh
"$demo" --mode=flat --delay=1s
"$demo" --mode=flat --outcome=cancelled --delay=1s
```

An excerpt from the first run shows how the phase change clears progress.

```jsonl
["build_progress","Preparing HTML",50]
["build_activity","Discovering fonts",null]
["build_activity","Discovering fonts — 147 fonts",null]
```

Look for `build_progress` at 100%, then `Writing PDF`, then one
`build_completed`. The next run starts afresh and ends with `build_idle`.
Substitute `--outcome=failed` or `--outcome=timeout` to see `build_failed`.

### 2. Distinguish a failed operation from a failed build

In Observer, follow `book` and its descendants. `mode=both` interleaves Rex
records and derived reactions. The filter keeps just three reactions.

```sh
rex do -s "$session" ./observe.lua "target=$block" root=book mode=both --fail-fast --for 3m |
  jq --unbuffered -c 'select(.reaction=="operation_failed" or
      .reaction=="operation_retired" or .reaction=="build_completed") |
      [.reaction, .id, .failed_children]'
```

In Typesetting, run a successful publication.

```sh
"$demo" --mode=tree --delay=2s
```

Expect these three lines. Remove the pipe and the `jq` command to compare
each reaction with the change or removal that caused it.

```jsonl
["operation_failed","book/2/1/1",1]
["operation_retired","book/2/1/1",0]
["build_completed","book",0]
```

A retirement means Rex removed a previously failed descendant. It cannot
tell us why. Here the demo and the resolver's `done` record establish recovery.

### 3. Join during fallback and restart while painting

Start in **Typesetting** this time. Prepare the Observer command before
the demo reaches B4.

```sh
"$demo" --mode=tree --delay=10s
```

When the demo prints `O5 B4`, run this in Observer.

```sh
rex do -s "$session" ./observe.lua "target=$block" root=book mode=both --fail-fast --for 4m
```

The first line is a `snapshot` with six records, three working descendants
and one failed descendant. It produces no retrospective `operation_failed`.
Wait for `operation_retired` at B5. Stop the observer, then run the same
command at B6. The new snapshot contains `book/2` at 42%. The observer
can still see the final `build_completed` without having seen `build_started`.
Attach again during A10 to see the completed root without a second completion
reaction. Use the automated check for exact timing.

### 4. Give two observers different jobs

Split Observer into two panes. In the first, trace updates for two children
that have the same title. The filter selects their measured progress.

```sh
rex do -s "$session" ./observe.lua "target=$block" root=book mode=trace --fail-fast --for 3m |
  jq --unbuffered -c 'select(.record.progress != null) |
      [.id, .record.title, .record.progress]'
```

In the second, show only the build's outcome.

```sh
rex do -s "$session" ./observe.lua "target=$block" root=book --fail-fast --for 3m |
  jq --unbuffered -c 'select(.id=="book" and
      (.reaction=="build_completed" or .reaction=="build_failed" or .reaction=="build_idle")) |
      [.reaction, .msg]'
```

In Typesetting, start the sibling scenario.

```sh
"$demo" --mode=tree --scenario=siblings --delay=3s
```

The first pane follows `book/1` from 25% to 35% and `book/2` from 75% to
80%. Both have the title `Typesetting`. The second prints only
`["build_completed","Building book completed"]` when the parent finishes
early. Later child updates cannot reopen the build. Repeat and interrupt
the first pane at S2. The second should still report completion.


## How Lua interprets a report

| Script argument | Meaning |
| --- | --- |
| `target=block:…` | Required full terminal block ID in the session selected by `-s`. |
| `app=tyse-hugo` | Default application filter. |
| `root=book` | Select `book` and IDs beginning with `book/`. Omit for the flat default record with ID `""`. |
| `mode=reactions` | Default. Emit decisions derived from live transitions. |
| `mode=trace` | Emit the initial snapshot and subsequent changes and removals. |
| `mode=both` | Include both kinds of output in callback order. |

The script registers [Lua event handlers](https://www.superlogical.com/rex/docs/automate/lua-events)
for `terminal.program_status_changed` and `terminal.program_status_removed`.
It uses [rex.block.call](https://www.superlogical.com/rex/docs/reference/lua)
with the explicit target to read `program_status` once. A session subscription
can see other terminals. The handlers check the source session and block,
then keep records for the selected application and branch.

* A snapshot seeds the table silently. A flat snapshot can omit `id`.
  The observer normalizes that ID to `""` to match the events.
* A change replaces the entire previous status for that ID. A missing
  `progress` clears the previous percentage. A removal deletes every known
  ID in the event. The script never parses the human-readable message to
  infer a state.
* A transition to `working`, `done`, `error` or `idle` yields `started`,
  `completed`, `failed` or `idle`. The prefix is `build_` for the root and
  `operation_` for a descendant. Measured changes produce `progress`.
  A new activity without a percentage produces `activity`. Removing a failed
  descendant produces `operation_retired`.
* `active_children` and `failed_children` count all working and failed
  descendants, including grandchildren. `latest` identifies the most recent
  changed record while it remains present. A snapshot provides no ordering.
  Every line identifies the session and block.

These are status observations. Both a timeout and a failure yield `error`.
An `idle` record alone cannot prove cancellation. No status proves that a
particular PDF exists or that the process exited successfully. The observer
has no durable history. Snapshot and subscription are separate operations.
An update during attachment could be missed. The late-join tests hold the
producer still to test reconstruction independently of that race.

## Test cases

The [checkpoint descriptions](README.md#checkpoints-and-test-cases) give
the expected status at each step. The driver gates the existing demo at
each marker, checks a CLI snapshot against [expect.jq](expect.jq), then checks
Lua's table against that snapshot. For the test only, `probe=true` exposes
the table when a `client_connected` callback runs. A separate client connects
after each checkpoint. The driver requires a fresh callback before comparing
state. Probes never query the terminal for the observer.

| Case | Stimulus | Required observation |
| --- | --- | --- |
| O5.C.1 | Start a listener and connect a control client | Lua receives a live callback with a client ID. |
| O5.C.2 | Off in a fresh terminal | No status trace or reaction. |
| O5.C.3 | Flat A1 | Working default record, normalized ID `""`. |
| O5.C.4 | A2 | Decoded `Preparing HTML` activity. |
| O5.C.5 | A3–A4 | Progress changes to 25% and 50%. |
| O5.C.6 | A5 | `Discovering fonts` has no stale percentage. |
| O5.C.7 | A6 | The Unicode dash and count of 147 fonts survive. |
| O5.C.8 | Run the same app in a second terminal | Its completed record reaches neither the target's trace nor a fresh target snapshot. |
| O5.C.9 | Tree A1 | Named root `book` starts. |
| O5.C.10 | B3 | Distinct `book/2` and `book/2/1` records. |
| O5.C.11 | B4 | Six records. A wrong application or partial root `boo` matches none. |
| O5.C.12 | B5 | Remove both lookup children, retain the completed resolver. |
| O5.C.13 | B6 | Only the renderer has 42%. |
| O5.C.14 | B7 | The renderer finishes and loses its descendants. The validator starts. |
| O5.C.15 | S1–S4 | Same-title siblings advance independently. A later parent update keeps both. |
| O5.C.16 | S5 and A10 | Early parent completion retires both children permanently for this run. |
| O5.C.17 | Repeated working changes | Exactly one `build_started` per publication. |
| O5.C.18 | Project lookup fails | `operation_failed` and later `operation_retired`, with no build failure at B4. |
| O5.C.19 | Preparation completes | `operation_completed` leaves the build working. |
| O5.C.20 | A8–A9 | 100% is still working. Writing the PDF clears progress. |
| O5.C.21 | Success | Exactly one `build_completed`. |
| O5.C.22 | Failure | Exactly one `build_failed` for the root. |
| O5.C.23 | Timeout | `build_failed` with timeout text. |
| O5.C.24 | Cancellation | `build_idle` with cancellation text. |
| O5.C.25 | Reuse the same listener for another run | Independent start and outcome, no stale child state. |
| O5.C.26 | Attach at B4 | Snapshot includes the failure without replaying it. Live recovery follows. |
| O5.C.27 | Attach at A10 | Snapshot includes `done` without a new completion reaction. |
| O5.C.28 | Restart at B6 | Reconstruct progress and observe completion without inventing a start. |
| O5.C.29 | Compare independent streams | Ordered changes, removals, reasons and status fields agree with the CLI. |
| O5.C.30 | A11 | Lua and the terminal agree after the shell prompt returns. |
| O5.C.31 | Stop the late listener at B5 | The demo continues to the expected outcome and exit code. |
| O5.C.32 | Concurrent listeners | Trace-only and combined observers agree. Reactions-only and combined observers also agree on siblings. |

## Inspect a run

Set `logs` to the directory printed by the driver. These commands show the
late snapshot, the primary observer's decisions and Rex's independent
status events for a successful tree run.

```sh
jq 'select(.kind=="snapshot")' "$logs/late.jsonl"
jq -c 'select(.kind=="reaction") | [.id,.reaction,.progress]' \
  "$logs/tree-success-publication/lua.jsonl"
jq -c '[.event,.id,.ids,.reason]' "$logs/tree-success-publication/status.jsonl"
```

The top-level `flat.jsonl`, `tree.jsonl` and other listener logs include
the test probes. The per-run `lua.jsonl` leaves probes out.
[verify-lua.jq](verify-lua.jq) compares this trace with the CLI stream
after filtering [Rex's event envelopes](https://www.superlogical.com/rex/docs/reference/events).
It ignores clocks and process metadata. [verify-events.jq](verify-events.jq)
also replays the CLI stream from A0 to A11. See the [run directory
guide](README.md#reading-a-run-directory) for the other files.
