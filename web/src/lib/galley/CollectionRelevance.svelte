<script lang="ts">
	import { onMount } from 'svelte';
	import Replace from '@lucide/svelte/icons/replace';
	import Pin from '@lucide/svelte/icons/pin';
	import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, type Collection, type CurationSet, type SynonymSet } from './api';
	import { plural } from './format';
	import SearchSettings from './SearchSettings.svelte';

	let { cluster, collection, aliases }: { cluster: string; collection: Collection; aliases: string[] } = $props();

	// Item counts come from the sets themselves; without the right to read them, names are enough.
	let synonymSizes = $state<Record<string, number> | null>(null);
	let curationSizes = $state<Record<string, number> | null>(null);

	onMount(() => {
		ts<SynonymSet[]>(cluster, '/synonym_sets')
			.then((sets) => (synonymSizes = Object.fromEntries(sets.map((s) => [s.name, s.items.length]))))
			.catch(() => (synonymSizes = {}));
		ts<CurationSet[]>(cluster, '/curation_sets')
			.then((sets) => (curationSizes = Object.fromEntries(sets.map((s) => [s.name, s.items.length]))))
			.catch(() => (curationSizes = {}));
	});

	const sections = $derived([
		{
			title: 'Synonym sets',
			hint: 'Applied to every search on this collection.',
			icon: Replace,
			names: collection.synonym_sets ?? [],
			sizes: synonymSizes,
			unit: 'synonym',
			page: 'synonyms'
		},
		{
			title: 'Curation sets',
			hint: 'Rules that pin, hide or re-sort results for given queries.',
			icon: Pin,
			names: collection.curation_sets ?? [],
			sizes: curationSizes,
			unit: 'rule',
			page: 'curations'
		}
	]);
</script>

<div class="grid gap-4">
<SearchSettings {cluster} {collection} {aliases} />
<div class="grid grid-cols-[minmax(0,1fr)] gap-4 lg:grid-cols-2">
	{#each sections as s (s.title)}
		<section class="rounded-lg border bg-card">
			<header class="flex items-start justify-between gap-3 border-b px-4 py-3">
				<div>
					<h2 class="text-sm font-semibold">{s.title}</h2>
					<p class="text-xs text-muted-foreground">{s.hint}</p>
				</div>
				<a href="/c/{cluster}/{s.page}" class="inline-flex shrink-0 items-center gap-1 text-xs text-muted-foreground hover:text-foreground">
					Manage <ArrowUpRight class="size-3" />
				</a>
			</header>
			{#if s.names.length}
				<ul class="divide-y">
					{#each s.names as name (name)}
						<li>
							<a href="/c/{cluster}/{s.page}?set={encodeURIComponent(name)}" class="group flex h-10 items-center gap-2.5 px-4 text-sm hover:bg-hover/40">
								<s.icon class="size-4 text-faint" />
								<span class="truncate font-mono text-xs">{name}</span>
								<span class="ml-auto text-xs text-faint tabular-nums">
									{#if s.sizes === null}<Skeleton class="h-3 w-12" />{:else if name in s.sizes}{plural(s.sizes[name], s.unit)}{/if}
								</span>
								<ArrowUpRight class="size-3.5 text-faint opacity-0 group-hover:opacity-100" />
							</a>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="px-4 py-6 text-sm text-muted-foreground">
					No set linked. Link one from <a href="/c/{cluster}/{s.page}" class="text-primary hover:underline">{s.page}</a>.
				</p>
			{/if}
		</section>
	{/each}
</div>
</div>
