<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Pin from '@lucide/svelte/icons/pin';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import Link2 from '@lucide/svelte/icons/link-2';
	import Play from '@lucide/svelte/icons/play';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import Database from '@lucide/svelte/icons/database';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { ts, errorMessage, type Collection, type CurationItem, type CurationSet, type SearchResult } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { date, plural } from '#lib/galley/format.js';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';
	import { collectionHref } from '#lib/galley/collections.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import ManagedNotice from '#lib/galley/ManagedNotice.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import JsonEditor from '#lib/galley/JsonEditor.svelte';
	import LinkCollections from '#lib/galley/LinkCollections.svelte';
	import { cn } from '#lib/utils.js';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'curation_sets:upsert'));
	const template = (id: string) =>
		JSON.stringify(
			{ id, rule: { query: 'apple', match: 'exact' }, includes: [{ id: '422', position: 1 }], excludes: [{ id: '287' }] },
			null,
			2
		);

	let sets = $state<CurationSet[] | null>(null);
	let collections = $state<Collection[]>([]);
	let error = $state('');
	let selectedName = $state(page.url.searchParams.get('set') ?? '');

	let itemOpen = $state(false);
	let itemEditing = $state(false);
	let itemJson = $state('');
	let setOpen = $state(false);
	let newSetName = $state('');
	let linkOpen = $state(false);
	let saving = $state(false);

	let previewCollection = $state('');
	let previewQuery = $state('');
	let preview = $state<SearchResult | null>(null);
	let previewError = $state('');

	const masterItems = $derived(
		(sets ?? []).map((set) => {
			const uses = collections.filter((c) => c.curation_sets?.includes(set.name)).length;
			return { name: set.name, count: set.items.length, hint: uses ? plural(uses, 'collection') : 'not linked', warn: !uses };
		})
	);
	const selected = $derived(sets?.find((s) => s.name === selectedName) ?? null);
	const linked = $derived(collections.filter((c) => c.curation_sets?.includes(selectedName)));
	const rules = $derived([...(selected?.items ?? [])].sort((a, b) => a.id.localeCompare(b.id)));
	const parsedItem = $derived.by((): { item?: CurationItem; error?: string } => {
		try {
			const item = JSON.parse(itemJson) as CurationItem;
			if (!item.id) return { error: 'id is required' };
			if (!item.rule || (!item.rule.query && !item.rule.filter_by && !item.rule.tags)) return { error: 'rule needs a query, a filter_by or tags' };
			return { item };
		} catch (e) {
			return { error: errorMessage(e) };
		}
	});
	const previewTarget = $derived(collections.find((c) => c.name === previewCollection));
	const previewTitle = $derived(previewTarget?.fields.find((f) => f.type === 'string' && f.index !== false)?.name ?? 'id');

	async function load() {
		try {
			[sets, collections] = await Promise.all([
				ts<CurationSet[]>(cluster, '/curation_sets').then((r) => r.sort((a, b) => a.name.localeCompare(b.name))),
				ts<Collection[]>(cluster, '/collections')
			]);
			if (!sets.some((s) => s.name === selectedName)) selectedName = sets[0]?.name ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	/** rule-N with the first N no rule of the set uses. */
	function nextRuleId(): string {
		const ids = new Set(selected?.items.map((i) => i.id));
		let n = ids.size + 1;
		while (ids.has(`rule-${n}`)) n++;
		return `rule-${n}`;
	}

	function editItem(item: CurationItem | null) {
		itemEditing = !!item;
		itemJson = item ? JSON.stringify(item, null, 2) : template(nextRuleId());
		previewQuery = item?.rule.query ?? '';
		if (!linked.some((c) => c.name === previewCollection)) previewCollection = linked[0]?.name ?? '';
		preview = null;
		itemOpen = true;
	}

	async function runPreview() {
		if (!previewTarget) return;
		const params = new URLSearchParams({
			q: previewQuery || '*',
			query_by: previewTarget.fields.filter((f) => (f.type === 'string' || f.type === 'string[]') && f.index !== false && !f.name.includes('.*')).map((f) => f.name).join(','),
			per_page: '10'
		});
		const filter = parsedItem.item?.rule.filter_by;
		if (filter) params.set('filter_by', filter);
		try {
			preview = await ts<SearchResult>(cluster, `/collections/${encodeURIComponent(previewTarget.name)}/documents/search?${params}`);
			previewError = '';
		} catch (e) {
			previewError = errorMessage(e);
		}
	}

	async function saveItem() {
		const item = parsedItem.item;
		if (!item) return;
		if (!itemEditing && selected?.items.some((i) => i.id === item.id)) return toast.error(`${item.id} already exists in ${selectedName}`);
		saving = true;
		try {
			const { id, ...body } = item;
			await ts(cluster, `/curation_sets/${encodeURIComponent(selectedName)}/items/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(body) });
			toast.success(`Rule ${id} saved`);
			itemEditing = true;
			await load();
			if (previewTarget) await runPreview();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function removeItem(item: CurationItem) {
		if (!(await confirmDelete(cluster, `/curation_sets/${encodeURIComponent(selectedName)}/items/${encodeURIComponent(item.id)}`, { title: `Delete rule ${item.id}?` }, `Rule ${item.id} deleted`))) return;
		await load();
	}

	async function createSet(event: SubmitEvent) {
		event.preventDefault();
		if (sets?.some((s) => s.name === newSetName)) return toast.error(`A curation set named ${newSetName} already exists`);
		saving = true;
		try {
			await ts(cluster, `/curation_sets/${encodeURIComponent(newSetName)}`, { method: 'PUT', body: JSON.stringify({ items: [] }) });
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
		if (!(await confirmDelete(cluster, `/curation_sets/${encodeURIComponent(selectedName)}`, {
			title: `Delete curation set ${selectedName}?`,
			description: linked.length ? `Its rules stop applying to ${linked.map((c) => c.name).join(', ')}.` : 'Its rules are deleted.',
			confirmLabel: 'Delete set',
			typeToConfirm: selectedName
		}, `Set ${selectedName} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Curations" description="Pin, hide or re-sort results for specific queries or filters">
		{#snippet actions()}
			{#if writable}<Button variant="outline" onclick={() => (setOpen = true)}><Plus /> New set</Button>{/if}
		{/snippet}
	</PageHeader>

	<ManagedNotice {cluster} resource="curations" />

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if sets && sets.length === 0}
		<EmptyState icon={Pin} title="No curation set" description="Create a set, add rules, then link it to collections" />
	{:else if sets}
		<MasterDetail items={masterItems} bind:selected={selectedName} label="Curation sets">
			{#snippet detail()}
				{#if selected}
					<DetailHeader title={selected.name}>
						{#snippet meta()}
							<span class="tabular-nums">{plural(selected.items.length, 'rule')}</span>
							<span class="text-faint">·</span>
							{#if linked.length}
								<span>applies to</span>
								{#each linked as c (c.name)}
									<a href={collectionHref(cluster, c.name)} class="chip gap-1 text-muted-foreground hover:text-foreground"><Database class="size-3" />{c.name}</a>
								{/each}
							{:else}
								<span class="inline-flex items-center gap-1.5 text-warning"><TriangleAlert class="size-3.5" /> Linked to no collection: these rules are not used.</span>
							{/if}
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete set" title="Delete set" onclick={removeSet}><Trash2 /></Button>
								<Button variant="outline" onclick={() => (linkOpen = true)}><Link2 /> Collections</Button>
								<Button onclick={() => editItem(null)}><Plus /> Rule</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					<div class="table-frame">
						<Table.Root>
							<Table.Header>
								<Table.Row>
									<Table.Head class="w-44">ID</Table.Head>
									<Table.Head>When</Table.Head>
									<Table.Head>Then</Table.Head>
									<Table.Head class="w-40">Active</Table.Head>
									<Table.Head class="w-20"><span class="sr-only">Actions</span></Table.Head>
								</Table.Row>
							</Table.Header>
							<Table.Body>
								{#each rules as item (item.id)}
									{@const expired = !!item.effective_to_ts && item.effective_to_ts < Date.now() / 1000}
									<Table.Row class={cn('group cursor-pointer', expired && 'text-muted-foreground')} onclick={() => editItem(item)}>
										<Table.Cell class="max-w-44 truncate align-top font-mono text-xs" title={item.id}>{item.id}</Table.Cell>
										<Table.Cell class="align-top whitespace-normal">
											<div class="flex flex-wrap items-center gap-1.5 text-sm">
												{#if item.rule.query}
													<span class="text-xs text-faint">query {item.rule.match ?? 'exact'}</span>
													<span class="chip is-match">{item.rule.query}</span>
												{/if}
												{#if item.rule.filter_by}
													<span class="text-xs text-faint">filter</span>
													<code class="chip font-mono">{item.rule.filter_by}</code>
												{/if}
												{#each item.rule.tags ?? [] as tag (tag)}<span class="chip">#{tag}</span>{/each}
											</div>
										</Table.Cell>
										<Table.Cell class="align-top whitespace-normal">
											<div class="grid gap-1 text-xs">
												{#if item.includes?.length}
													<span class="flex flex-wrap items-center gap-1"><Pin class="size-3.5 text-success" aria-label="Pins" />
														{#each item.includes as inc (inc.id)}<span class="chip font-mono"><span class="mr-1 text-faint">#{inc.position}</span>{inc.id}</span>{/each}
													</span>
												{/if}
												{#if item.excludes?.length}
													<span class="flex flex-wrap items-center gap-1"><EyeOff class="size-3.5 text-destructive" aria-label="Hides" />
														{#each item.excludes as exc (exc.id)}<span class="chip font-mono">{exc.id}</span>{/each}
													</span>
												{/if}
												{#if item.filter_by}<span class="text-muted-foreground">filter_by <code class="font-mono text-foreground">{item.filter_by}</code></span>{/if}
												{#if item.sort_by}<span class="text-muted-foreground">sort_by <code class="font-mono text-foreground">{item.sort_by}</code></span>{/if}
												{#if item.replace_query}<span class="text-muted-foreground">replace query with “{item.replace_query}”</span>{/if}
											</div>
										</Table.Cell>
										<Table.Cell class="align-top text-xs">
											{#if expired}
												<Badge variant="secondary">expired</Badge>
											{:else if item.effective_from_ts || item.effective_to_ts}
												<span class="grid text-muted-foreground">
													{#if item.effective_from_ts}<span>from {date(item.effective_from_ts)}</span>{/if}
													{#if item.effective_to_ts}<span>until {date(item.effective_to_ts)}</span>{/if}
												</span>
											{:else}
												<span class="text-faint">always</span>
											{/if}
										</Table.Cell>
										<Table.Cell class="text-right align-top">
											<span class="inline-flex opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
												<Button variant="ghost" size="icon-sm" aria-label="{writable ? 'Edit' : 'View'} {item.id}" onclick={(e: MouseEvent) => { e.stopPropagation(); editItem(item); }}><Pencil /></Button>
												{#if writable}
													<Button variant="ghost" size="icon-sm" aria-label="Delete {item.id}" onclick={(e: MouseEvent) => { e.stopPropagation(); removeItem(item); }}><Trash2 /></Button>
												{/if}
											</span>
										</Table.Cell>
									</Table.Row>
								{:else}
									<Table.Row class="hover:bg-transparent">
										<Table.Cell colspan={5} class="py-12 text-center text-sm text-muted-foreground">No rule in this set yet</Table.Cell>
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
	<Dialog.Content class="max-h-[92vh] overflow-auto sm:max-w-5xl">
		<Dialog.Header>
			<Dialog.Title>{itemEditing ? 'Edit rule' : `New rule in ${selectedName}`}</Dialog.Title>
			<Dialog.Description>
				Fields: rule (query + match, filter_by, tags), includes, excludes, filter_by, sort_by, replace_query, remove_matched_tokens,
				filter_curated_hits, effective_from_ts, effective_to_ts, stop_processing.
			</Dialog.Description>
		</Dialog.Header>
		<div class="grid gap-4 lg:grid-cols-2">
			<div class="grid content-start gap-2">
				<JsonEditor bind:value={itemJson} class="h-96" readonly={!writable} />
				{#if parsedItem.error}<p class="text-xs text-destructive">{parsedItem.error}</p>{/if}
			</div>
			<div class="grid content-start gap-3 rounded-lg border p-3">
				<p class="text-sm font-medium">Live results</p>
				{#if linked.length}
					<div class="flex gap-2">
						<Select.Root type="single" bind:value={previewCollection}>
							<Select.Trigger class="w-44 shrink-0">{previewCollection}</Select.Trigger>
							<Select.Content>
								{#each linked as c (c.name)}<Select.Item value={c.name} label={c.name} />{/each}
							</Select.Content>
						</Select.Root>
						<Input bind:value={previewQuery} placeholder="query" onkeydown={(e) => e.key === 'Enter' && runPreview()} />
						<Button variant="outline" size="icon" aria-label="Run" onclick={runPreview}><Play /></Button>
					</div>
					<p class="text-xs text-muted-foreground">Shows the rules as saved. Save, then run to check the effect.</p>
					{#if previewError}<p class="text-xs text-destructive">{previewError}</p>{/if}
					{#if preview}
						<ol class="grid gap-1 text-sm">
							{#each preview.hits as hit, i (hit.document.id)}
								<li class={cn('flex items-center gap-2 rounded px-2 py-1', hit.curated && 'bg-success/10')}>
									<span class="w-5 text-right text-xs tabular-nums text-muted-foreground">{i + 1}</span>
									<span class="flex-1 truncate">{String(hit.document[previewTitle] ?? hit.document.id)}</span>
									<span class="font-mono text-xs text-muted-foreground">{hit.document.id}</span>
									{#if hit.curated}<Pin class="size-3.5 text-success" />{/if}
								</li>
							{:else}
								<li class="text-muted-foreground">No result</li>
							{/each}
						</ol>
					{/if}
				{:else}
					<p class="text-sm text-muted-foreground">Link this set to a collection to preview its results</p>
				{/if}
			</div>
		</div>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (itemOpen = false)}>Close</Button>
			{#if writable}<Button disabled={saving || !parsedItem.item} onclick={saveItem}>Save rule</Button>{/if}
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root bind:open={setOpen}>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header><Dialog.Title>New curation set</Dialog.Title></Dialog.Header>
		<form class="grid gap-4" onsubmit={createSet}>
			<Input bind:value={newSetName} required pattern={"[^\\/]+"} placeholder="products-curation" />
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (setOpen = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !newSetName}>Create</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<LinkCollections bind:open={linkOpen} {cluster} kind="curation_sets" setName={selectedName} {collections} onsaved={load} />
