<script lang="ts">
	import { goto } from '$app/navigation';
	import { toast } from 'svelte-sonner';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Copy from '@lucide/svelte/icons/copy';
	import Link2 from '@lucide/svelte/icons/link-2';
	import Pencil from '@lucide/svelte/icons/pencil';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ts, errorMessage, type Collection } from './api';
	import JsonEditor from './JsonEditor.svelte';
	import { count, date } from './format';
	import { deleteCollection } from './collections';
	import JsonView from './JsonView.svelte';

	let {
		cluster,
		collection,
		aliases,
		deletable,
		writable = false,
		onchange
	}: { cluster: string; collection: Collection; aliases: string[]; deletable: boolean; writable?: boolean; onchange?: () => void } = $props();

	let metaOpen = $state(false);
	let metaText = $state('');
	let metaSaving = $state(false);
	const metaError = $derived.by(() => {
		try {
			const v = JSON.parse(metaText);
			return v && typeof v === 'object' && !Array.isArray(v) ? '' : 'Metadata must be a JSON object';
		} catch (e) {
			return errorMessage(e);
		}
	});

	function editMetadata() {
		metaText = JSON.stringify(collection.metadata ?? {}, null, 2);
		metaOpen = true;
	}

	async function saveMetadata() {
		metaSaving = true;
		try {
			await ts(cluster, `/collections/${encodeURIComponent(collection.name)}`, { method: 'PATCH', body: JSON.stringify({ metadata: JSON.parse(metaText) }) });
			toast.success('Metadata saved');
			metaOpen = false;
			onchange?.();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			metaSaving = false;
		}
	}

	const properties = $derived([
		['Documents', count(collection.num_documents)],
		['Fields', String(collection.fields.length)],
		['Created', date(collection.created_at)],
		['default_sorting_field', collection.default_sorting_field || '—'],
		['enable_nested_fields', String(collection.enable_nested_fields ?? false)],
		['token_separators', collection.token_separators?.length ? JSON.stringify(collection.token_separators) : '[]'],
		['symbols_to_index', collection.symbols_to_index?.length ? JSON.stringify(collection.symbols_to_index) : '[]']
	]);

	async function copySchema() {
		await navigator.clipboard.writeText(JSON.stringify(collection, null, 2));
		toast.success('Schema copied');
	}

	async function remove() {
		if (await deleteCollection(cluster, collection, aliases)) await goto(`/c/${cluster}/collections`);
	}
</script>

<div class="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
	<div class="grid content-start gap-6">
		<section class="rounded-lg border bg-card">
			<h2 class="border-b px-4 py-3 text-sm font-semibold">Properties</h2>
			<dl class="divide-y">
				{#each properties as [k, v] (k)}
					<div class="flex items-center justify-between gap-4 px-4 py-2.5">
						<dt class={k.includes('_') ? 'font-mono text-xs text-muted-foreground' : 'text-sm text-muted-foreground'}>{k}</dt>
						<dd class="truncate text-right text-sm tabular-nums">{v}</dd>
					</div>
				{/each}
			</dl>
		</section>

		<section class="rounded-lg border bg-card">
			<header class="flex items-center justify-between border-b px-4 py-3">
				<div>
					<h2 class="text-sm font-semibold">Metadata</h2>
					<p class="text-xs text-muted-foreground">Free JSON kept with the collection: owner, source, import job…</p>
				</div>
				{#if writable}<Button variant="ghost" size="sm" onclick={editMetadata}><Pencil /> Edit</Button>{/if}
			</header>
			{#if collection.metadata && Object.keys(collection.metadata).length}
				<div class="p-3"><JsonView value={collection.metadata} class="max-h-60 text-xs" /></div>
			{:else}
				<p class="px-4 py-4 text-sm text-muted-foreground">No metadata</p>
			{/if}
		</section>

		<section class="rounded-lg border bg-card">
			<header class="flex items-center justify-between border-b px-4 py-3">
				<h2 class="text-sm font-semibold">Aliases</h2>
				<a href="/c/{cluster}/aliases" class="text-xs text-muted-foreground hover:text-foreground">Manage</a>
			</header>
			{#if aliases.length}
				<ul class="divide-y">
					{#each aliases as a (a)}
						<li class="flex h-10 items-center gap-2 px-4 text-sm"><Link2 class="size-4 text-faint" /><span class="font-mono text-xs">{a}</span></li>
					{/each}
				</ul>
			{:else}
				<p class="px-4 py-4 text-sm text-muted-foreground">No alias points to this collection</p>
			{/if}
		</section>

		{#if deletable}
			<section class="rounded-lg border border-destructive/30">
				<div class="flex flex-wrap items-center justify-between gap-4 px-4 py-4">
					<div>
						<h2 class="text-sm font-semibold text-destructive">Delete this collection</h2>
						<p class="text-sm text-muted-foreground">All its documents are removed. There is no undo.</p>
					</div>
					<Button variant="destructive" onclick={remove}><Trash2 /> Delete collection</Button>
				</div>
			</section>
		{/if}
	</div>

	<section class="grid content-start gap-2">
		<div class="flex items-center justify-between">
			<h2 class="text-sm font-semibold">Schema as returned by Typesense</h2>
			<Button variant="ghost" size="sm" onclick={copySchema}><Copy /> Copy</Button>
		</div>
		<JsonView value={collection} class="max-h-[36rem] text-xs" />
	</section>
</div>

<Dialog.Root bind:open={metaOpen}>
	<Dialog.Content class="sm:max-w-xl">
		<Dialog.Header>
			<Dialog.Title>Metadata of {collection.name}</Dialog.Title>
			<Dialog.Description>Replaces the whole metadata object.</Dialog.Description>
		</Dialog.Header>
		<JsonEditor bind:value={metaText} class="h-64" />
		{#if metaError}<p class="text-xs text-destructive">{metaError}</p>{/if}
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (metaOpen = false)}>Cancel</Button>
			<Button disabled={metaSaving || !!metaError} onclick={saveMetadata}>Save</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
