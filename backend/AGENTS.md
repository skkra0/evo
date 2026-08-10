# AGENTS.md

## Project overview

Go backend for the "evo" simulation. Simulation code lives in `sim/`; `cmd/server` is the WebSocket server and `cmd/bandwidth` measures per-player wire cost. Each `World` runs its own tick loop simulating organisms (`organism.go`, `genes.go`) and terrain/resources (`terrain.go`, `update.go`), and exposes state over a WebSocket per player (`handler.go`, `update.go`, `join.go`). Shared world state is broadcast as binary keyframes and deltas (`binary_codec.go`); predict/follow replies stay JSON.

Players are identified by a signed resume token (`session.go`) so a reconnecting client reclaims its organisms. A disconnected player's lineage is reclaimed after `GracePeriodTicks` (`world.go`).

Module: `github.com/skkra0/evo` (Go 1.25).

## Build / lint / test

```sh
go build ./...        # build
go vet ./...           # lint
go test ./...          # run all tests
go test ./... -run TestName -v   # run a single test verbosely
go run ./cmd/server    # run the server (listens on localhost:8080)
go run ./cmd/server -ideal   # maxed resources everywhere: population hits carrying capacity in seconds
```

`-ideal` (plus `-worlds`, `-width`, `-height`) exists for driving the app by hand — it's the quickest way to get a large population when verifying population-dependent UI. Set `EVO_SESSION_KEY` to keep resume tokens valid across a restart; without it a fresh key is generated per boot, so every reconnect after a restart is a new player.

There's no separate linter config beyond `go vet`; keep code `gofmt`-formatted (`gofmt -l .` to check).

## When stuck

If you're blocked, unsure about intended simulation behavior, or facing a decision with real tradeoffs, don't guess — propose a short plan and ask clarifying questions before making changes.
