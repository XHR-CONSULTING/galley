<script lang="ts">
	import type { Component, Snippet } from 'svelte';

	let { icon: Icon, title, description, children }: { icon: Component; title: string; description?: string; children?: Snippet } = $props();
</script>

<div class="flex flex-col items-center justify-center gap-2 rounded-lg border border-dashed px-6 py-14 text-center">
	<div class="mb-1 rounded-full bg-muted p-3"><Icon class="size-5 text-muted-foreground" /></div>
	<p class="font-medium">{title}</p>
	{#if description}<p class="max-w-sm text-sm text-muted-foreground">{description}</p>{/if}
	{#if children}<div class="mt-3">{@render children()}</div>{/if}
</div>
