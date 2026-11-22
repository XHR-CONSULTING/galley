<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Copy from '@lucide/svelte/icons/copy';
	import SearchIcon from '@lucide/svelte/icons/search';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import type { Collection, SearchHit } from './api';
	import { fieldMap, highlightOf, inSchema, isEmpty, plain } from './record';
	import RecordValue from './RecordValue.svelte';

	let { record, collection, hit = null }: { record: Record<string, unknown>; collection: Collection; hit?: SearchHit | null } = $props();

	let filter = $state('');
	let hideEmpty = $state(false);

	const fields = $derived(fieldMap(collection));

	const rows = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		return Object.entries(record)
			.filter(([k]) => k !== 'id')
			.filter(([, v]) => !hideEmpty || !isEmpty(v))
			.filter(([k, v]) => !needle || k.toLowerCase().includes(needle) || plain(v).toLowerCase().includes(needle))
			.sort(([a], [b]) => {
				// Attributes the query matched first, then by name.
				const ma = highlightOf(hit, a) ? 0 : 1;
				const mb = highlightOf(hit, b) ? 0 : 1;
				return ma - mb || a.localeCompare(b);
			});
	});

	const emptyCount = $derived(Object.entries(record).filter(([k, v]) => k !== 'id' && isEmpty(v)).length);

	async function copy(key: string, value: unknown) {
		await navigator.clipboard.writeText(typeof value === 'string' ? value : JSON.stringify(value, null, 2));
		toast.success(`${key} copied`);
	}
</script>

<div class="@container grid gap-3">
	<div class="flex items-center gap-3">
		<div class="relative flex-1">
			<SearchIcon class="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
			<Input bind:value={filter} placeholder="Filter attributes or values" class="h-8 pl-8 text-sm" />
		</div>
		{#if emptyCount > 0}
			<label class="flex shrink-0 cursor-pointer items-center gap-2 text-xs text-muted-foreground">
				<Switch bind:checked={hideEmpty} class="scale-90" /> Hide {emptyCount} empty
			</label>
		{/if}
	</div>

	<div class="divide-y rounded-lg border">
		{#each rows as [key, value] (key)}
			{@const field = inSchema(fields, key)}
			{@const highlight = highlightOf(hit, key)}
			<div class="group grid grid-cols-1 gap-1 px-3 py-2.5 @lg:grid-cols-[minmax(8rem,12rem)_1fr_auto] @lg:gap-4">
				<div class="flex min-w-0 flex-col gap-1">
					<span class="truncate font-mono text-xs font-medium {highlight ? 'text-primary' : ''}" title={key}>{key}</span>
					<span class="flex flex-wrap gap-1">
						{#if field === undefined}
							<Tooltip.Root>
								<Tooltip.Trigger class="attr-tag">stored</Tooltip.Trigger>
								<Tooltip.Content>Not in the schema: returned, but not searchable, filterable or sortable.</Tooltip.Content>
							</Tooltip.Root>
						{:else if field === 'nested'}
							<span class="attr-tag">object</span>
						{:else}
							<span class="attr-tag">{field.type}</span>
							{#if field.facet}<span class="attr-tag is-accent">facet</span>{/if}
							{#if field.sort}<span class="attr-tag">sort</span>{/if}
							{#if field.index === false}<span class="attr-tag">not indexed</span>{/if}
						{/if}
					</span>
				</div>
				<div class="min-w-0 self-center text-sm">
					<RecordValue name={key} {value} {highlight} />
				</div>
				<button
					class="hidden size-7 items-center justify-center self-start rounded-md text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-muted hover:text-foreground focus-visible:opacity-100 @lg:flex"
					aria-label="Copy {key}"
					onclick={() => copy(key, value)}
				>
					<Copy class="size-3.5" />
				</button>
			</div>
		{:else}
			<p class="p-6 text-center text-sm text-muted-foreground">No attribute matches “{filter}”.</p>
		{/each}
	</div>
</div>
