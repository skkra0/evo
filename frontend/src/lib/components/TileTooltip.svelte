<script lang="ts">
  import { game } from "$lib/store.svelte";
  import { fmt } from "$lib/utils";
  import { RESOURCE_MAX, NUTRITION_COLOR, WATER_COLOR } from "$lib/palette";

  const OFFSET = 14;
  // Suppressed while the organism popup is open — it already shows tile info.
  const hover = $derived(game.follow.status !== "idle" ? null : game.hover);

  let width = $state(0);
  let height = $state(0);

  // Flip to the other side of the cursor when the default placement would
  // run past the viewport edge.
  const left = $derived(
    hover
      ? hover.clientX + OFFSET + width > window.innerWidth
        ? hover.clientX - OFFSET - width
        : hover.clientX + OFFSET
      : 0,
  );
  const top = $derived(
    hover
      ? hover.clientY + OFFSET + height > window.innerHeight
        ? hover.clientY - OFFSET - height
        : hover.clientY + OFFSET
      : 0,
  );
</script>

{#snippet mini(label: string, value: number, color: string)}
  <div class="flex items-center gap-2">
    <span class="w-14 shrink-0 text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <div class="h-1 w-16 overflow-hidden rounded-full bg-surface-3">
      <div
        class="h-full rounded-full"
        style="width: {Math.min(100, Math.max(0, (value / RESOURCE_MAX) * 100))}%; background: {color}"
      ></div>
    </div>
    <span class="w-8 shrink-0 text-right font-mono text-2xs text-ink">{fmt(value)}</span>
  </div>
{/snippet}

{#if hover}
  <div
    class="panel pointer-events-none fixed z-30 flex flex-col gap-1 px-3 py-2"
    style="left: {left}px; top: {top}px"
    bind:clientWidth={width}
    bind:clientHeight={height}
  >
    <span class="font-mono text-2xs text-ink-secondary">({hover.col}, {hover.row})</span>
    {@render mini("Nutrition", hover.nutrition, NUTRITION_COLOR)}
    {@render mini("Water", hover.water, WATER_COLOR)}
  </div>
{/if}
