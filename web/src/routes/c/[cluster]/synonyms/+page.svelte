<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Replace from '@lucide/svelte/icons/replace';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right';
	import Link2 from '@lucide/svelte/icons/link-2';
	import SearchIcon from '@lucide/svelte/icons/search';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import Database from '@lucide/svelte/icons/database';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { ts, errorMessage, type Collection, type SynonymItem, type SynonymSet } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { plural } from '#lib/galley/format.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import ManagedNotice from '#lib/galley/ManagedNotice.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import LinkCollections from '#lib/galley/LinkCollections.svelte';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';
	import { collectionHref } from '#lib/galley/collections.js';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'synonym_sets:upsert'));

	let sets = $state<SynonymSet[] | null>(null);
	let collections = $state<Collection[]>([]);
	let error = $state('');
	let selectedName = $state(page.url.searchParams.get('set') ?? '');
	let filter = $state('');

	let itemOpen = $state(false);
	let itemEditing = $state(false);
	let itemId = $state('');
	let itemRoot = $state('');
	let itemSynonyms = $state('');
	let setOpen = $state(false);
	let newSetName = $state('');
	let linkOpen = $state(false);
	let saving = $state(false);

	const masterItems = $derived(
		(sets ?? []).map((set) => {
			const uses = collections.filter((c) => c.synonym_sets?.includes(set.name)).length;
			return { name: set.name, count: set.items.length, hint: uses ? plural(uses, 'collection') : 'not linked', warn: !uses };
		})
	);
	const selected = $derived(sets?.find((s) => s.name === selectedName) ?? null);
	const linked = $derived(collections.filter((c) => c.synonym_sets?.includes(selectedName)));
	const parsedSynonyms = $derived([...new Set(itemSynonyms.split(',').map((s) => s.trim()).filter(Boolean))]);
	const items = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const all = [...(selected?.items ?? [])].sort((a, b) => a.id.localeCompare(b.id));
		if (!needle) return all;
		return all.filter((i) => i.id.toLowerCase().includes(needle) || i.root?.toLowerCase().includes(needle) || i.synonyms.some((s) => s.toLowerCase().includes(needle)));
	});

	async function load() {
		try {
			[sets, collections] = await Promise.all([
				ts<SynonymSet[]>(cluster, '/synonym_sets').then((r) => r.sort((a, b) => a.name.localeCompare(b.name))),
				ts<Collection[]>(cluster, '/collections')
			]);
			if (!sets.some((s) => s.name === selectedName)) selectedName = sets[0]?.name ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	function editItem(item: SynonymItem | null) {
		itemEditing = !!item;
		itemId = item?.id ?? '';
		itemRoot = item?.root ?? '';
		itemSynonyms = item?.synonyms.join(', ') ?? '';
		itemOpen = true;
	}

	async function saveItem(event: SubmitEvent) {
		event.preventDefault();
		if (!itemEditing && selected?.items.some((i) => i.id === itemId)) return toast.error(`${itemId} already exists in ${selectedName}`);
		saving = true;
		try {
			const body: Record<string, unknown> = { synonyms: parsedSynonyms };
			if (itemRoot.trim()) body.root = itemRoot.trim();
			await ts(cluster, `/synonym_sets/${encodeURIComponent(selectedName)}/items/${encodeURIComponent(itemId)}`, { method: 'PUT', body: JSON.stringify(body) });
			toast.success(`Synonym ${itemId} saved`);
			itemOpen = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function removeItem(item: SynonymItem) {
		if (!(await confirmDelete(cluster, `/synonym_sets/${encodeURIComponent(selectedName)}/items/${encodeURIComponent(item.id)}`, { title: `Delete synonym ${item.id}?` }, `Synonym ${item.id} deleted`))) return;
		await load();
	}

	async function createSet(event: SubmitEvent) {
		event.preventDefault();
		if (sets?.some((s) => s.name === newSetName)) return toast.error(`A synonym set named ${newSetName} already exists`);
		saving = true;
		try {
			await ts(cluster, `/synonym_sets/${encodeURIComponent(newSetName)}`, { method: 'PUT', body: JSON.stringify({ items: [] }) });
			selectedName = newSetName;
			setOpen = false;
			newSetName = '';
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function removeSet() {
		if (!(await confirmDelete(cluster, `/synonym_sets/${encodeURIComponent(selectedName)}`, {
			title: `Delete synonym set ${selectedName}?`,
			description: linked.length
				? `It is used by ${linked.map((c) => c.name).join(', ')}. Its ${selected?.items.length ?? 0} synonyms stop applying immediately.`
				: `Its ${selected?.items.length ?? 0} synonyms are deleted.`,
			confirmLabel: 'Delete set',
			typeToConfirm: selectedName
		}, `Set ${selectedName} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Synonyms" description="Synonym sets, linked to the collections they apply to">
		{#snippet actions()}
			{#if writable}<Button variant="outline" onclick={() => (setOpen = true)}><Plus /> New set</Button>{/if}
		{/snippet}
	</PageHeader>

	<ManagedNotice {cluster} resource="synonyms" />

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if sets && sets.length === 0}
		<EmptyState icon={Replace} title="No synonym set" description="Create a set, add synonyms, then link it to collections" />
	{:else if sets}
		<MasterDetail items={masterItems} bind:selected={selectedName} label="Synonym sets">
			{#snippet detail()}
				{#if selected}
					<DetailHeader title={selected.name}>
						{#snippet meta()}
							<span class="tabular-nums">{plural(selected.items.length, 'synonym')}</span>
							<span class="text-faint">·</span>
							{#if linked.length}
								<span>applies to</span>
								{#each linked as c (c.name)}
									<a href={collectionHref(cluster, c.name)} class="chip gap-1 text-muted-foreground hover:text-foreground"><Database class="size-3" />{c.name}</a>
								{/each}
							{:else}
								<span class="inline-flex items-center gap-1.5 text-warning"><TriangleAlert class="size-3.5" /> Linked to no collection: these synonyms are not used.</span>
							{/if}
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete set" title="Delete set" onclick={removeSet}><Trash2 /></Button>
								<Button variant="outline" onclick={() => (linkOpen = true)}><Link2 /> Collections</Button>
								<Button onclick={() => editItem(null)}><Plus /> Synonym</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					<div class="flex flex-wrap items-center justify-between gap-3">
						<div class="relative w-full sm:w-72">
							<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
							<Input bind:value={filter} placeholder="Filter by id or word" class="pl-8" />
						</div>
						<p class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-faint">
							<span class="inline-flex items-center gap-1.5"><ArrowLeftRight class="size-3" /> multi-way: every word matches the others</span>
							<span class="inline-flex items-center gap-1.5"><ArrowRight class="size-3" /> one-way: the root also matches the synonyms</span>
						</p>
					</div>

					<div class="table-frame">
						<Table.Root>
							<Table.Header>
								<Table.Row>
									<Table.Head class="w-56">ID</Table.Head>
									<Table.Head class="w-28">Type</Table.Head>
									<Table.Head>Words</Table.Head>
									<Table.Head class="w-20"><span class="sr-only">Actions</span></Table.Head>
								</Table.Row>
							</Table.Header>
							<Table.Body>
								{#each items as item (item.id)}
									<Table.Row class="group">
										<Table.Cell class="max-w-56 truncate font-mono text-xs" title={item.id}>{item.id}</Table.Cell>
										<Table.Cell class="text-xs text-muted-foreground">
											<span class="inline-flex items-center gap-1.5">
												{#if item.root}<ArrowRight class="size-3.5 text-faint" /> one-way{:else}<ArrowLeftRight class="size-3.5 text-faint" /> multi-way{/if}
											</span>
										</Table.Cell>
										<Table.Cell class="whitespace-normal">
											<div class="flex flex-wrap items-center gap-1">
												{#if item.root}
													<span class="chip is-match">{item.root}</span>
													<ArrowRight class="size-3.5 text-faint" />
												{/if}
												{#each item.synonyms as s (s)}<span class="chip">{s}</span>{/each}
											</div>
										</Table.Cell>
										<Table.Cell class="text-right">
											{#if writable}
												<span class="inline-flex opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
													<Button variant="ghost" size="icon-sm" aria-label="Edit {item.id}" onclick={() => editItem(item)}><Pencil /></Button>
													<Button variant="ghost" size="icon-sm" aria-label="Delete {item.id}" onclick={() => removeItem(item)}><Trash2 /></Button>
												</span>
											{/if}
										</Table.Cell>
									</Table.Row>
								{:else}
									<Table.Row class="hover:bg-transparent">
										<Table.Cell colspan={4} class="py-12 text-center text-sm text-muted-foreground">
											{filter ? 'No synonym matches this filter.' : 'No synonym in this set yet.'}
										</Table.Cell>
									</Table.Row>
								{/each}
							</Table.Body>
						</Table.Root>
					</div>
				{/if}
			{/snippet}
		</MasterDetail>
	{:else if !error}
		<div class="grid gap-6 lg:grid-cols-[17rem_1fr]"><Skeleton class="h-72" /><Skeleton class="h-72" /></div>
	{/if}
</div>

<Dialog.Root bind:open={itemOpen}>
	<Dialog.Content class="sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title>{itemEditing ? `Edit ${itemId}` : `New synonym in ${selectedName}`}</Dialog.Title>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={saveItem}>
			<div class="grid gap-2">
				<Label for="syn-id">ID</Label>
				<Input id="syn-id" bind:value={itemId} disabled={itemEditing} required pattern={"[^\\/]+"} placeholder="coat-synonyms" />
			</div>
			<div class="grid gap-2">
				<Label for="syn-words">Synonyms <span class="font-normal text-muted-foreground">· comma-separated</span></Label>
				<Input id="syn-words" bind:value={itemSynonyms} placeholder="blazer, coat, jacket" required />
				{#if parsedSynonyms.length}
					<div class="flex flex-wrap gap-1">{#each parsedSynonyms as s (s)}<Badge variant="secondary" class="font-normal">{s}</Badge>{/each}</div>
				{/if}
			</div>
			<div class="grid gap-2">
				<Label for="syn-root">Root <span class="font-normal text-muted-foreground">· optional, makes it one-way</span></Label>
				<Input id="syn-root" bind:value={itemRoot} placeholder="smart phone" />
				<p class="text-xs text-muted-foreground">
					{itemRoot.trim() ? `Searching "${itemRoot.trim()}" also finds ${parsedSynonyms.join(', ') || '…'}, not the reverse.` : 'Without root, every synonym finds all the others.'}
				</p>
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (itemOpen = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !itemId || parsedSynonyms.length === 0}>Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root bind:open={setOpen}>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header><Dialog.Title>New synonym set</Dialog.Title></Dialog.Header>
		<form class="grid gap-4" onsubmit={createSet}>
			<Input bind:value={newSetName} required pattern={"[^\\/]+"} placeholder="products-synonyms" />
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (setOpen = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !newSetName}>Create</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<LinkCollections bind:open={linkOpen} {cluster} kind="synonym_sets" setName={selectedName} {collections} onsaved={load} />
