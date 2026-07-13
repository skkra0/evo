---
name: verify
description: Build, launch, and drive the evo sim (Go backend + Svelte frontend) to verify changes end-to-end.
---

# Verifying evo changes

## Launch

```sh
cd backend && go run .        # WebSocket server on localhost:8080, logs "starting server"
cd frontend && pnpm dev       # Vite on http://localhost:5173
```

Run both in the background; the frontend connects to the backend automatically ("Live" connection badge top-left).

## Flows worth driving (Playwright MCP)

- **Spawn dialog**: click "Spawn organism" → preset buttons, collapsible "Gene values" editor, X/Y spinbuttons. Setting X/Y shows the tile's nutrition/water and a "Terrain fit" panel (instant `habitatFit.ts` estimate: Water/Energy/Lifecycle labels) plus an async backend "Lineage success" prediction (`RunPredict` over WebSocket).
- **Simulation**: click "Release into the world", watch Tick / Population / Deaths / Avg lifespan in the header to confirm organisms live, reproduce, die.

## Gotchas

- Gene spinbuttons have no aria-label attribute; from `browser_evaluate`, `document.querySelectorAll('input[type=number]')` returns them in order: Metabolism, MaxHPGrowth, Aggression, Offspring, InitialResources, WaterPreference, Spawn X, Spawn Y.
- To set values from JS so Svelte bindings update, use the native value setter (`Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set`) then dispatch a bubbling `input` event.
- `frontend/src/lib/habitatFit.ts` duplicates backend formulas from `genes.go`/`organism.go` by hand — when sim formulas change, verify the Terrain fit labels still match hand-computed backend numbers.
