<script lang="ts">
  import { game } from "$lib/store.svelte";

  const W = 224;
  const H = 44;
  const PAD = 3;

  let hoverIdx: number | null = $state(null);

  const history = $derived(game.populationHistory);
  const max = $derived(Math.max(1, ...history.map((h) => h.count)));
  const pts = $derived(
    history.map((h, i) => ({
      x: PAD + (i / Math.max(1, history.length - 1)) * (W - PAD * 2),
      y: H - PAD - (h.count / max) * (H - PAD * 2),
    })),
  );
  const path = $derived(
    pts.map((p, i) => `${i ? "L" : "M"}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(" "),
  );

  const shown = $derived(
    hoverIdx !== null ? history[hoverIdx] : history[history.length - 1],
  );

  const onMove = (e: PointerEvent) => {
    if (history.length < 2) return;
    const rect = (e.currentTarget as SVGSVGElement).getBoundingClientRect();
    const x = ((e.clientX - rect.left) / rect.width) * W;
    const i = Math.round(((x - PAD) / (W - PAD * 2)) * (history.length - 1));
    hoverIdx = Math.min(history.length - 1, Math.max(0, i));
  };
</script>

<div class="flex flex-col gap-1">
  <div class="flex items-baseline justify-between">
    <span class="text-2xs tracking-wide text-ink-muted uppercase">Population</span>
    {#if shown}
      <span class="font-mono text-xs text-ink-secondary">
        tick {shown.tick} · {shown.count}
      </span>
    {/if}
  </div>

  {#if history.length < 2}
    <div class="flex h-11 items-center justify-center rounded-control bg-surface-0/40 text-2xs text-ink-muted">
      collecting data…
    </div>
  {:else}
    <svg
      viewBox="0 0 {W} {H}"
      width={W}
      height={H}
      class="cursor-crosshair rounded-control bg-surface-0/40"
      role="img"
      aria-label="Population over recent ticks"
      onpointermove={onMove}
      onpointerleave={() => (hoverIdx = null)}
    >
      <title>Population over recent ticks</title>
      <line
        x1={PAD}
        y1={H - PAD}
        x2={W - PAD}
        y2={H - PAD}
        stroke="oklch(1 0 0 / 0.12)"
        stroke-width="1"
      />
      <path d={path} fill="none" stroke="var(--color-accent)" stroke-width="2" stroke-linejoin="round" />
      {#if hoverIdx !== null && pts[hoverIdx]}
        <line
          x1={pts[hoverIdx].x}
          y1={PAD}
          x2={pts[hoverIdx].x}
          y2={H - PAD}
          stroke="oklch(1 0 0 / 0.25)"
          stroke-width="1"
        />
        <circle
          cx={pts[hoverIdx].x}
          cy={pts[hoverIdx].y}
          r="3.5"
          fill="var(--color-accent)"
          stroke="var(--color-surface-1)"
          stroke-width="2"
        />
      {/if}
    </svg>
  {/if}
</div>
