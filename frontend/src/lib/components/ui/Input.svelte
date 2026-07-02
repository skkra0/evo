<script lang="ts">
  import type { HTMLInputAttributes } from "svelte/elements";
  import { cn } from "$lib/utils";

  type Props = HTMLInputAttributes & { value?: number | string | null };

  let { value = $bindable(), class: className, ...rest }: Props = $props();
</script>

<input
  bind:value
  class={cn(
    "h-9 w-full rounded-control border border-white/15 bg-surface-0/60 px-3 font-mono text-sm text-ink placeholder:text-ink-muted",
    "transition-colors hover:border-white/25 focus:border-accent focus:outline-none",
    "aria-invalid:border-danger",
    className,
  )}
  {...rest}
/>
