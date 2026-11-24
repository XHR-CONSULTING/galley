<script lang="ts">
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import { page } from '$app/state';
	import { onDestroy, onMount } from 'svelte';
	import Activity from '@lucide/svelte/icons/activity';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { clusterNodes, ts, type Alias, type Collection, type NodeView } from '#lib/galley/api.js';
	import { count, percent, plural } from '#lib/galley/format.js';
	import HealthPanel from '#lib/galley/HealthPanel.svelte';
	import Meter from '#lib/galley/Meter.svelte';

	type Stats = Record<string, number | Record<string, number>>;

	const cluster = $derived(page.params.cluster ?? '');

	let nodes = $state<NodeView[]>([]);
	let loaded = $state(false);
	let collections = $state<Collection[]>([]);
	let aliases = $state<Alias[]>([]);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let stopped = false;

	const num = (v: unknown) => Number(v ?? 0) || 0;
	const stat = (n: NodeView, key: string) => num((n.stats as Stats | undefined)?.[key]);
	const sum = (f: (n: NodeView) => number) => nodes.reduce((s, n) => s + f(n), 0);

	// The health of the nodes is HealthPanel's: this reads what it does not show, the version and the cache.
	async function refresh(withCatalog = false) {
		try {
			nodes = await clusterNodes(cluster);
			loaded = true;
			if (withCatalog) {
				[collections, aliases] = await Promise.all([
					ts<Collection[]>(cluster, '/collections'),
					ts<{ aliases: Alias[] }>(cluster, '/aliases').then((r) => r.aliases)
				]);
			}
		} catch {
			// HealthPanel says when the cluster cannot be reached.
		}
	}

	// The next refresh is planned once the previous one is done, so a slow cluster never stacks them.
	async function poll(withCatalog = false) {
		await refresh(withCatalog);
		if (!stopped) timer = setTimeout(poll, 30_000);
	}

	onMount(() => poll(true));
	onDestroy(() => {
		stopped = true;
		clearTimeout(timer);
	});

	const leader = $derived(nodes.find((n) => n.state === 1));
	const version = $derived(leader?.version ?? nodes.find((n) => n.version)?.version);
	const totalDocs = $derived(collections.reduce((s, c) => s + c.num_documents, 0));
	const biggest = $derived([...collections].sort((a, b) => b.num_documents - a.num_documents).slice(0, 6));
	const hitRatio = $derived.by(() => {
		const rps = sum((n) => stat(n, 'search_requests_per_second'));
		return rps > 0 ? sum((n) => stat(n, 'cache_hit_ratio') * stat(n, 'search_requests_per_second')) / rps : 0;
	});
	const detailRows = $derived([
		['Documents', count(totalDocs)],
		['Collections', `${plural(collections.length, 'collection')} · ${plural(aliases.length, 'alias', 'aliases')}`],
		['Cache hit ratio', `${(hitRatio * 100).toFixed(0)} %`],
		['Typesense version', version ? `v${version}` : '–']
	]);
	const aliasOf = $derived(new Map(aliases.map((a) => [a.collection_name, a.name])));
</script>

<div class="page">
	<PageHeader title="Overview" description="Health of the cluster and of each node, from what Galley reads every 10 seconds" />

	<HealthPanel {cluster} />

	<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-4 lg:grid-cols-3">
		<section class="min-w-0 rounded-lg border bg-card lg:col-span-2">
			<header class="flex items-center justify-between border-b px-4 py-3">
				<h2 class="text-sm font-semibold">Largest collections</h2>
				<a href="/c/{cluster}/collections" class="text-xs text-muted-foreground hover:text-foreground">All collections</a>
			</header>
			<ul class="divide-y">
				{#each biggest as c, i (c.name)}
					<li>
						<a href="/c/{cluster}/collections/{encodeURIComponent(c.name)}" class="grid grid-cols-[minmax(0,1fr)] gap-1.5 px-4 py-2.5 transition-colors hover:bg-hover/40">
							<span class="flex items-center justify-between gap-3 text-sm">
								<span class="flex min-w-0 items-center gap-2">
									<span class="truncate font-mono text-xs">{aliasOf.get(c.name) ?? c.name}</span>
									{#if aliasOf.has(c.name)}<span class="truncate font-mono text-2xs text-faint">→ {c.name}</span>{/if}
								</span>
								<span class="shrink-0 text-xs text-muted-foreground tabular-nums">{count(c.num_documents)}</span>
							</span>
							<Meter relative accent={i === 0} value={percent(c.num_documents, biggest[0]?.num_documents ?? 0)} />
						</a>
					</li>
				{:else}
					<li class="px-4 py-8 text-center text-sm text-muted-foreground">
						{#if loaded}No collection yet.{:else}<Skeleton class="mx-auto h-4 w-48" />{/if}
					</li>
				{/each}
			</ul>
		</section>
		<section class="rounded-lg border bg-card">
			<header class="flex items-center justify-between border-b px-4 py-3">
				<h2 class="text-sm font-semibold">Details</h2>
				<Activity class="size-4 text-faint" />
			</header>
			<dl class="divide-y text-sm">
				{#each detailRows as [label, value] (label)}
					<div class="flex items-center justify-between gap-4 px-4 py-2.5">
						<dt class="text-muted-foreground">{label}</dt>
						<dd class="tabular-nums">{value}</dd>
					</div>
				{/each}
			</dl>
		</section>
	</div>
</div>
