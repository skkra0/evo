# evo

A real-time evolution/organism simulation game. A Go backend runs one or more simulated worlds (grids of resources and organisms) and streams state to clients over WebSockets. A Svelte 5 + TypeScript frontend renders the world with Pixi.js and lets a player view/control their organisms.

- `backend/` — Go WebSocket server and simulation engine.
- `frontend/` — Svelte 5 client.

## Running locally

Start the backend server, then run the frontend dev server.

### Backend

```sh
cd backend
go run ./cmd/server            # run the server (listens on localhost:8080)
go run ./cmd/server -ideal     # -ideal flag creates a map with only max-resource tiles, useful for testing
```

Set `EVO_SESSION_KEY` to keep resume tokens valid across a restart; without it a fresh key is generated per boot, so every reconnect after a restart is treated as a new player.

```sh
go build ./...                    # build
go vet ./...                      # lint
go test ./...                     # run all tests
go test ./... -run TestName -v    # run a single test verbosely
gofmt -l .                        # check formatting
```

### Frontend

```sh
cd frontend
pnpm install       # install deps
pnpm dev           # start dev server (Vite, connects to backend on localhost:8080)
pnpm build         # production build
pnpm preview       # preview production build
pnpm check         # type-check with svelte-check
```

