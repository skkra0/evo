<script lang="ts">
  import { game, orgs, getPoint, clearSelection } from "$lib/store.svelte";
  import { geneMeta } from "../../presets";
  import { fmt } from "$lib/utils";
  import {
    OWNED_COLOR,
    playerColor,
    RESOURCE_MAX,
    NUTRITION_COLOR,
    WATER_COLOR,
  } from "$lib/palette";
  import Badge from "./ui/Badge.svelte";

  const OFFSET = 14;
  const MARGIN = 8;

  let width = $state(0);
  let height = $state(0);

  const left = $derived(
    Math.min(game.selectedScreen.x + OFFSET, window.innerWidth - width - MARGIN),
  );
  const top = $derived(
    Math.min(game.selectedScreen.y, window.innerHeight - height - MARGIN),
  );

  const selected = $derived(game.selected);
  const org = $derived(selected ? orgs.get(selected.id) : undefined);
  const tile = $derived(org ? getPoint(org.y, org.x) : undefined);

  // Backend: maxHP = MinResource(1) + maxHPGrowth; only owned orgs carry genes.
  const maxHP = $derived(org?.genes ? 1 + org.genes.maxHPGrowth : undefined);
  const hpRatio = $derived(
    org && maxHP ? Math.min(1, Math.max(0, org.hp / maxHP)) : undefined,
  );
  const hpColor = $derived(
    hpRatio === undefined
      ? undefined
      : hpRatio > 0.5
        ? "var(--color-success)"
        : hpRatio > 0.25
          ? "var(--color-warning)"
          : "var(--color-danger)",
  );

  const dotColor = $derived(
    selected && org
      ? selected.owned
        ? OWNED_COLOR
        : playerColor(org.playerID)
      : undefined,
  );
</script>

{#snippet bar(label: string, value: number, max: number, color: string)}
  <div class="flex items-center gap-2">
    <span class="w-16 shrink-0 text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <div class="h-1.5 grow overflow-hidden rounded-full bg-surface-3">
      <div
        class="h-full rounded-full transition-[width] duration-300"
        style="width: {Math.min(100, Math.max(0, (value / max) * 100))}%; background: {color}"
      ></div>
    </div>
    <span class="w-12 shrink-0 text-right font-mono text-xs text-ink">{fmt(value)}</span>
  </div>
{/snippet}

{#snippet row(label: string, value: string)}
  <div class="flex items-baseline justify-between gap-3">
    <span class="text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <span class="font-mono text-xs text-ink">{value}</span>
  </div>
{/snippet}

{#snippet stat(label: string, value: string)}
  <div class="flex items-baseline gap-1.5">
    <span class="text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <span class="font-mono text-xs text-ink">{value}</span>
  </div>
{/snippet}

{#if selected}
  <div
    class="panel fixed z-30 w-72 p-4"
    style="left: {left}px; top: {top}px"
    bind:clientWidth={width}
    bind:clientHeight={height}
  >
    <div class="mb-3 flex items-center gap-2">
      {#if dotColor}
        <span class="size-2.5 shrink-0 rounded-full" style="background: {dotColor}"></span>
      {/if}
      <span class="grow text-sm font-semibold text-ink">Organism #{selected.id}</span>
      {#if org && selected.owned}
        <Badge class="border-accent/40 text-accent">You</Badge>
      {/if}
      <button
        type="button"
        class="cursor-pointer rounded-control p-0.5 text-ink-muted transition-colors hover:bg-surface-2 hover:text-ink"
        aria-label="Close"
        onclick={clearSelection}
      >
        <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
        </svg>
      </button>
    </div>

    {#if !org}
      <p class="text-sm text-ink-secondary">This organism has died.</p>
    {:else}
      <div class="flex flex-col gap-1.5">
        {#if maxHP !== undefined && hpColor}
          {@render bar("HP", org.hp, maxHP, hpColor)}
        {:else}
          {@render row("HP", fmt(org.hp))}
        {/if}
        {@render bar("Nutrition", org.nutrition, RESOURCE_MAX, NUTRITION_COLOR)}
        {@render bar("Water", org.water, RESOURCE_MAX, WATER_COLOR)}
      </div>

      <div class="mt-3 flex items-baseline justify-between gap-3">
        {@render stat("Age", String(org.age))}
        {@render stat("Growth", fmt(org.growth))}
        {@render stat("Fertility", fmt(org.fertility))}
      </div>

      {#if org.genes}
        <div class="mt-3 border-t border-white/10 pt-3">
          <div class="mb-1.5 flex items-baseline justify-between">
            <span class="text-2xs tracking-wide text-ink-muted uppercase">Genome</span>
            <span class="font-mono text-2xs text-ink-muted">
              {org.orgStats?.offspring ?? 0} offspring
            </span>
          </div>
          <div class="grid grid-cols-2 gap-x-4 gap-y-1">
            {#each geneMeta as g (g.key)}
              <div class="flex items-baseline justify-between gap-2">
                <span class="truncate text-2xs text-ink-secondary">{g.label}</span>
                <span class="font-mono text-2xs text-ink">{org.genes[g.key]}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      {#if tile}
        <div class="mt-3 border-t border-white/10 pt-2">
          <span class="font-mono text-2xs text-ink-muted">
            tile ({org.x}, {org.y}) · nutrition {fmt(tile.nutrition)} · water {fmt(tile.water)}
          </span>
        </div>
      {/if}
    {/if}
  </div>
{/if}
