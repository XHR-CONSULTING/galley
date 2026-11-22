<script lang="ts">
	import X from '@lucide/svelte/icons/x';
	import Check from '@lucide/svelte/icons/check';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import SearchIcon from '@lucide/svelte/icons/search';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { Collection, FacetCount } from './api';
	import type { Selection } from './facets';
	import { collectionHref } from './collections';
	import { count } from './format';
	import { cn } from '#lib/utils.js';

	let {
		facets,
		selected = $bindable({}),
		maxValues,
		onchange,
		cluster,
		collection
	}: {
		facets: FacetCount[];
		selected?: Selection;
		/** max_facet_values of the search, to say when a list is cut. */
		maxValues: number;
		onchange: () => void;
		/** With the collection, the column also says which text fields are not facets, and why. */
		cluster?: string;
		collection?: Collection;
	} = $props();

	const PREVIEW = 6;
	/** Facets whose values are all shown, not only the first ones. */
	let expanded = $state<Record<string, boolean>>({});
	let collapsed = $state<Record<string, boolean>>({});
	let needles = $state<Record<string, string>>({});

	const any = $derived(Object.values(selected).some((v) => v.length));
	/** Text fields that are searched but cannot be faceted: facet is off in the schema. */
	const notFacets = $derived(
		(collection?.fields ?? [])
			.filter((f) => (f.type === 'string' || f.type === 'string[]') && f.index !== false && !f.facet && !f.name.includes('*'))
			.map((f) => f.name)
	);

	function toggle(field: string, value: string) {
		const current = selected[field] ?? [];
		selected[field] = current.includes(value) ? current.filter((v) => v !== value) : [...current, value];
		onchange();
	}

	function clear(field: string) {
		selected[field] = [];
		onchange();
	}
</script>

<div class="grid content-start gap-2">
	{#if any}
		<Button variant="ghost" size="sm" class="justify-start text-muted-foreground" onclick={() => { selected = {}; onchange(); }}>
			<X /> Clear all facets
		</Button>
	{/if}

	{#each facets as facet (facet.field_name)}
		{@const field = facet.field_name}
		{@const chosen = selected[field] ?? []}
		{@const needle = (needles[field] ?? '').trim().toLowerCase()}
		{@const matching = needle ? facet.counts.filter((c) => c.value.toLowerCase().includes(needle)) : facet.counts}
		{@const all = expanded[field] || !!needle}
		{@const shown = all ? matching : matching.filter((c, i) => i < PREVIEW || chosen.includes(c.value))}
		{@const open = !collapsed[field]}
		<section class={cn('rounded-lg border bg-card', chosen.length && 'border-primary/40')}>
			<header class="flex h-10 items-center gap-2 pr-2 pl-3">
				<button
					class="flex min-w-0 flex-1 items-center gap-2 text-left"
					aria-expanded={open}
					onclick={() => (collapsed[field] = open)}
				>
					<ChevronDown class={cn('size-4 shrink-0 text-faint transition-transform', !open && '-rotate-90')} />
					<span class="truncate font-mono text-sm font-medium text-foreground">{field}</span>
				</button>
				{#if chosen.length}
					<button class="rounded-sm px-1.5 text-xs text-primary hover:underline" onclick={() => clear(field)} title="Clear {field}">
						{chosen.length} selected
					</button>
				{:else if facet.stats?.total_values !== undefined}
					<span class="text-xs text-faint tabular-nums" title="Distinct values">{count(facet.stats.total_values)}</span>
				{/if}
			</header>

			{#if open}
				<div class="grid gap-px border-t px-1.5 py-1.5">
					{#if facet.counts.length > 10}
						<div class="relative mb-1">
							<SearchIcon class="absolute top-1/2 left-2 size-3.5 -translate-y-1/2 text-faint" />
							<input
								bind:value={needles[field]}
								placeholder="Filter values"
								aria-label="Filter values of {field}"
								class="h-8 w-full rounded-md border bg-field pr-2 pl-7 text-sm outline-none placeholder:text-faint focus-visible:border-ring"
							/>
						</div>
					{/if}
					{#if facet.counts.length === 0}
						<p class="px-1.5 py-1 text-xs text-faint">No value in these results</p>
					{:else if matching.length === 0}
						<p class="px-1.5 py-1 text-xs text-faint">No value matches</p>
					{/if}
					{#each shown as c (c.value)}
						{@const active = chosen.includes(c.value)}
						<button
							class={cn(
								'flex h-8 items-center gap-2 rounded-md px-1.5 text-left text-sm text-muted-foreground transition-colors hover:bg-hover hover:text-foreground',
								active && 'text-foreground'
							)}
							aria-pressed={active}
							onclick={() => toggle(field, c.value)}
						>
							<span
								class={cn(
									'grid size-4 shrink-0 place-items-center rounded-sm border border-input transition-colors',
									active && 'border-primary bg-primary text-primary-foreground'
								)}
							>
								{#if active}<Check class="size-3" />{/if}
							</span>
							<span class="min-w-0 flex-1 truncate">{c.value}</span>
							<span class="text-xs text-faint tabular-nums">{count(c.count)}</span>
						</button>
					{/each}
					{#if matching.length > PREVIEW && !needle}
						<button class="h-7 rounded-md px-1.5 text-left text-xs text-muted-foreground hover:text-foreground" onclick={() => (expanded[field] = !all)}>
							{all ? 'Show less' : `Show ${matching.length - shown.length} more`}
						</button>
					{/if}
					{#if facet.counts.length >= maxValues}
						<p class="px-1.5 pt-1 text-2xs text-faint">First {maxValues} values only</p>
					{/if}
				</div>
			{/if}
		</section>
	{/each}

	{#if collection && cluster && notFacets.length}
		<details class="rounded-lg border border-dashed px-3 py-2 text-xs text-muted-foreground">
			<summary class="cursor-pointer text-sm select-none">
				{notFacets.length} text {notFacets.length === 1 ? 'field is' : 'fields are'} not facets
			</summary>
			<p class="mt-2">
				Typesense counts values only for fields with <code class="font-mono">facet: true</code>. These can still be filtered with
				<code class="font-mono">filter_by</code>, as in <code class="font-mono">{notFacets[0]}:=value</code>.
			</p>
			<p class="mt-2 font-mono text-2xs leading-5 break-words text-faint">{notFacets.join(', ')}</p>
			<a href={collectionHref(cluster, collection.name, 'schema')} class="mt-2 inline-block text-primary hover:underline">Turn on facet in Schema</a>
		</details>
	{/if}
</div>
