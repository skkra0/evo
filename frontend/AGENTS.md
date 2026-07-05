# AGENTS.md

## Project overview

Frontend client for the "evo" simulation. Built with Svelte 5, TypeScript, Vite, and Tailwind v4; renders the simulated world with Pixi.js (`view.ts`, `grid.ts`, `organisms.ts`) and connects to the Go backend over a WebSocket (`src/lib/ws.ts`). UI components live under `src/lib/components`, shared state in `src/lib/store.svelte.ts`.

Package manager: pnpm.

## Build / lint / test

```sh
pnpm install       # install deps
pnpm dev           # start dev server (Vite, connects to backend on localhost:8080)
pnpm build         # production build
pnpm preview       # preview production build
pnpm check         # type-check with svelte-check (acts as lint/typecheck gate)
```

There is no dedicated test suite or ESLint config in this project currently — treat `pnpm check` as the correctness gate before considering a change done.

## When stuck

If you're blocked, unsure about intended UI/UX behavior, or facing a decision with real tradeoffs, don't guess — propose a short plan and ask clarifying questions before making changes.
