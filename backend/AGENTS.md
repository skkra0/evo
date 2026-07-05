# AGENTS.md

## Project overview

Go backend for the "evo" simulation. Each `World` runs its own tick loop simulating organisms (`organism.go`, `genes.go`), terrain/resources (`terrain.go`, `update.go`), and exposes state over a WebSocket per player (`server.go`, `handler.go`, `join.go`). Player views are serialized to JSON and pushed to connected clients.

Module: `github.com/skkra0/evo` (Go 1.25).

## Build / lint / test

```sh
go build ./...        # build
go vet ./...           # lint
go test ./...          # run all tests
go test ./... -run TestName -v   # run a single test verbosely
go run .               # run the server (listens on localhost:8080)
```

There's no separate linter config beyond `go vet`; keep code `gofmt`-formatted (`gofmt -l .` to check).

## When stuck

If you're blocked, unsure about intended simulation behavior, or facing a decision with real tradeoffs, don't guess — propose a short plan and ask clarifying questions before making changes.
