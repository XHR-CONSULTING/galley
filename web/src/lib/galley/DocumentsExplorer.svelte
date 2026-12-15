<script lang="ts">
	import { errorMessage } from './api.js';
	import { onDestroy, onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import SearchIcon from '@lucide/svelte/icons/search';
	import Filter from '@lucide/svelte/icons/filter';
	import Columns3 from '@lucide/svelte/icons/columns-3';
	import RotateCw from '@lucide/svelte/icons/rotate-cw';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Copy from '@lucide/svelte/icons/copy';
	import X from '@lucide/svelte/icons/x';
	import PanelLeft from '@lucide/svelte/icons/panel-left';
	import FlaskConical from '@lucide/svelte/icons/flask-conical';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { clusters } from './clusters.svelte';
	import { confirm } from './confirm.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, type Collection, type FacetCount, type Field, type SearchHit, type SearchResult } from './api';
	import { count, plural } from './format';
	import { display } from './display.svelte';
	import { classify, compact, highlightOf, markHtml } from './record';
	import RecordSheet from './RecordSheet.svelte';
	import DocumentDialog from './DocumentDialog.svelte';
	import FacetList from './FacetList.svelte';
	import { disjunctiveCounts, facetClause, facetFields, searchableFields, withOwnCounts, type Selection } from './facets';
	import { cn } from '#lib/utils.js';

	let { cluster, collection }: { cluster: string; collection: Collection } = $props();

	const PAGE_SIZES = [25, 50, 100, 250];
	const NUMERIC = new Set(['int32', 'int64', 'float']);

	let q = $state('');
	let filterBy = $state('');
	let sort = $state<{ field: string; desc: boolean } | null>(null);
	let pageNum = $state(1);
	let perPage = $state(50);
	let selectedFacets = $state<Selection>({});
	const MAX_FACET_VALUES = 50;
	const facetBy = $derived(facetFields(collection).join(','));
	// The facet column is open by default where it fits beside the table; the choice is kept per browser.
	let showFacets = $state(readFacetPref());

	function readFacetPref(): boolean {
		try {
			const v = localStorage.getItem('galley:documents:facets');
			if (v !== null) return v === '1';
		} catch {
			// Storage blocked: fall back to the default.
		}
		return typeof window !== 'undefined' && window.matchMedia('(min-width: 64rem)').matches;
	}

	function toggleFacets() {
		showFacets = !showFacets;
		try {
			localStorage.setItem('galley:documents:facets', showFacets ? '1' : '0');
		} catch {
			// Not kept, still applied.
		}
	}

	let result = $state<SearchResult | null>(null);
	let error = $state('');
	let loading = $state(false);
	let sheetOpen = $state(false);
	let sheetIndex = $state(0);
	let docOpen = $state(false);
	let docTarget = $state<Record<string, unknown> | null>(null);
	let debounce: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(debounce));
	let requestId = 0;

	const prefs = $derived(display.get(collection));
	const fields = $derived(new Map(collection.fields.filter((f) => !f.name.includes('*')).map((f) => [f.name, f])));
	const columns = $derived(prefs.columns.filter((c) => c !== 'id'));
	const queryBy = $derived(searchableFields(collection).join(','));
	/** Every attribute that can be shown as a column: schema fields, then stored-only keys seen in the results. */
	const available = $derived.by(() => {
		const seen = new Set(fields.keys());
		for (const hit of result?.hits ?? []) for (const k of Object.keys(hit.document)) seen.add(k);
		seen.delete('id');
		return [...seen].sort();
	});
	const totalPages = $derived(result ? Math.max(1, Math.ceil(Math.min(result.found, 250 * perPage) / perPage)) : 1);
	const first = $derived(result && result.found ? (pageNum - 1) * perPage + 1 : 0);
	const last = $derived(result ? Math.min(pageNum * perPage, result.found) : 0);

	function sortable(f: Field | undefined): boolean {
		if (!f || f.index === false) return false;
		return f.sort === true || ((NUMERIC.has(f.type) || f.type === 'bool') && f.sort !== false);
	}

	onMount(load);

	// Delete by filter: what the filter and the facets of the search on screen select, not the inputs being typed, so the
	// count confirmed is the count deleted. Typesense deletes by filter only, so not after a text search, which shows
	// other documents than the ones deleted.
	let shown = $state({ filter: '', q: '' });
	const deleteFilter = $derived(shown.filter);
	const canDeleteByFilter = $derived(clusters.feature('delete_by_filter') && clusters.isWritable(cluster, 'documents:delete'));
	let deleting = $state(false);

	async function deleteMatching() {
		if (!result || !deleteFilter || shown.q) return;
		const n = result.found;
		const managed = clusters.managedWarning(cluster, 'documents');
		const ok = await confirm({
			title: `Delete ${plural(n, 'document')} from ${collection.name}?`,
			description: `Every document matching ${deleteFilter} is deleted. This cannot be undone.${managed ? ` ${managed}` : ''}`,
			confirmLabel: 'Delete',
			destructive: true,
			typeToConfirm: String(n)
		});
		if (!ok) return;
		deleting = true;
		try {
			const p = new URLSearchParams({ filter_by: deleteFilter });
			const r = await ts<{ num_deleted: number }>(cluster, `/collections/${encodeURIComponent(collection.name)}/documents?${p}`, { method: 'DELETE' });
			toast.success(`${plural(r.num_deleted, 'document')} deleted`);
			filterBy = '';
			selectedFacets = {};
			pageNum = 1;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			deleting = false;
		}
	}

	/** Search parameters of the current state; facetExcept leaves that facet's own filter out, for disjunctive counts. */
	function buildParams(facetExcept?: string): URLSearchParams {
		const p = new URLSearchParams({ q: q.trim() || '*', per_page: String(perPage), page: String(pageNum) });
		if (queryBy) p.set('query_by', queryBy);
		const filter = [filterBy.trim(), facetClause(selectedFacets, facetExcept)].filter(Boolean).join(' && ');
		if (filter) p.set('filter_by', filter);
		if (sort) p.set('sort_by', `${sort.field}:${sort.desc ? 'desc' : 'asc'}`);
		if (facetBy) {
			p.set('facet_by', facetBy);
			p.set('max_facet_values', String(MAX_FACET_VALUES));
		}
		return p;
	}

	/** Loads the current page again, after a change made elsewhere (import, edit). */
	export async function load() {
		const id = ++requestId;
		loading = true;
		try {
			const params = buildParams();
			const [r, own] = await Promise.all([
				ts<SearchResult>(cluster, `/collections/${encodeURIComponent(collection.name)}/documents/search?${params}`),
				disjunctiveCounts(cluster, collection.name, selectedFacets, buildParams).catch(() => new Map<string, FacetCount>())
			]);
			if (id !== requestId) return;
			result = withOwnCounts(r, own);
			shown = { filter: params.get('filter_by') ?? '', q: q.trim() };
			error = '';
		} catch (e) {
			if (id !== requestId) return;
			error = errorMessage(e);
		} finally {
			if (id === requestId) loading = false;
		}
	}

	function schedule() {
		pageNum = 1;
		clearTimeout(debounce);
		debounce = setTimeout(load, 250);
	}

	function toggleSort(field: string) {
		if (!sortable(fields.get(field))) return;
		sort = sort?.field !== field ? { field, desc: false } : sort.desc ? null : { field, desc: true };
		pageNum = 1;
		load();
	}

	function goTo(p: number) {
		pageNum = p;
		load();
	}

	function toggleColumn(name: string, on: boolean) {
		display.set(collection, { columns: on ? [...columns, name] : columns.filter((c) => c !== name) });
	}

	function open(i: number) {
		sheetIndex = i;
		sheetOpen = true;
	}

	function edit(doc: Record<string, unknown>) {
		sheetOpen = false;
		docTarget = doc;
		docOpen = true;
	}

	async function copyId(e: MouseEvent, id: string) {
		e.stopPropagation();
		await navigator.clipboard.writeText(id);
		toast.success('id copied');
	}

	function cell(hit: SearchHit, key: string): { html?: string; text: string; numeric: boolean; empty: boolean } {
		const value = hit.document[key];
		const kind = classify(key, value);
		const h = q.trim() ? highlightOf(hit, key) : undefined;
		const text = compact(key, value);
		return {
			html: typeof h === 'string' ? markHtml(h) : undefined,
			text,
			numeric: kind === 'number' || kind === 'date',
			empty: kind === 'null' || text === '—'
		};
	}

	function onRowKey(e: KeyboardEvent, i: number) {
		if (e.key === 'Enter' || e.key === ' ') {
			e.preventDefault();
			open(i);
		}
	}
