<script lang="ts">
	import { cn, type WithElementRef } from "#lib/utils.js";
	import type { HTMLAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLTableRowElement>> = $props();
</script>

<tr
	bind:this={ref}
	data-slot="table-row"
	class={cn("hover:bg-hover/40 data-[state=selected]:bg-primary-soft/60 border-b transition-colors has-aria-expanded:bg-hover/40", className)}
	{...restProps}
>
	{@render children?.()}
</tr>
