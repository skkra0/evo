<script lang="ts">
  import { game } from "$lib/store.svelte";
  import Button from "./ui/Button.svelte";

  let { reconnect }: { reconnect: () => void } = $props();
</script>

{#if game.connection === "connecting"}
  <div class="fixed inset-0 z-50 flex flex-col items-center justify-center gap-4 bg-surface-0">
    <div
      class="size-8 animate-spin rounded-full border-2 border-surface-3 border-t-accent"
      role="status"
      aria-label="Connecting"
    ></div>
    <p class="text-sm text-ink-secondary">Connecting to world…</p>
  </div>
{:else if game.connection === "closed"}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-surface-0/70 backdrop-blur-sm">
    <div class="panel flex w-80 flex-col items-center gap-4 p-6 text-center">
      <div class="flex items-center gap-2 text-danger">
        <svg width="18" height="18" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M8 5v4M8 11.5v.01" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" />
          <circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.5" />
        </svg>
        <span class="text-sm font-semibold">Connection lost</span>
      </div>
      <p class="text-xs text-ink-secondary">
        The link to the simulation server was closed. Your organisms live on without you.
      </p>
      <Button class="w-full" onclick={reconnect}>Reconnect</Button>
    </div>
  </div>
{/if}
