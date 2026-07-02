<script lang="ts">
  import { Slider } from "bits-ui";
  import { cn } from "$lib/utils";

  type Props = {
    value?: number;
    min?: number;
    max?: number;
    step?: number;
    class?: string;
    "aria-label"?: string;
  };

  let {
    value = $bindable(0),
    min = 0,
    max = 10,
    step = 1,
    class: className,
    ...rest
  }: Props = $props();
</script>

<Slider.Root
  type="single"
  bind:value
  {min}
  {max}
  {step}
  class={cn("relative flex w-full touch-none items-center select-none", className)}
  {...rest}
>
  {#snippet children({ thumbs })}
    <span class="relative h-1.5 w-full grow overflow-hidden rounded-full bg-surface-3">
      <Slider.Range class="absolute h-full bg-accent" />
    </span>
    {#each thumbs as index (index)}
      <Slider.Thumb
        {index}
        class="block size-4 cursor-grab rounded-full border-2 border-accent bg-ink shadow-sm transition-transform hover:scale-110 active:cursor-grabbing"
      />
    {/each}
  {/snippet}
</Slider.Root>
