<script lang="ts">
  import { Accordion, Dialog } from "bits-ui";
  import { game, world, getPoint, beginPredict, clearPredict } from "$lib/store.svelte";
  import { sendJoin, sendPredict } from "$lib/ws";
  import { geneMeta, presets } from "../../presets";
  import { fmt } from "$lib/utils";
  import { computeHabitatFit } from "$lib/habitatFit";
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

  const habitat = $derived(tile ? computeHabitatFit(genes, tile) : null);

  const positionValid = $derived(
    spawnX !== null &&
      spawnY !== null &&
      spawnX >= 0 &&
      spawnY >= 0 &&
      spawnX < world.cols &&
      spawnY < world.rows,
  );

  // Debounced lineage prediction when genes or tile change.
  $effect(() => {
    const g = genes;
    const x = spawnX;
    const y = spawnY;
    const open = game.joinOpen;
    const connected = game.connection === "open";

    if (!open || !connected || x === null || y === null || !positionValid) {
      return;
    }

    // Snapshot genes for the request so the timeout sees stable values.
    const stats = {
      aggression: g.aggression,
      initialResources: g.initialResources,
      metabolism: g.metabolism,
      maxHPGrowth: g.maxHPGrowth,
      offspring: g.offspring,
      waterPreference: g.waterPreference,
    };

    const timer = setTimeout(() => {
      const requestId = `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
      beginPredict(requestId);
      sendPredict({ stats, x, y, requestId });
    }, 200);

    return () => clearTimeout(timer);
  });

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
    clearPredict();
    game.joinOpen = false;
    game.spawnAt = null;
  };

  const persistencePct = $derived(
    game.predictResult ? Math.round(game.predictResult.lineagePersistence * 100) : null,
  );

  const persistenceTone = $derived.by(() => {
    if (persistencePct === null) return "muted";
    if (persistencePct < 25) return "danger";
    if (persistencePct < 60) return "warning";
    return "success";
  });

  const chipClass = (tone: "good" | "ok" | "poor" | "surplus" | "tight" | "deficit" | "likely" | "risky" | "unlikely") => {
    switch (tone) {
      case "good":
      case "surplus":
      case "likely":
        return "border-success/40 bg-success/10 text-success";
      case "ok":
      case "tight":
      case "risky":
        return "border-warning/40 bg-warning/10 text-warning";
      case "poor":
      case "deficit":
      case "unlikely":
        return "border-danger/40 bg-danger/10 text-danger";
    }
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

      <!-- Habitat diagnostics + lineage estimate -->
      <div class="mb-5 rounded-control border border-white/10 bg-surface-0/40 p-3">
        <div class="mb-2 text-xs font-medium text-ink-secondary">Terrain fit</div>
        {#if !tile || !habitat}
          <p class="text-2xs text-ink-muted">Pick a tile to estimate lineage success on that terrain.</p>
        {:else}
          <div class="mb-3 flex flex-wrap gap-1.5">
            <span class="rounded-full border px-2 py-0.5 text-2xs {chipClass(habitat.waterMatch)}">
              Water: {habitat.waterMatch}
            </span>
            <span class="rounded-full border px-2 py-0.5 text-2xs {chipClass(habitat.energyLabel)}">
              Energy: {habitat.energyLabel}
              <span class="opacity-70">
                (adult {habitat.energyAdult >= 0 ? "+" : ""}{fmt(habitat.energyAdult, 2)})
              </span>
            </span>
            <span class="rounded-full border px-2 py-0.5 text-2xs {chipClass(habitat.lifecycle)}">
              Lifecycle: {habitat.lifecycle}
            </span>
          </div>
          <p class="mb-3 text-2xs text-ink-muted">{habitat.lifecycleHint}</p>

          <div class="border-t border-white/10 pt-3">
            {#if game.predictStatus === "pending" || (game.predictStatus === "ready" && game.predictResult)}
              <div class="flex items-end justify-between gap-3">
                <div>
                  <div class="text-2xs text-ink-muted">Lineage success</div>
                  {#if game.predictStatus === "pending" && !game.predictResult}
                    <div class="mt-1 text-sm text-ink-muted">Estimating…</div>
                  {:else if game.predictResult?.error}
                    <div class="mt-1 text-sm text-danger">{game.predictResult.error}</div>
                  {:else if persistencePct !== null}
                    <div
                      class="mt-0.5 text-3xl font-semibold tabular-nums
                        {persistenceTone === 'danger'
                        ? 'text-danger'
                        : persistenceTone === 'warning'
                          ? 'text-warning'
                          : 'text-success'}"
                    >
                      {persistencePct}%
                      {#if game.predictStatus === "pending"}
                        <span class="ml-1 text-xs font-normal text-ink-muted">updating…</span>
                      {/if}
                    </div>
                  {/if}
                </div>
                {#if game.predictResult && !game.predictResult.error}
                  <div class="text-right font-mono text-2xs text-ink-muted">
                    <div>
                      median living {fmt(game.predictResult.medianLivingAtEnd, 1)}
                    </div>
                    <div>
                      first repro
                      {game.predictResult.medianTicksToRepro != null
                        ? `~${game.predictResult.medianTicksToRepro} ticks`
                        : "never"}
                    </div>
                    <div>
                      never repro {Math.round(game.predictResult.neverReproRate * 100)}%
                    </div>
                  </div>
                {/if}
              </div>
              {#if game.predictResult && !game.predictResult.error}
                <p class="mt-2 text-2xs text-ink-muted">
                  Chance this lineage still has living members after {game.predictResult.horizon} ticks
                  (solo terrain, {game.predictResult.trials} trials). Ignores other organisms.
                </p>
              {/if}
            {:else if game.predictStatus === "error"}
              <p class="text-2xs text-danger">{game.predictResult?.error ?? "Estimate failed."}</p>
            {:else}
              <p class="text-2xs text-ink-muted">Estimating lineage success…</p>
            {/if}
          </div>
        {/if}
      </div>

      {#if error}
        <p class="mb-3 text-xs text-danger" role="alert">{error}</p>
      {/if}

      <Button size="lg" class="w-full" onclick={submit}>Release into the world</Button>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
