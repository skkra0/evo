<script lang="ts">
  import { Dialog } from "bits-ui";
  import { game } from "$lib/store.svelte";
  import { sendAbandon } from "$lib/ws";
  import Button from "./ui/Button.svelte";

  /**
   * Two prompts about the fate of an existing lineage, sharing one component
   * because they share an outcome — abandon, then open the spawn dialog.
   *
   * The resume prompt only makes sense once we know whether anything survived,
   * which is why it waits on ownedCount: that is populated by the first shared
   * frame, a tick or so after the init message sets `resumed`.
   */
  const resumeOpen = $derived(game.resumed && game.ownedCount > 0);

  const endLineage = () => {
    sendAbandon();
    game.resumed = false;
    game.endLineageOpen = false;
    game.joinOpen = true;
  };

  const keepLineage = () => {
    game.resumed = false;
  };
</script>

<!-- Resume-or-restart, shown once after a reconnect that kept our identity. -->
<Dialog.Root open={resumeOpen} onOpenChange={(open) => !open && keepLineage()}>
  <Dialog.Portal>
    <Dialog.Overlay class="fixed inset-0 z-40 bg-surface-0/70 backdrop-blur-sm" />
    <Dialog.Content
      class="panel fixed top-1/2 left-1/2 z-50 w-[min(24rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 p-6"
    >
      <Dialog.Title class="text-lg font-semibold text-ink">Welcome back</Dialog.Title>
      <Dialog.Description class="mt-2 text-sm text-ink-secondary">
        Your lineage survived the disconnect — {game.ownedCount}
        {game.ownedCount === 1 ? "organism is" : "organisms are"} still alive. Keep going, or clear
        the map and start over with a new genome?
      </Dialog.Description>

      <div class="mt-6 flex flex-col gap-2">
        <Button onclick={keepLineage}>Resume lineage</Button>
        <Button variant="ghost" onclick={endLineage}>End it and start new</Button>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>

<!-- Confirmation for the HUD's "End lineage" button. -->
<Dialog.Root bind:open={game.endLineageOpen}>
  <Dialog.Portal>
    <Dialog.Overlay class="fixed inset-0 z-40 bg-surface-0/70 backdrop-blur-sm" />
    <Dialog.Content
      class="panel fixed top-1/2 left-1/2 z-50 w-[min(24rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 p-6"
    >
      <Dialog.Title class="text-lg font-semibold text-ink">End your lineage?</Dialog.Title>
      <Dialog.Description class="mt-2 text-sm text-ink-secondary">
        All {game.ownedCount}
        {game.ownedCount === 1 ? "organism" : "organisms"} you own will die immediately. This can't be
        undone.
      </Dialog.Description>

      <div class="mt-6 flex justify-end gap-2">
        <Button variant="ghost" onclick={() => (game.endLineageOpen = false)}>Cancel</Button>
        <Button variant="danger" onclick={endLineage}>End lineage</Button>
      </div>
    </Dialog.Content>
  </Dialog.Portal>
</Dialog.Root>
