<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, meta, actions }: { title: string; meta?: Snippet; actions?: Snippet } = $props();
</script>

<header class="grid gap-1.5 border-b pb-4">
	<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
		<h2 class="mr-auto min-w-0 truncate font-mono text-lg font-semibold">{title}</h2>
		{#if actions}<div class="flex flex-wrap items-center gap-2">{@render actions()}</div>{/if}
	</div>
	{#if meta}<div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">{@render meta()}</div>{/if}
</header>
