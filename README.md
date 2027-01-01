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
