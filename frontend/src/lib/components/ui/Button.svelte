<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";
  import { tv, type VariantProps } from "tailwind-variants";
  import { cn } from "$lib/utils";

  const button = tv({
    base: "inline-flex cursor-pointer items-center justify-center gap-2 rounded-control font-medium transition-colors disabled:pointer-events-none disabled:opacity-50",
    variants: {
      variant: {
        primary: "bg-accent text-white hover:bg-accent-hover",
        outline:
          "border border-white/15 bg-transparent text-ink hover:border-white/25 hover:bg-surface-2",
        ghost: "text-ink-secondary hover:bg-surface-2 hover:text-ink",
        danger: "bg-danger text-white hover:bg-danger/85",
      },
      size: {
        sm: "h-7 px-2.5 text-xs",
        md: "h-9 px-4 text-sm",
        lg: "h-11 px-5 text-sm",
        icon: "size-7",
      },
    },
    defaultVariants: { variant: "primary", size: "md" },
  });

  type Props = HTMLButtonAttributes &
    VariantProps<typeof button> & { children: Snippet };

  let {
    variant = "primary",
    size = "md",
    class: className,
    children,
    ...rest
  }: Props = $props();
</script>

<button type="button" class={cn(button({ variant, size }), className)} {...rest}>
  {@render children()}
</button>
