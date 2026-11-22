<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import Link2 from '@lucide/svelte/icons/link-2';
	import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
	import FlaskConical from '@lucide/svelte/icons/flask-conical';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, errorMessage, type Alias, type Collection } from '#lib/galley/api.js';
	import { count } from '#lib/galley/format.js';
	import { collectionHref } from '#lib/galley/collections.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import SearchPanel from '#lib/galley/SearchPanel.svelte';

	const cluster = $derived(page.params.cluster ?? '');
	const selected = $derived(page.url.searchParams.get('collection') ?? '');

	let collections = $state<Collection[] | null>(null);
	let aliases = $state<Alias[]>([]);
	let error = $state('');

	const aliasOf = $derived(new Map(aliases.map((a) => [a.collection_name, a.name])));
	const collection = $derived(collections?.find((c) => c.name === selected) ?? null);

	onMount(async () => {
		try {
			const [c, a] = await Promise.all([ts<Collection[]>(cluster, '/collections'), ts<{ aliases: Alias[] }>(cluster, '/aliases')]);
			collections = c.sort((x, y) => x.name.localeCompare(y.name));
			aliases = a.aliases;
		} catch (e) {
			error = errorMessage(e);
		}
	});

	// The collection is kept in the URL, so a search setup can be shared.
	function choose(name: string) {
		const url = new URL(page.url.href);
		url.searchParams.set('collection', name);
		goto(url, { replace: true, reset: false });
	}
</script>

<div class="page">
	<PageHeader title="Search Lab" description="Try a search on any collection, see the request sent and the response returned">
		{#snippet actions()}
			{#if collections}
				<Select.Root type="single" value={selected} onValueChange={choose}>
					<Select.Trigger class="w-72 max-w-full" aria-label="Collection">
						<span class={selected ? 'truncate font-mono text-xs' : 'truncate'}>{selected || 'Choose a collection'}</span>
					</Select.Trigger>
					<Select.Content class="max-h-80">
						{#each collections as c (c.name)}
							{@const alias = aliasOf.get(c.name)}
							<Select.Item value={c.name} label={c.name}>
								<span class="grid min-w-0 flex-1">
									<span class="truncate font-mono text-xs">{c.name}</span>
									{#if alias}<span class="inline-flex items-center gap-1 text-2xs text-faint"><Link2 class="size-3" />{alias}</span>{/if}
								</span>
								<span class="text-xs text-faint tabular-nums">{count(c.num_documents)}</span>
							</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
				{#if collection}
					<Button variant="ghost" href={collectionHref(cluster, collection.name)}>Open collection <ArrowUpRight /></Button>
				{/if}
			{:else if !error}
				<Skeleton class="h-8.5 w-72" />
			{/if}
		{/snippet}
	</PageHeader>

	{#if error}
		<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
	{/if}

	{#if collection}
		{#key `${cluster}/${collection.name}`}
			<SearchPanel {cluster} {collection} lab />
		{/key}
	{:else if collections}
		<EmptyState
			icon={FlaskConical}
			title={selected ? `No collection named “${selected}”` : 'Pick a collection to search'}
			description="Parameters, the curl command and the raw response update as you type"
		/>
	{/if}
</div>
