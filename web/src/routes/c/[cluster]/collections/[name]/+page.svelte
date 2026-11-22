<script lang="ts">
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { onMount, tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Upload from '@lucide/svelte/icons/upload';
	import Download from '@lucide/svelte/icons/download';
	import Link2 from '@lucide/svelte/icons/link-2';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import Copy from '@lucide/svelte/icons/copy';
	import CopyPlus from '@lucide/svelte/icons/copy-plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import FlaskConical from '@lucide/svelte/icons/flask-conical';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, tsText, errorMessage, type Alias, type Collection } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { count, plural, relative, date } from '#lib/galley/format.js';
	import { deleteCollection } from '#lib/galley/collections.js';
	import { goto } from '$app/navigation';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import DocumentDialog from '#lib/galley/DocumentDialog.svelte';
	import ImportDialog from '#lib/galley/ImportDialog.svelte';
	import DocumentsExplorer from '#lib/galley/DocumentsExplorer.svelte';
	import SchemaTab from '#lib/galley/SchemaTab.svelte';
	import CollectionRelevance from '#lib/galley/CollectionRelevance.svelte';
	import CollectionSettings from '#lib/galley/CollectionSettings.svelte';

	const TABS = ['documents', 'schema', 'relevance', 'settings'] as const;
	type Tab = (typeof TABS)[number];

	const cluster = $derived(page.params.cluster ?? '');
	const name = $derived(page.params.name ?? '');

	let collection = $state<Collection | null>(null);
	let aliases = $state<string[]>([]);
	let loadError = $state('');
	let tab = $state<Tab>(TABS.includes(page.url.searchParams.get('tab') as Tab) ? (page.url.searchParams.get('tab') as Tab) : 'documents');

	let docOpen = $state(false);
	let importOpen = $state(false);
	let exporting = $state(false);
	let explorer = $state<DocumentsExplorer>();

	const writable = $derived(clusters.isWritable(cluster, 'documents:create'));
	// Typesense documents no action for PATCH /collections/{name}: only collections:* or * is sure to allow it.
	const schemaWritable = $derived(clusters.isWritable(cluster, 'collections:*'));
	const deletable = $derived(clusters.isWritable(cluster, 'collections:delete'));
	const relevanceCount = $derived((collection?.synonym_sets?.length ?? 0) + (collection?.curation_sets?.length ?? 0));

	async function loadCollection(): Promise<void> {
		const [c, all] = await Promise.all([
			ts<Collection>(cluster, `/collections/${encodeURIComponent(name)}`),
			ts<{ aliases: Alias[] }>(cluster, '/aliases')
		]);
		collection = c;
		aliases = all.aliases.filter((a) => a.collection_name === c.name).map((a) => a.name);
	}

	/** Reloads the collection and the documents shown, after a write. */
	async function refresh() {
		try {
			await loadCollection();
			await tick();
			explorer?.load();
		} catch (e) {
			loadError = errorMessage(e);
		}
	}

	onMount(async () => {
		try {
			await loadCollection();
		} catch (e) {
			loadError = errorMessage(e);
		}
	});

	// The tab is kept in the URL, so a reload or a shared link lands on it.
	function selectTab(value: string) {
		tab = value as Tab;
		const url = new URL(page.url.href);
		if (tab === 'documents') url.searchParams.delete('tab');
		else url.searchParams.set('tab', tab);
		replaceState(url, page.state);
	}

	async function exportAll() {
		exporting = true;
		try {
			const data = await tsText(cluster, `/collections/${encodeURIComponent(name)}/documents/export`);
			const url = URL.createObjectURL(new Blob([data], { type: 'application/x-ndjson' }));
			const a = Object.assign(document.createElement('a'), { href: url, download: `${name}.jsonl` });
			a.click();
			URL.revokeObjectURL(url);
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			exporting = false;
		}
	}

	async function copyName() {
		await navigator.clipboard.writeText(name);
		toast.success('Name copied');
	}

	async function remove() {
		if (collection && (await deleteCollection(cluster, collection, aliases))) await goto(`/c/${cluster}/collections`);
	}
</script>

<div class="page">
	<PageHeader title={name} mono>
		{#snippet meta()}
			{#if collection}
				<span class="tabular-nums">{plural(collection.num_documents, 'document')}</span>
				<span class="text-faint">·</span>
				<span>{plural(collection.fields.length, 'field')}</span>
				<span class="text-faint">·</span>
				<span title={date(collection.created_at)}>created {relative(collection.created_at)}</span>
				{#each aliases as alias (alias)}
					<span class="inline-flex items-center gap-1 rounded-sm border bg-muted px-1.5 text-2xs leading-5 text-muted-foreground">
						<Link2 class="size-3" />{alias}
					</span>
				{/each}
			{:else if !loadError}
				<Skeleton class="h-4 w-72" />
			{/if}
		{/snippet}
		{#snippet actions()}
			{#if collection}
				{#if writable}
					{#if clusters.isWritable(cluster, 'documents:import')}<Button variant="outline" onclick={() => (importOpen = true)}><Upload /> Import</Button>{/if}
					<Button onclick={() => (docOpen = true)}><Plus /> Add document</Button>
				{/if}
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button {...props} variant="outline" size="icon" aria-label="More actions"><Ellipsis /></Button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end" class="w-52">
						<DropdownMenu.Item disabled={exporting || !clusters.can(cluster, 'documents:export')} onSelect={exportAll}><Download /> {exporting ? 'Exporting…' : 'Export as JSONL'}</DropdownMenu.Item>
						<DropdownMenu.Item onSelect={() => goto(`/c/${cluster}/search?collection=${encodeURIComponent(name)}`)}><FlaskConical /> Open in Search Lab</DropdownMenu.Item>
						<DropdownMenu.Item onSelect={copyName}><Copy /> Copy name</DropdownMenu.Item>
						{#if clusters.isWritable(cluster, 'collections:create')}
							<DropdownMenu.Item onSelect={() => goto(`/c/${cluster}/collections?clone=${encodeURIComponent(name)}`)}><CopyPlus /> Duplicate schema…</DropdownMenu.Item>
						{/if}
						{#if deletable}
							<DropdownMenu.Separator />
							<DropdownMenu.Item variant="destructive" onSelect={remove}><Trash2 /> Delete collection…</DropdownMenu.Item>
						{/if}
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			{/if}
		{/snippet}
	</PageHeader>

	{#if loadError}
		<Alert.Root variant="destructive"><Alert.Description>{loadError}</Alert.Description></Alert.Root>
	{/if}

	{#if collection}
		<Tabs.Root value={tab} onValueChange={selectTab} class="min-w-0 gap-5">
			<Tabs.List variant="line" class="-mt-2 max-w-full overflow-x-auto">
				<Tabs.Trigger value="documents">Documents <span class="text-xs text-faint tabular-nums">{count(collection.num_documents)}</span></Tabs.Trigger>
				<Tabs.Trigger value="schema">Schema <span class="text-xs text-faint tabular-nums">{collection.fields.length}</span></Tabs.Trigger>
				<Tabs.Trigger value="relevance">Relevance {#if relevanceCount}<span class="text-xs text-faint tabular-nums">{relevanceCount}</span>{/if}</Tabs.Trigger>
				<Tabs.Trigger value="settings">Settings</Tabs.Trigger>
			</Tabs.List>

			<Tabs.Content value="documents"><DocumentsExplorer bind:this={explorer} {cluster} {collection} /></Tabs.Content>
			<Tabs.Content value="schema"><SchemaTab {cluster} {collection} writable={schemaWritable} onchange={refresh} /></Tabs.Content>
			<Tabs.Content value="relevance"><CollectionRelevance {cluster} {collection} {aliases} /></Tabs.Content>
			<Tabs.Content value="settings"><CollectionSettings {cluster} {collection} {aliases} {deletable} writable={schemaWritable} onchange={refresh} /></Tabs.Content>
		</Tabs.Root>
	{/if}
</div>

{#if collection}
	<DocumentDialog bind:open={docOpen} {cluster} {collection} document={null} onchange={refresh} />
	<ImportDialog bind:open={importOpen} {cluster} collection={collection.name} ondone={refresh} />
{/if}
