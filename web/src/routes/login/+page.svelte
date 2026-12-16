<script lang="ts">
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api, errorMessage, type Session } from '#lib/galley/api.js';
	import { galleyVersion } from '#lib/galley/format.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import Logo from '#lib/galley/Logo.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';

	let key = $state('');
	let error = $state('');
	let busy = $state(false);
	let version = $state('');

	// /api/session answers without a key: the version is known before signing in.
	onMount(() => {
		api<Session>('/api/session')
			.then((s) => (version = galleyVersion(s.version)))
			.catch(() => {});
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		error = '';
		try {
			await api('/api/login', { method: 'POST', body: JSON.stringify({ key }) });
			clusters.reset();
			await goto('/', { replaceState: true });
		} catch (e) {
			error = errorMessage(e);
		} finally {
			busy = false;
		}
	}
</script>

<div class="relative flex min-h-svh items-center justify-center overflow-hidden bg-background p-4">
	<div class="relative grid w-full max-w-sm gap-6">
		<div class="grid justify-items-center gap-3 text-center">
			<Logo class="size-10" />
			<div>
				<h1 class="text-2xl font-semibold tracking-tight">Sign in to Galley</h1>
				<p class="mt-1 text-sm text-muted-foreground">Typesense administration</p>
			</div>
		</div>
		<form class="grid gap-4 rounded-xl border bg-card p-6 shadow-[var(--elevation-sm)]" onsubmit={submit}>
			<div class="grid gap-2">
				<Label for="key">Typesense API key</Label>
				<!-- svelte-ignore a11y_autofocus -->
				<Input id="key" type="password" bind:value={key} autocomplete="current-password" class="font-mono" autofocus required aria-invalid={!!error} />
				<p class="text-xs text-muted-foreground">Your personal key, given by a Galley admin. What you can do depends on its permissions.</p>
			</div>
			{#if error}
				<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
			{/if}
			<Button type="submit" size="lg" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}</Button>
		</form>
		{#if version}
			<p class="text-center text-2xs text-faint">{version}</p>
		{/if}
	</div>
</div>
