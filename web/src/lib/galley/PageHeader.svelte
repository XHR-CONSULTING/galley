<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	let {
		title,
		description,
		actions,
		meta,
		mono = false
	}: {
		title: string;
		description?: string;
		actions?: Snippet;
		/** Metadata line under the title, in place of the description. */
		meta?: Snippet;
		/** Title is an identifier (collection name…): shown in monospace. */
		mono?: boolean;
	} = $props();
</script>

<header class="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
	<div class="min-w-0">
		<h1 class={cn('truncate text-2xl font-semibold tracking-tight', mono && 'font-mono text-xl tracking-normal')}>{title}</h1>
		{#if meta}
			<div class="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">{@render meta()}</div>
		{:else if description}
			<p class="mt-1 max-w-2xl text-sm text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if actions}<div class="flex flex-wrap items-center gap-2">{@render actions()}</div>{/if}
</header>
