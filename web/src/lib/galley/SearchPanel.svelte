<script lang="ts">
	import { errorMessage } from './api.js';
	import { onDestroy, onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import SearchIcon from '@lucide/svelte/icons/search';
	import Copy from '@lucide/svelte/icons/copy';
	import Check from '@lucide/svelte/icons/check';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal';
	import Pin from '@lucide/svelte/icons/pin';
	import LayoutList from '@lucide/svelte/icons/layout-list';
	import Braces from '@lucide/svelte/icons/braces';
	import Settings2 from '@lucide/svelte/icons/settings-2';
	import ImageOff from '@lucide/svelte/icons/image-off';
	import FileJson from '@lucide/svelte/icons/file-json';
	import Code from '@lucide/svelte/icons/code';
	import Bookmark from '@lucide/svelte/icons/bookmark';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { clusters } from './clusters.svelte';
	import { confirm } from './confirm.svelte';
	import ManagedNotice from './ManagedNotice.svelte';
	import { baseName } from './collections';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ts, type Collection, type FacetCount, type Preset, type SearchHit, type SearchResult } from './api';
	import { count } from './format';
	import { display } from './display.svelte';
	import { compact, fillTemplate, highlightOf, markHtml, plain } from './record';
	import DocumentDialog from './DocumentDialog.svelte';
	import RecordSheet from './RecordSheet.svelte';
	import DisplaySettings from './DisplaySettings.svelte';
	import JsonView from './JsonView.svelte';
	import FacetList from './FacetList.svelte';
	import { disjunctiveCounts, facetClause, facetFields, searchableFields, withOwnCounts, type Selection } from './facets';
	import { cn } from '#lib/utils.js';

	let {
		cluster,
		collection,
		lab = false
	}: {
		cluster: string;
		collection: Collection;
		/** Search Lab layout: parameters and request details open from the start. */
		lab?: boolean;
	} = $props();


	let q = $state('*');
	let queryBy = $state('');
	let filterBy = $state('');
	let sortBy = $state('');
	let facetBy = $state('');
	let maxFacetValues = $state(50);
	let preset = $state(typeof window !== 'undefined' ? (new URL(window.location.href).searchParams.get('preset') ?? '') : '');
	let perPage = $state(20);
	let pageNum = $state(1);
	// In the Lab, the side column opens by itself only where it fits next to the results.
	// svelte-ignore state_referenced_locally
	const wide = lab && typeof window !== 'undefined' && window.matchMedia('(min-width: 80rem)').matches;
	// svelte-ignore state_referenced_locally
	let showParams = $state(wide || !!preset);
	let showRequest = $state(wide);
	/** Whole response as returned by Typesense, in place of the hits. */
	let raw = $state(false);
	let selectedFacets = $state<Selection>({});

	let result = $state<SearchResult | null>(null);
	let searchError = $state('');
	let searching = $state(false);
	let docOpen = $state(false);
	let docTarget = $state<Record<string, unknown> | null>(null);
	let sheetOpen = $state(false);
	let sheetIndex = $state(0);
	let displayOpen = $state(false);
	let brokenImages = $state<Record<string, boolean>>({});
	let copied = $state(false);
	let debounce: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(debounce));
	let requestId = 0;

	const prefs = $derived(display.get(collection));
	const name = $derived(collection.name);

	const facetFilter = $derived(facetClause(selectedFacets));

	function buildParams(facetExcept?: string): URLSearchParams {
		const p = new URLSearchParams({ q: q || '*', query_by: queryBy, per_page: String(perPage), page: String(pageNum) });
		if (preset.trim()) p.set('preset', preset.trim());
		const filter = [filterBy.trim(), facetClause(selectedFacets, facetExcept)].filter(Boolean).join(' && ');
		if (filter) p.set('filter_by', filter);
		if (sortBy.trim()) p.set('sort_by', sortBy.trim());
		if (facetBy.trim()) p.set('facet_by', facetBy.trim());
		if (facetBy.trim() && maxFacetValues) p.set('max_facet_values', String(maxFacetValues));
		return p;
	}

	const params = $derived(buildParams());

	const endpoint = $derived(`/collections/${encodeURIComponent(name)}/documents/search`);
	const curl = $derived(
		`curl -H "X-TYPESENSE-API-KEY: $TYPESENSE_API_KEY" \\\n  "$TYPESENSE_URL/collections/${encodeURIComponent(name)}/documents/search?${params.toString()}"`
	);

	const totalPages = $derived(result ? Math.max(1, Math.ceil(Math.min(result.found, 250 * perPage) / perPage)) : 1);
	const hasFacets = $derived(!!result?.facet_counts?.length || !!facetFilter);

	onMount(() => {
		queryBy = searchableFields(collection).join(',');
		facetBy = facetFields(collection).join(',');
		search();
	});

	/** Runs the search again, after a change made elsewhere (import, edit). */
	export async function search() {
		const id = ++requestId;
		searching = true;
		try {
			const [r, own] = await Promise.all([
				ts<SearchResult>(cluster, `/collections/${encodeURIComponent(name)}/documents/search?${params.toString()}`),
				disjunctiveCounts(cluster, name, selectedFacets, buildParams).catch(() => new Map<string, FacetCount>())
			]);
			if (id !== requestId) return;
			result = withOwnCounts(r, own);
			searchError = '';
		} catch (e) {
			if (id !== requestId) return;
			searchError = errorMessage(e);
		} finally {
			if (id === requestId) searching = false;
		}
	}

	function schedule(resetPage = true) {
		if (resetPage) pageNum = 1;
		clearTimeout(debounce);
		debounce = setTimeout(search, 250);
	}

	function goTo(p: number) {
		pageNum = p;
		search();
	}

	async function copyCurl() {
		await navigator.clipboard.writeText(curl);
		copied = true;
		toast.success('Query copied as curl');
		setTimeout(() => (copied = false), 1500);
	}

	// Save as preset: the parameters of this search, stored under a name.
	const canSavePreset = $derived(clusters.feature('save_preset') && clusters.isWritable(cluster, 'presets:upsert'));
	let presetOpen = $state(false);
	let presetName = $state('');
	let presetWithQuery = $state(false);
	let presetWithCollection = $state(false);
	let presetSaving = $state(false);

	/** What the preset will hold: the preset in use, overridden by the parameters set here, as the search does. */
	async function presetValue(): Promise<Record<string, unknown>> {
		let value: Record<string, unknown> = {};
		if (preset.trim()) {
			try {
				value = { ...(await ts<Preset>(cluster, `/presets/${encodeURIComponent(preset.trim())}`)).value };
			} catch {
				// A preset that does not exist adds nothing.
			}
		}
		for (const [k, v] of buildParams().entries()) {
			if (k === 'preset' || k === 'page' || (k === 'q' && !presetWithQuery)) continue;
			value[k] = /^\d+$/.test(v) && k !== 'q' ? Number(v) : v;
		}
		if (presetWithCollection) value.collection = name;
		return value;
	}

	function openSavePreset() {
		presetName = preset.trim() || `${baseName(name)}-search`;
		presetOpen = true;
	}

	async function savePreset(event: SubmitEvent) {
		event.preventDefault();
		const id = presetName.trim();
		presetSaving = true;
		try {
			const exists = await ts<Preset>(cluster, `/presets/${encodeURIComponent(id)}`).then(() => true, () => false);
			if (exists && !(await confirm({ title: `Replace preset ${id}?`, description: 'Searches using it get the new parameters at once.', confirmLabel: 'Replace' }))) return;
			await ts(cluster, `/presets/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify({ value: await presetValue() }) });
			toast.success(`Preset ${id} saved: search with preset=${id}`);
			presetOpen = false;
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			presetSaving = false;
		}
	}

	function openRecord(i: number) {
		sheetIndex = i;
		sheetOpen = true;
	}

	function editRecord(doc: Record<string, unknown>) {
		sheetOpen = false;
		docTarget = doc;
		docOpen = true;
	}

	function cardTitle(hit: SearchHit): string {
		const field = prefs.title ?? 'id';
		const h = highlightOf(hit, field);
		return markHtml(typeof h === 'string' ? h : plain(hit.document[field] ?? hit.document.id));
	}
</script>

{#snippet param(id: string, label: string, hint: string)}
	<div class="grid gap-1.5">
		<Label for={id} class="font-mono text-xs">{label}</Label>
		{#if id === 'query_by'}
			<Input {id} bind:value={queryBy} onchange={() => schedule()} class="font-mono text-xs" />
		{:else if id === 'filter_by'}
			<Input {id} bind:value={filterBy} onchange={() => schedule()} placeholder="price:>10 && in_stock:true" class="font-mono text-xs" />
		{:else if id === 'sort_by'}
			<Input {id} bind:value={sortBy} onchange={() => schedule()} placeholder="_text_match:desc" class="font-mono text-xs" />
		{:else if id === 'facet_by'}
			<Input {id} bind:value={facetBy} onchange={() => schedule()} class="font-mono text-xs" />
		{:else if id === 'max_facet_values'}
			<Input {id} type="number" min="1" max="1000" bind:value={maxFacetValues} onchange={() => schedule()} />
		{:else if id === 'preset'}
			<Input {id} bind:value={preset} onchange={() => schedule()} placeholder="none" class="font-mono text-xs" />
		{:else}
			<Input {id} type="number" min="1" max="250" bind:value={perPage} onchange={() => schedule()} />
		{/if}
		<p class="text-xs text-faint">{hint}</p>
	</div>
{/snippet}

<div class="grid min-w-0 gap-4">
	<div class="flex gap-2">
		<div class="relative flex-1">
			<SearchIcon class="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-faint" />
			<Input bind:value={q} oninput={() => schedule()} placeholder="Search… (* for everything)" class="h-10 pl-9 text-base md:text-base" />
		</div>
		<Button variant={showParams ? 'secondary' : 'outline'} class="h-10" onclick={() => (showParams = !showParams)} aria-expanded={showParams}>
			<SlidersHorizontal /> <span class="hidden sm:inline">Parameters</span>
		</Button>
		<Button variant={showRequest ? 'secondary' : 'outline'} class="h-10" onclick={() => (showRequest = !showRequest)} aria-expanded={showRequest}>
			<Code /> <span class="hidden sm:inline">Request</span>
		</Button>
		<Button variant="outline" class="h-10" onclick={copyCurl}>
			{#if copied}<Check />{:else}<Copy />{/if}
			<span class="hidden sm:inline">curl</span>
		</Button>
	</div>

	{#if searchError}
		<Alert.Root variant="destructive">
			<Alert.Title>Typesense rejected the search</Alert.Title>
			<Alert.Description class="font-mono text-xs">{searchError}</Alert.Description>
		</Alert.Root>
	{/if}

	<div class={cn('grid min-w-0 gap-6', lab && (showParams || showRequest) && 'xl:grid-cols-[minmax(0,1fr)_24rem]')}>
		{#if showParams || showRequest}
			<div class={cn('grid min-w-0 content-start gap-4', lab && 'xl:sticky xl:top-16 xl:order-last xl:max-h-[calc(100svh-5rem)] xl:self-start xl:overflow-y-auto')}>
			{#if showRequest}
				<div class="grid min-w-0 gap-3 rounded-lg border bg-card p-4">
					<div class="flex min-w-0 items-center gap-2 font-mono text-xs">
						<span class="rounded-sm bg-primary-soft px-1.5 leading-5 font-semibold text-primary">GET</span>
						<span class="truncate text-muted-foreground">{endpoint}</span>
						{#if result}
							<span class="ml-auto shrink-0 font-sans text-faint tabular-nums">{result.search_time_ms} ms · {count(result.found)} found</span>
						{/if}
					</div>
					<dl class="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-4 gap-y-1 font-mono text-xs">
						{#each [...params.entries()] as [k, v] (k)}
							<dt class="text-faint">{k}</dt>
							<dd class="break-all text-foreground">{v}</dd>
						{/each}
					</dl>
					<div class="group relative min-w-0">
						<pre class="overflow-x-auto rounded-md border bg-background p-3 font-mono text-xs leading-relaxed text-muted-foreground">{curl}</pre>
						<Button size="icon-sm" variant="ghost" class="absolute top-1.5 right-1.5 opacity-0 group-hover:opacity-100 focus-visible:opacity-100" onclick={copyCurl} aria-label="Copy as curl">
							{#if copied}<Check />{:else}<Copy />{/if}
						</Button>
					</div>
				</div>
			{/if}

			{#if showParams}
				<div class={cn('grid gap-4 rounded-lg border bg-card p-4 sm:grid-cols-2', lab ? 'xl:grid-cols-1' : 'lg:grid-cols-3')}>
					{@render param('query_by', 'query_by', 'Fields searched, in priority order')}
					{@render param('filter_by', 'filter_by', 'Combined with the selected facets')}
					{@render param('sort_by', 'sort_by', 'Empty = relevance')}
					{@render param('facet_by', 'facet_by', 'Facets shown on the left')}
					{@render param('max_facet_values', 'max_facet_values', 'Values returned per facet (Typesense default: 10)')}
					{@render param('preset', 'preset', 'Stored parameters, overridden by the ones above')}
					{@render param('per_page', 'per_page', '1 to 250')}
					{#if canSavePreset}
						<Button variant="outline" class="sm:col-span-full" onclick={openSavePreset}><Bookmark /> Save as preset</Button>
					{/if}
				</div>
			{/if}
			</div>
		{/if}

		<div class={cn('grid min-w-0 gap-6', hasFacets && 'lg:grid-cols-[16rem_minmax(0,1fr)]')}>
			<aside class={cn(!hasFacets && 'hidden')}>
				<FacetList facets={result?.facet_counts ?? []} bind:selected={selectedFacets} maxValues={maxFacetValues} onchange={() => schedule()} {cluster} {collection} />
			</aside>

			<section class="grid min-w-0 content-start gap-3">
				<div class="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
					<span>
						{#if result}
							<span class="font-medium text-foreground tabular-nums">{count(result.found)}</span> {result.found === 1 ? 'result' : 'results'}
							<span class="text-faint">of {count(result.out_of)} · {result.search_time_ms} ms</span>
						{/if}
						{#if searching}<span class="ml-2 text-faint">searching…</span>{/if}
					</span>
					<span class="flex items-center gap-2">
						<span class="seg">
							<button class={!raw && prefs.view === 'cards' ? 'is-on' : ''} onclick={() => { raw = false; display.set(collection, { view: 'cards' }); }} aria-pressed={!raw && prefs.view === 'cards'}><LayoutList class="size-3.5" /> Records</button>
							<button class={!raw && prefs.view === 'json' ? 'is-on' : ''} onclick={() => { raw = false; display.set(collection, { view: 'json' }); }} aria-pressed={!raw && prefs.view === 'json'}><Braces class="size-3.5" /> JSON</button>
							<button class={raw ? 'is-on' : ''} onclick={() => (raw = true)} aria-pressed={raw} title="Whole response, as returned by Typesense"><FileJson class="size-3.5" /> Raw</button>
						</span>
						<Button variant="outline" size="sm" onclick={() => (displayOpen = true)}><Settings2 /> Display</Button>
					</span>
				</div>

				{#if raw}
					{#if result}
						<JsonView value={result} class={cn('max-h-[calc(100svh-16rem)] text-xs transition-opacity', searching && 'opacity-60')} />
					{/if}
				{:else if prefs.view === 'json'}
					<div class={cn('grid gap-2 transition-opacity', searching && 'opacity-60')}>
						{#each result?.hits ?? [] as hit, i (hit.document.id)}
							<div class="group relative">
								<JsonView value={hit.document} class="max-h-80 text-xs" />
								<Button size="sm" variant="secondary" class="absolute top-2 right-2 opacity-0 group-hover:opacity-100" onclick={() => openRecord(i)}>Open</Button>
							</div>
						{/each}
					</div>
				{:else}
					<div class={cn('grid gap-2 transition-opacity', searching && 'opacity-60')}>
						{#each result?.hits ?? [] as hit, i (hit.document.id)}
							{@const image = prefs.image ? fillTemplate(prefs.image, hit.document) : ''}
							<button class="record-card" onclick={() => openRecord(i)}>
								{#if prefs.image}
									<span class="record-thumb">
										{#if image && !brokenImages[image]}
											<img src={image} alt="" loading="lazy" onerror={() => (brokenImages[image] = true)} />
										{:else}
											<ImageOff class="size-4 text-faint" />
										{/if}
									</span>
								{/if}
								<span class="grid min-w-0 flex-1 gap-2">
									<span class="flex min-w-0 items-baseline gap-2">
										<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped by markHtml -->
										<span class="truncate font-medium">{@html cardTitle(hit)}</span>
										<span class="id-chip shrink-0"><span class="opacity-60">id</span>{hit.document.id}</span>
										{#if hit.curated}<Pin class="size-3.5 shrink-0 text-success" aria-label="Pinned by a curation" />{/if}
									</span>
									{#if prefs.attributes.length}
										<span class="record-attrs">
											{#each prefs.attributes as key (key)}
												{@const h = highlightOf(hit, key)}
												<span class="min-w-0">
													<span class="block truncate font-mono text-2xs text-faint">{key}</span>
													<span class={cn('block truncate text-sm', h && 'text-primary')}>{compact(key, hit.document[key])}</span>
												</span>
											{/each}
										</span>
									{/if}
								</span>
								<span class="hidden shrink-0 flex-col items-end gap-1 self-start text-right sm:flex">
									<span class="text-xs text-faint tabular-nums">#{(pageNum - 1) * perPage + i + 1}</span>
									{#if hit.text_match}
										<span class="font-mono text-2xs text-faint" title="text_match score">{hit.text_match}</span>
									{/if}
								</span>
							</button>
						{:else}
							{#if result}
								<p class="rounded-lg border border-dashed p-10 text-center text-sm text-muted-foreground">No document matches this search</p>
							{/if}
						{/each}
					</div>
				{/if}

				{#if result && totalPages > 1}
					<div class="flex items-center justify-end gap-2 text-sm">
						<Button variant="outline" size="icon-sm" disabled={pageNum <= 1} onclick={() => goTo(pageNum - 1)} aria-label="Previous page"><ChevronLeft /></Button>
						<span class="text-muted-foreground tabular-nums">page {pageNum} / {totalPages}</span>
						<Button variant="outline" size="icon-sm" disabled={pageNum >= totalPages} onclick={() => goTo(pageNum + 1)} aria-label="Next page"><ChevronRight /></Button>
					</div>
				{/if}
			</section>
		</div>
	</div>
</div>

<DocumentDialog bind:open={docOpen} {cluster} {collection} document={docTarget} startEditing onchange={search} />
<RecordSheet bind:open={sheetOpen} bind:index={sheetIndex} {cluster} {collection} hits={result?.hits ?? []} {prefs} onedit={editRecord} onchange={search} />
<DisplaySettings bind:open={displayOpen} {collection} sample={result?.hits?.[0]?.document ?? null} />

{#if canSavePreset}
	<Dialog.Root bind:open={presetOpen}>
		<Dialog.Content class="sm:max-w-md">
			<Dialog.Header>
				<Dialog.Title>Save as preset</Dialog.Title>
				<Dialog.Description>Stores these parameters under a name. A search sending preset=&lt;name&gt; gets them, and the parameters it sends override them.</Dialog.Description>
			</Dialog.Header>
			<ManagedNotice {cluster} resource="presets" />
			<form class="grid gap-4" onsubmit={savePreset}>
				<div class="grid gap-2">
					<Label for="preset-name">Name</Label>
					<Input id="preset-name" bind:value={presetName} required pattern={"[^\\/]+"} class="font-mono text-xs" />
				</div>
				<Label class="flex items-center gap-2 font-normal"><Checkbox bind:checked={presetWithQuery} /> Include the query <span class="font-mono text-xs text-faint">q={q || '*'}</span></Label>
				<Label class="flex items-center gap-2 font-normal"><Checkbox bind:checked={presetWithCollection} /> Include the collection, for multi-search</Label>
				{#if preset.trim()}<p class="text-xs text-muted-foreground">Starts from preset <span class="font-mono">{preset.trim()}</span>, with the parameters above on top.</p>{/if}
				<Dialog.Footer>
					<Button variant="outline" type="button" onclick={() => (presetOpen = false)}>Cancel</Button>
					<Button type="submit" disabled={presetSaving || !presetName.trim()}>Save</Button>
				</Dialog.Footer>
			</form>
		</Dialog.Content>
	</Dialog.Root>
{/if}
