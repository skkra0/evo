<script lang="ts">
  import { game, getPoint, clearFollow } from "$lib/store.svelte";
  import { sendFollow } from "$lib/ws";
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
    Math.min(game.followScreen.x + OFFSET, window.innerWidth - width - MARGIN),
  );
  const top = $derived(
    Math.min(game.followScreen.y, window.innerHeight - height - MARGIN),
  );

  const follow = $derived(game.follow);
  const org = $derived(follow.org);
  const tile = $derived(org ? getPoint(org.y, org.x) : undefined);

  // Backend: maxHP = MinResource(1) + maxHPGrowth; only owned orgs carry hp/genes.
  const maxHP = $derived(org?.genes ? 1 + org.genes.maxHPGrowth : undefined);
  const hpRatio = $derived(
    org?.hp !== undefined && maxHP
      ? Math.min(1, Math.max(0, org.hp / maxHP))
      : undefined,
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
    follow.playerID !== null
      ? follow.owned
        ? OWNED_COLOR
        : playerColor(follow.playerID)
      : undefined,
  );

  const errorMessage = $derived(
    follow.error === "death"
      ? "This organism has died."
      : follow.status === "error"
        ? "No organism found there."
        : undefined,
  );

  const close = () => {
    clearFollow();
    sendFollow(null, game.playerID);
  };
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

{#snippet stat(label: string, value: string)}
  <div class="flex items-baseline gap-1.5">
    <span class="text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <span class="font-mono text-xs text-ink">{value}</span>
  </div>
{/snippet}

{#if follow.status !== "idle"}
  <div
    class="panel pointer-events-none fixed z-30 w-80 p-4"
    style="left: {left}px; top: {top}px"
    bind:clientWidth={width}
    bind:clientHeight={height}
  >
    <div class="mb-3 flex items-center gap-2">
      {#if dotColor}
        <span class="size-2.5 shrink-0 rounded-full" style="background: {dotColor}"></span>
      {/if}
      <span class="grow text-sm font-semibold text-ink">
        {#if org}Organism #{org.id}{:else}Organism{/if}
      </span>
      {#if follow.owned}
        <Badge class="border-accent/40 text-accent">You</Badge>
      {/if}
      <button
        type="button"
        class="pointer-events-auto cursor-pointer rounded-control p-0.5 text-ink-muted transition-colors hover:bg-surface-2 hover:text-ink"
        aria-label="Close"
        onclick={close}
      >
        <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
        </svg>
      </button>
    </div>

    {#if follow.status === "pending"}
      <p class="text-sm text-ink-secondary">Loading…</p>
    {:else if follow.status === "error"}
      <p class="text-sm text-ink-secondary">{errorMessage}</p>
    {:else if org}
      <div class="flex flex-col gap-1.5">
        {#if org.hp !== undefined && maxHP !== undefined && hpColor}
          {@render bar("HP", org.hp, maxHP, hpColor)}
        {/if}
        {#if org.nutrition !== undefined}
          {@render bar("Nutrition", org.nutrition, RESOURCE_MAX, NUTRITION_COLOR)}
        {/if}
        {#if org.water !== undefined}
          {@render bar("Water", org.water, RESOURCE_MAX, WATER_COLOR)}
        {/if}
      </div>

      {#if org.age !== undefined && org.growth !== undefined && org.fertility !== undefined}
        <div class="mt-3 flex items-baseline justify-between gap-3">
          {@render stat("Age", String(org.age))}
          {@render stat("Growth", fmt(org.growth))}
          {@render stat("Fertility", fmt(org.fertility))}
        </div>
      {/if}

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