</script>

<div class="grid gap-3">
	<div class="flex flex-wrap items-center gap-2">
		{#if facetBy}
			<Button variant={showFacets ? 'secondary' : 'outline'} size="icon" onclick={toggleFacets} aria-pressed={showFacets} aria-label="Facets" title="Facets">
				<PanelLeft />
			</Button>
		{/if}
		<div class="relative min-w-56 flex-1">
			<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
			<Input
				bind:value={q}
				oninput={schedule}
				placeholder={queryBy ? 'Search documents' : 'No searchable field: browse only'}
				disabled={!queryBy}
				class="pl-8"
				aria-label="Search documents"
			/>
		</div>
		<div class="relative min-w-56 flex-1 lg:max-w-md">
			<Filter class="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-faint" />
			<Input bind:value={filterBy} onchange={schedule} placeholder="filter_by, e.g. price:>10 && in_stock:true" class="pl-8 font-mono text-xs" aria-label="filter_by" />
			{#if filterBy}
				<button class="absolute top-1/2 right-2 -translate-y-1/2 rounded-sm p-0.5 text-faint hover:text-foreground" aria-label="Clear filter" onclick={() => { filterBy = ''; schedule(); }}>
					<X class="size-3.5" />
				</button>
			{/if}
		</div>
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}
					<Button {...props} variant="outline"><Columns3 /> Columns <span class="text-faint tabular-nums">{columns.length}</span></Button>
				{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end" class="max-h-80 w-64">
				<DropdownMenu.Label class="text-xs font-medium text-faint">Shown after id</DropdownMenu.Label>
				{#each available as name (name)}
					<DropdownMenu.CheckboxItem checked={columns.includes(name)} onCheckedChange={(v) => toggleColumn(name, v)} closeOnSelect={false} class="font-mono text-xs">
						{name}
					</DropdownMenu.CheckboxItem>
				{/each}
				<DropdownMenu.Separator />
				<DropdownMenu.Item onSelect={() => display.unset(collection, 'columns')}>Reset to defaults</DropdownMenu.Item>
			</DropdownMenu.Content>
		</DropdownMenu.Root>
		<Button variant="outline" href="/c/{cluster}/search?collection={encodeURIComponent(collection.name)}" title="Tune relevance: every search parameter, request and response">
			<FlaskConical /> <span class="hidden xl:inline">Search Lab</span>
		</Button>
		<Button variant="ghost" size="icon" onclick={load} aria-label="Reload" title="Reload"><RotateCw class={cn(loading && 'animate-spin')} /></Button>
	</div>

	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Title>Typesense rejected the query</Alert.Title>
			<Alert.Description class="font-mono text-xs">{error}</Alert.Description>
		</Alert.Root>
	{/if}

	<div class={cn('grid min-w-0 gap-4', showFacets && facetBy && 'lg:grid-cols-[16rem_minmax(0,1fr)]')}>
	{#if showFacets && facetBy}
		<aside class="max-h-[calc(100svh-19rem)] min-w-0 overflow-y-auto lg:pr-1">
			{#if result?.facet_counts}
				<FacetList facets={result.facet_counts} bind:selected={selectedFacets} maxValues={MAX_FACET_VALUES} onchange={schedule} {cluster} {collection} />
			{:else}
				<div class="grid gap-2">{#each Array(6) as _, i (i)}<Skeleton class="h-6" />{/each}</div>
			{/if}
		</aside>
	{/if}
	<div class="table-frame min-w-0">
		<div class="max-h-[calc(100svh-19rem)] min-h-64 overflow-auto">
			<table class="w-full caption-bottom border-separate border-spacing-0 text-sm">
				<thead class="sticky top-0 z-10 bg-card">
					<tr>
						<th class="sticky left-0 z-10 h-9 border-b bg-card px-3 text-left text-xs font-medium text-muted-foreground">id</th>
						{#each columns as key (key)}
							{@const f = fields.get(key)}
							{@const canSort = sortable(f)}
							<th class={cn('h-9 border-b px-3 text-left text-xs font-medium whitespace-nowrap text-muted-foreground', f && NUMERIC.has(f.type) && 'text-right')}>
								{#if canSort}
									<button
										class={cn('inline-flex items-center gap-1 font-mono hover:text-foreground', sort?.field === key && 'text-foreground')}
										onclick={() => toggleSort(key)}
										title="Sort by {key}"
									>
										{key}
										{#if sort?.field === key}{#if sort.desc}<ArrowDown class="size-3" />{:else}<ArrowUp class="size-3" />{/if}{/if}
									</button>
								{:else}
									<span class="font-mono">{key}</span>
								{/if}
								{#if f}<span class="ml-1.5 font-mono text-2xs font-normal text-faint">{f.type}</span>{/if}
							</th>
						{/each}
					</tr>
				</thead>
				<tbody class={cn('transition-opacity', loading && result && 'opacity-60')}>
					{#if !result && !error}
						{#each Array(10) as _, i (i)}
							<tr>
								<td class="h-10 border-b px-3"><Skeleton class="h-4 w-16" /></td>
								{#each columns as key (key)}<td class="h-10 border-b px-3"><Skeleton class="h-4 w-full max-w-40" /></td>{/each}
							</tr>
						{/each}
					{/if}
					{#each result?.hits ?? [] as hit, i (hit.document.id)}
						{@const selected = sheetOpen && sheetIndex === i}
						<tr
							class={cn('group cursor-pointer outline-none hover:bg-hover/40 focus-visible:bg-hover/60', selected && 'bg-primary-soft/60 hover:bg-primary-soft/60')}
							tabindex="0"
							aria-selected={selected}
							onclick={() => open(i)}
							onkeydown={(e) => onRowKey(e, i)}
						>
							<td class={cn('sticky left-0 h-10 border-b bg-card px-3 group-hover:bg-[color-mix(in_oklab,var(--hover)_40%,var(--card))]', selected && 'bg-primary-soft')}>
								<span class="flex items-center gap-1 font-mono text-xs text-muted-foreground">
									<span class="max-w-40 truncate">{hit.document.id}</span>
									<button class="rounded-sm p-0.5 text-faint opacity-0 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100" aria-label="Copy id" onclick={(e) => copyId(e, String(hit.document.id))}>
										<Copy class="size-3" />
									</button>
								</span>
							</td>
							{#each columns as key (key)}
								{@const c = cell(hit, key)}
								<td class={cn('h-10 max-w-[22rem] truncate border-b px-3 whitespace-nowrap', c.numeric && 'text-right tabular-nums', c.empty && 'text-faint')} title={c.empty ? undefined : c.text}>
									{#if c.html}
										<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped by markHtml -->
										{@html c.html}
									{:else}
										{c.text}
									{/if}
								</td>
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
			{#if result && result.hits.length === 0}
				<div class="grid place-items-center gap-1 px-6 py-16 text-center">
					<p class="font-medium">{collection.num_documents === 0 ? 'This collection is empty' : 'No document matches'}</p>
					<p class="text-sm text-muted-foreground">
						{collection.num_documents === 0 ? 'Add a document or import a JSONL file.' : 'Change the search, the filter or the facets.'}
					</p>
				</div>
			{/if}
		</div>

		<div class="flex flex-wrap items-center justify-between gap-2 border-t px-3 py-2 text-xs text-muted-foreground">
			<span class="tabular-nums">
				{#if result}
					{count(first)}–{count(last)} of <span class="text-foreground">{count(result.found)}</span>
					<span class="text-faint">· {result.search_time_ms} ms</span>
					{#if canDeleteByFilter && deleteFilter && result.found > 0}
						<Button
							variant="ghost"
							size="sm"
							class="ml-1 h-7 px-2 text-xs text-destructive hover:text-destructive"
							disabled={deleting || !!shown.q}
							title={shown.q ? 'Clear the search first: documents are deleted by filter only' : `Delete every document matching ${deleteFilter}`}
							onclick={deleteMatching}><Trash2 class="size-3.5" /> Delete these {count(result.found)}</Button
						>
					{/if}
				{/if}
			</span>
			<div class="flex items-center gap-2">
				<span class="text-faint">Rows</span>
				<Select.Root type="single" value={String(perPage)} onValueChange={(v) => { perPage = Number(v); pageNum = 1; load(); }}>
					<Select.Trigger size="sm" class="h-7 w-18 text-xs">{perPage}</Select.Trigger>
					<Select.Content>
						{#each PAGE_SIZES as n (n)}<Select.Item value={String(n)} label={String(n)} class="text-xs" />{/each}
					</Select.Content>
				</Select.Root>
				<Button variant="ghost" size="icon-sm" disabled={pageNum <= 1} onclick={() => goTo(pageNum - 1)} aria-label="Previous page"><ChevronLeft /></Button>
				<span class="tabular-nums">{pageNum} / {totalPages}</span>
				<Button variant="ghost" size="icon-sm" disabled={pageNum >= totalPages} onclick={() => goTo(pageNum + 1)} aria-label="Next page"><ChevronRight /></Button>
			</div>
		</div>
	</div>
	</div>
</div>

<RecordSheet bind:open={sheetOpen} bind:index={sheetIndex} {cluster} {collection} hits={result?.hits ?? []} {prefs} onedit={edit} onchange={load} />
<DocumentDialog bind:open={docOpen} {cluster} {collection} document={docTarget} startEditing onchange={load} />
