# TySE Shell Integration

… targeting Rex as a first candidate

The [interaction design](doc/tool-interaction-design.md) describes how tools
can delegate questions to their callers. Experiment D1 implements local
delegation in [`tool`](tool) using only the Go standard library.

Experiment D2 connects two interactors over an in-memory stream. The
[`tool/stream` examples](tool/stream/example_test.go) show plain JSON and
JSON-RPC 2.0 delegation. Both formats use the same Go API.

Run `go test -race ./...` with Go 1.25 or later to exercise the
[local](tool/interaction_test.go) and [stream](tool/stream/peer_test.go)
tests, [framing checks](tool/stream/framing_test.go) and runnable examples.

[Experiment R1](experiments/rex/r1/README.md) uses a Rex Lua action to
choose among fictional fonts. R1.A covers loading and exercising the action.
[R1.B](experiments/rex/r1/README.md#r1b--run-the-go-caller) connects it to
`tool.Choose` and tests project preferences, selection and cancellation.
The Go tests run without Rex.

[Experiment R2](experiments/rex/r2/README.md) sends directed requests to a
running Lua script. R2.A tests delivery and replies. R2.B advertises
`tyse.font.select` and asks two receivers with different preferences to
choose from the same list. Run `sh experiments/rex/r2/check.sh` with Rex
and `jq` to exercise both on a disposable server.
