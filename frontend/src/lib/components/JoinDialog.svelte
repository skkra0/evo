<script lang="ts">
  import { Accordion, Dialog } from "bits-ui";
  import { game, world, getPoint } from "$lib/store.svelte";
  import { sendJoin } from "$lib/ws";
  import { geneMeta, presets } from "../../presets";
  import { fmt } from "$lib/utils";
  import Button from "./ui/Button.svelte";
  import Input from "./ui/Input.svelte";
  import Slider from "./ui/Slider.svelte";

  const firstPreset = Object.keys(presets)[0];
  let genes = $state<Genes>({ ...presets[firstPreset] });
  let activePreset = $state<string | null>(firstPreset);
  let spawnX = $state<number | null>(null);
  let spawnY = $state<number | null>(null);
  let error = $state<string | null>(null);

  // Canvas pick-on-map writes game.spawnAt; mirror it into the inputs.
  $effect(() => {
    if (game.spawnAt) {
      spawnX = game.spawnAt.x;
      spawnY = game.spawnAt.y;
    }
  });

  const tile = $derived(
    spawnX !== null && spawnY !== null ? getPoint(spawnY, spawnX) : undefined,
  );

  const applyPreset = (name: string) => {
    genes = { ...presets[name] };
    activePreset = name;
  };

  const pickOnMap = () => {
    game.picking = true;
    game.joinOpen = false;
  };

  const submit = () => {
    for (const g of geneMeta) {
      const v = genes[g.key];
      if (!Number.isFinite(v) || v < 1) {
        error = `${g.label} must be at least 1.`;
        return;
      }
    }
    if (
      spawnX === null ||
      spawnY === null ||
      spawnX < 0 ||
      spawnX >= world.cols ||
      spawnY < 0 ||
      spawnY >= world.rows
    ) {
      error = `Choose a spawn tile inside the world (0–${world.cols - 1} × 0–${world.rows - 1}).`;
      return;
    }
    error = null;
    sendJoin({ stats: $state.snapshot(genes), x: spawnX, y: spawnY });
    game.joinOpen = false;
    game.spawnAt = null;
  };
</script>

<Dialog.Root bind:open={game.joinOpen}>
  <Dialog.Portal>
    <Dialog.Overlay class="fixed inset-0 z-40 bg-surface-0/70 backdrop-blur-sm" />
    <Dialog.Content
      class="panel fixed top-1/2 left-1/2 z-50 max-h-[calc(100vh-2rem)] w-[min(37rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 overflow-y-auto p-6"
    >
      <div class="mb-1 flex items-start justify-between">
        <Dialog.Title class="text-lg font-semibold text-ink">Spawn organism</Dialog.Title>
        <Dialog.Close
          class="cursor-pointer rounded-control p-1 text-ink-muted transition-colors hover:bg-surface-2 hover:text-ink"
          aria-label="Close"
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
          </svg>
        </Dialog.Close>
      </div>
      <Dialog.Description class="mb-5 text-sm text-ink-secondary">
        Tune the genome, choose a tile, and release it into the world.
      </Dialog.Description>

      <!-- Presets -->
      <div class="mb-5 grid grid-cols-2 gap-2">
        {#each Object.entries(presets) as [name, p] (name)}
          <button
            type="button"
            class="cursor-pointer rounded-control border p-3 text-left transition-colors
              {activePreset === name
              ? 'border-accent bg-accent/10'
              : 'border-white/10 bg-surface-0/40 hover:border-white/25'}"
            onclick={() => applyPreset(name)}
          >
            <div class="text-sm font-medium text-ink">{name}</div>
            <div class="mt-0.5 font-mono text-2xs text-ink-muted">
              met {p.metabolism} · hp {p.maxHPGrowth} · off {p.offspring} · wat {p.waterPreference}
            </div>
          </button>
        {/each}
      </div>

      <!-- Genes -->
      <Accordion.Root type="single" class="mb-5">
        <Accordion.Item
          value="genes"
          class="rounded-control border border-white/10 bg-surface-0/40"
        >
          <Accordion.Header>
            <Accordion.Trigger
              class="group flex w-full cursor-pointer items-center justify-between gap-2 rounded-control p-3 text-left transition-colors hover:bg-surface-2"
            >
              <span class="text-xs font-medium text-ink-secondary">Gene values</span>
              <svg
                width="14"
                height="14"
                viewBox="0 0 16 16"
                fill="none"
                aria-hidden="true"
                class="text-ink-muted transition-transform group-data-[state=open]:rotate-180"
              >
                <path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </Accordion.Trigger>
          </Accordion.Header>
          <Accordion.Content>
            <div class="grid grid-cols-1 gap-x-6 gap-y-4 p-3 pt-1 sm:grid-cols-2">
              {#each geneMeta as g (g.key)}
                <div class="flex flex-col gap-1.5">
                  <div class="flex items-center justify-between gap-2">
                    <label for="gene-{g.key}" class="text-xs font-medium text-ink-secondary">
                      {g.label}
                    </label>
                    <Input
                      id="gene-{g.key}"
                      type="number"
                      min={g.min}
                      max={g.max}
                      step="1"
                      class="h-7 w-14 px-2 text-center text-xs"
                      bind:value={
                        () => genes[g.key],
                        (v) => {
                          genes[g.key] = Number(v);
                          activePreset = null;
                        }
                      }
                    />
                  </div>
                  <Slider
                    min={g.min}
                    max={g.max}
                    aria-label={g.label}
                    bind:value={
                      () => genes[g.key],
                      (v) => {
                        genes[g.key] = v;
                        activePreset = null;
                      }
                    }
                  />
                  <span class="text-2xs text-ink-muted">{g.hint}</span>
                </div>
              {/each}
            </div>
          </Accordion.Content>
        </Accordion.Item>
      </Accordion.Root>

      <!-- Position -->
      <div class="mb-5 flex flex-col gap-2">
        <span class="text-xs font-medium text-ink-secondary">Spawn position</span>
        <div class="flex items-center gap-2">
          <Button variant="outline" size="md" onclick={pickOnMap}>
            <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <path d="M8 1v4M8 11v4M1 8h4M11 8h4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
              <circle cx="8" cy="8" r="2" stroke="currentColor" stroke-width="1.5" />
            </svg>
            Pick on map
          </Button>
          <label class="flex items-center gap-1.5 text-xs text-ink-muted">
            X
            <Input type="number" min={0} max={world.cols - 1} class="h-9 w-20" bind:value={spawnX} aria-label="Spawn X" />
          </label>
          <label class="flex items-center gap-1.5 text-xs text-ink-muted">
            Y
            <Input type="number" min={0} max={world.rows - 1} class="h-9 w-20" bind:value={spawnY} aria-label="Spawn Y" />
          </label>
        </div>
        {#if tile}
          <span class="font-mono text-2xs text-ink-muted">
            tile ({spawnX}, {spawnY}) · nutrition {fmt(tile.nutrition)} · water {fmt(tile.water)}
          </span>
        {/if}
      </div>

      {#if error}
        <p class="mb-3 text-xs text-danger" role="alert">{error}</p>
      {/if}

      <Button size="lg" class="w-full" onclick={submit}>Release into the world</Button>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
