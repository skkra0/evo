<script lang="ts">
  import type { Snippet } from "svelte";
  import { cn } from "$lib/utils";

  let {
    class: className,
    children,
  }: { class?: string; children: Snippet } = $props();
</script>

<span
  class={cn(
    "inline-flex items-center gap-1.5 rounded-full border border-white/10 bg-surface-2 px-2 py-0.5 text-2xs font-medium tracking-wide text-ink-secondary uppercase",
    className,
  )}
>
  {@render children()}
</span>
