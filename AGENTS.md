# AGENTS.md

## Project overview

This is "evo", a real-time evolution/organism simulation game. A Go backend runs one or more simulated worlds (grids of resources and organisms with genes) and streams state to clients over WebSockets. A Svelte 5 + TypeScript frontend renders the world with Pixi.js and lets a player view/control their organisms.

- `backend/` — Go WebSocket server and simulation engine. See `backend/AGENTS.md`.
- `frontend/` — Svelte 5 + Vite + Tailwind v4 client. See `frontend/AGENTS.md`.

## Build / lint / test

There is no root-level build; work happens independently in `backend/` and `frontend/`. See each subdirectory's AGENTS.md for its specific commands.

To run the full stack locally: start the backend server, then run the frontend dev server (it connects to the backend over WebSocket on `localhost:8080`).

## When stuck

If you're blocked, unsure about intended behavior, or facing a decision with real tradeoffs, don't guess — propose a short plan and ask clarifying questions before making changes.
