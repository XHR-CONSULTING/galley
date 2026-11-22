<script lang="ts">
	import { errorMessage } from '#lib/galley/api.js';
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import Logo from '#lib/galley/Logo.svelte';

	let error = $state('');

	onMount(async () => {
		try {
			await clusters.load(true);
			const first = clusters.list[0];
			if (first) await goto(`/c/${first.id}`, { replaceState: true });
			else error = 'Your key no longer works on any cluster.';
		} catch (e) {
			error = errorMessage(e);
		}
	});
</script>

<div class="flex min-h-svh flex-col items-center justify-center gap-3 text-muted-foreground">
	<Logo class="size-10" />
	{#if error}
		<p class="text-sm text-destructive">{error}</p>
		<a href="/login" class="text-sm underline underline-offset-4">Sign in with another key</a>
	{/if}
</div>
