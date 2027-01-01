# TySE Shell Integration

Start with [Orchestrating the TySE toolchain](doc/toolchain-design.md).
It explains how the tools cooperate in a shell, what an optional Rex
workspace can add and what the experiments established.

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

[R2.C](experiments/rex/r2/README.md#r2c-go-delegation) extends the R1.B
Go caller with a running project supervisor and an optional native picker.
Run `sh experiments/rex/r2/check-go.sh` to test the chain without a GUI.

[Experiment R3](experiments/rex/r3/README.md) runs a mock Hugo adapter and
the Go font finder from Rex Lua. R3.A passes the preferred ID to the child.
[R3.B](experiments/rex/r3/README.md#r3b-supervised-workflow) lets the same
Lua script answer its running child's selection request. Run
`sh experiments/rex/r3/check.sh supervised` for the ten R3.B cases or
omit `supervised` for all 17.
