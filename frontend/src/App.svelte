<script lang="ts">
  import { game } from "$lib/store.svelte";
  import Hud from "$lib/components/Hud.svelte";
  import JoinDialog from "$lib/components/JoinDialog.svelte";
  import LineageDialog from "$lib/components/LineageDialog.svelte";
  import OrganismPopup from "$lib/components/OrganismPopup.svelte";
  import TileTooltip from "$lib/components/TileTooltip.svelte";
  import ConnectionOverlay from "$lib/components/ConnectionOverlay.svelte";
  import Button from "$lib/components/ui/Button.svelte";

  let { reconnect }: { reconnect: () => void } = $props();

  const cancelPicking = () => {
    game.picking = false;
    game.joinOpen = true;
  };
</script>

<Hud />
<JoinDialog />
<LineageDialog />
<OrganismPopup />
<TileTooltip />
<ConnectionOverlay {reconnect} />

{#if game.picking}
  <div class="panel fixed top-4 left-1/2 z-30 flex -translate-x-1/2 items-center gap-3 py-2 pr-2 pl-4">
    <span class="text-sm text-ink">Click a tile to choose the spawn position</span>
    <Button variant="ghost" size="sm" onclick={cancelPicking}>Cancel</Button>
  </div>
{/if}
