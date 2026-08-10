<script lang="ts">
  import { game } from "$lib/store.svelte";
  import { geneMeta } from "../../presets";
  import { fmt } from "$lib/utils";
  import Button from "./ui/Button.svelte";
  import Sparkline from "./Sparkline.svelte";

  let expanded = $state(false);

  const conn = $derived(
    (
      {
        connecting: { label: "Connecting", dot: "bg-warning" },
        reconnecting: { label: "Reconnecting", dot: "bg-warning" },
        open: { label: "Live", dot: "bg-success" },
        closed: { label: "Offline", dot: "bg-danger" },
      } as const
    )[game.connection],
  );

  const allTime = $derived(game.stats?.allTimeStats);
  const perTick = $derived(game.stats?.TickStats);
</script>

{#snippet stat(label: string, value: string)}
  <div class="flex min-w-14 flex-col">
    <span class="text-2xs tracking-wide text-ink-muted uppercase">{label}</span>
    <span class="font-mono text-sm text-ink">{value}</span>
  </div>
{/snippet}

<div class="fixed top-4 left-4 z-20 flex flex-col items-start gap-2">
  <div class="panel flex items-center gap-4 px-4 py-2">
    <div class="flex items-center gap-1.5" title="Connection status">
      <span class="size-2 rounded-full {conn.dot}"></span>
      <span class="text-2xs font-medium tracking-wide text-ink-secondary uppercase">
        {conn.label}
      </span>
    </div>

    <div class="h-7 w-px bg-white/10"></div>

    {@render stat("Tick", String(game.tick))}
    {@render stat("Population", String(perTick?.orgCount ?? "–"))}
    {@render stat("Deaths", String(allTime?.deathCount ?? "–"))}
    {@render stat("Avg lifespan", fmt(allTime?.avgLifespan))}

    <button
      type="button"
      class="cursor-pointer rounded-control p-1 text-ink-muted transition-colors hover:bg-surface-2 hover:text-ink"
      aria-label={expanded ? "Collapse stats" : "Expand stats"}
      aria-expanded={expanded}
      onclick={() => (expanded = !expanded)}
    >
      <svg
        width="14"
        height="14"
        viewBox="0 0 16 16"
        fill="none"
        class="transition-transform {expanded ? 'rotate-180' : ''}"
      >
        <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>
  </div>

  {#if expanded}
    <div class="panel flex w-64 flex-col gap-4 p-4">
      <Sparkline />

      <div class="grid grid-cols-2 gap-x-4 gap-y-2">
        {@render stat("Avg age", fmt(perTick?.avgAge))}
        {@render stat("Avg offspring", fmt(perTick?.avgOffspring))}
      </div>

      <div class="flex flex-col gap-1.5">
        <span class="text-2xs tracking-wide text-ink-muted uppercase">Avg genes</span>
        <div class="grid grid-cols-2 gap-x-4 gap-y-1">
          {#each geneMeta as g (g.key)}
            <div class="flex items-baseline justify-between gap-2">
              <span class="truncate text-xs text-ink-secondary">{g.label}</span>
              <span class="font-mono text-xs text-ink">{fmt(perTick?.avgGenes?.[g.key])}</span>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</div>

<div class="fixed top-4 right-4 z-20">
  {#if game.ownedCount > 0}
    <!-- With a lineage running, the only spawn route is to end it first —
         otherwise a player could stack unlimited genomes on one map. -->
    <Button
      variant="outline"
      onclick={() => (game.endLineageOpen = true)}
      disabled={game.connection !== "open"}
    >
      <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
        <path d="M5 5l6 6M11 5l-6 6" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
      </svg>
      End lineage
      <span class="font-mono text-xs text-ink-muted">{game.ownedCount}</span>
    </Button>
  {:else}
    <Button onclick={() => (game.joinOpen = true)} disabled={game.connection !== "open"}>
      <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
        <path d="M8 3v10M3 8h10" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
      </svg>
      Spawn organism
    </Button>
  {/if}
</div>
