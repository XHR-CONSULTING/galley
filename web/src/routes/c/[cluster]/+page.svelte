<script lang="ts">
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import { page } from '$app/state';
	import { onDestroy, onMount } from 'svelte';
	import Activity from '@lucide/svelte/icons/activity';
	import Cpu from '@lucide/svelte/icons/cpu';
	import MemoryStick from '@lucide/svelte/icons/memory-stick';
	import HardDrive from '@lucide/svelte/icons/hard-drive';
	import Search from '@lucide/svelte/icons/search';
	import Timer from '@lucide/svelte/icons/timer';
	import PenLine from '@lucide/svelte/icons/pen-line';
	import Database from '@lucide/svelte/icons/database';
	import Server from '@lucide/svelte/icons/server';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { clusterNodes, ts, type Alias, type Collection, type NodeView, errorMessage } from '#lib/galley/api.js';
	import { bytes, count, percent, plural } from '#lib/galley/format.js';
	import Sparkline from '#lib/galley/Sparkline.svelte';
	import Meter from '#lib/galley/Meter.svelte';
	import { cn } from '#lib/utils.js';

	type Stats = Record<string, number | Record<string, number>>;

	const cluster = $derived(page.params.cluster ?? '');
	const HISTORY = 60;

	let nodes = $state<NodeView[]>([]);
	let loaded = $state(false);
	let collections = $state<Collection[]>([]);
	let aliases = $state<Alias[]>([]);
	let error = $state('');
	let history = $state<{ rps: number[]; latency: number[]; writes: number[] }>({ rps: [], latency: [], writes: [] });
	let timer: ReturnType<typeof setTimeout> | undefined;
	let stopped = false;

	const raftStates: Record<number, string> = { 1: 'Leader', 4: 'Follower' };

	function push(series: number[], value: number): number[] {
		return [...series, value].slice(-HISTORY);
	}

	const num = (v: unknown) => Number(v ?? 0) || 0;
	const stat = (n: NodeView, key: string) => num((n.stats as Stats | undefined)?.[key]);
	const metric = (n: NodeView, key: string) => num(n.metrics?.[key]);
	const sum = (f: (n: NodeView) => number) => nodes.reduce((s, n) => s + f(n), 0);

	/** CPU of each core, in core order: system_cpu1_active_percentage, system_cpu2_... */
	function cores(n: NodeView): number[] {
		const out: number[] = [];
		for (let i = 1; n.metrics?.[`system_cpu${i}_active_percentage`] !== undefined; i++) out.push(metric(n, `system_cpu${i}_active_percentage`));
		return out;
	}

	async function refresh(withCatalog = false) {
		try {
			nodes = await clusterNodes(cluster);
			loaded = true;
			const rps = sum((n) => stat(n, 'search_requests_per_second'));
			// Cluster latency: each node's, weighted by its searches.
			const latency = rps > 0 ? sum((n) => stat(n, 'search_latency_ms') * stat(n, 'search_requests_per_second')) / rps : 0;
			history = {
				rps: push(history.rps, rps),
				latency: push(history.latency, latency),
				writes: push(history.writes, sum((n) => stat(n, 'write_requests_per_second')))
			};
			if (withCatalog) {
				[collections, aliases] = await Promise.all([
					ts<Collection[]>(cluster, '/collections'),
					ts<{ aliases: Alias[] }>(cluster, '/aliases').then((r) => r.aliases)
				]);
			}
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	// The next refresh is planned once the previous one is done, so a slow cluster never stacks them.
	async function poll(withCatalog = false) {
		await refresh(withCatalog);
		if (!stopped) timer = setTimeout(poll, 5000);
	}

	onMount(() => poll(true));
	onDestroy(() => {
		stopped = true;
		clearTimeout(timer);
	});

	const up = $derived(nodes.filter((n) => n.healthy).length);
	const healthy = $derived<boolean | null>(!loaded ? null : nodes.length > 0 && up === nodes.length);
	const leader = $derived(nodes.find((n) => n.state === 1));
	const version = $derived(leader?.version ?? nodes.find((n) => n.version)?.version);
	const withMetrics = $derived(nodes.filter((n) => n.metrics));
	const metrics = $derived(withMetrics.length > 0 ? true : null);

	const totalDocs = $derived(collections.reduce((s, c) => s + c.num_documents, 0));
	const memUsed = $derived(sum((n) => metric(n, 'typesense_memory_active_bytes')));
	const memTotal = $derived(sum((n) => metric(n, 'system_memory_total_bytes')));
	// The volume of the fullest node: summing would count a shared disk once per node.
	const fullest = $derived(
		[...withMetrics].sort(
			(a, b) => percent(metric(b, 'system_disk_used_bytes'), metric(b, 'system_disk_total_bytes')) - percent(metric(a, 'system_disk_used_bytes'), metric(a, 'system_disk_total_bytes'))
		)[0]
	);
	const diskUsed = $derived(fullest ? metric(fullest, 'system_disk_used_bytes') : 0);
	const diskTotal = $derived(fullest ? metric(fullest, 'system_disk_total_bytes') : 0);
	const cpu = $derived(withMetrics.length ? withMetrics.reduce((s, n) => s + metric(n, 'system_cpu_active_percentage'), 0) / withMetrics.length : 0);
	const coreCount = $derived(sum((n) => cores(n).length));
	const biggest = $derived([...collections].sort((a, b) => b.num_documents - a.num_documents).slice(0, 6));
	const hitRatio = $derived.by(() => {
		const rps = sum((n) => stat(n, 'search_requests_per_second'));
		return rps > 0 ? sum((n) => stat(n, 'cache_hit_ratio') * stat(n, 'search_requests_per_second')) / rps : 0;
	});
	const healthRows = $derived([
		['Total req/s', sum((n) => stat(n, 'total_requests_per_second')).toFixed(1)],
		['Cache hit ratio', `${(hitRatio * 100).toFixed(0)} %`],
		['Pending writes', String(sum((n) => stat(n, 'pending_write_batches')))],
		['Overloaded req/s', sum((n) => stat(n, 'overloaded_requests_per_second')).toFixed(1)],
		['Nodes up', `${up} of ${nodes.length}`],
		['Host memory', bytes(sum((n) => metric(n, 'system_memory_used_bytes')))]
	]);
	const aliasOf = $derived(new Map(aliases.map((a) => [a.collection_name, a.name])));
</script>

<div class="page">
	<PageHeader title="Overview" description="Live state of the cluster, refreshed every 5 seconds">
		{#snippet actions()}
		<div class="flex items-center gap-2 text-sm">
			<span class="relative flex size-2.5">
				{#if healthy}
					<span class="absolute inline-flex size-full animate-ping rounded-full bg-success opacity-60"></span>
				{/if}
				<span class={cn('relative inline-flex size-2.5 rounded-full', healthy === null ? 'bg-muted-foreground' : healthy ? 'bg-success' : 'bg-destructive')}></span>
			</span>
			<span class="font-medium">{healthy === null ? 'Checking…' : healthy ? 'Healthy' : up > 0 ? 'Degraded' : 'Unhealthy'}</span>
			{#if loaded}
				<span class="text-muted-foreground">· {nodes.length === 1 ? '1 node' : `${up}/${nodes.length} nodes up`}{version ? ` · v${version}` : ''}</span>
			{/if}
		</div>
		{/snippet}
	</PageHeader>

	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Title>Cannot reach the cluster</Alert.Title>
			<Alert.Description>{error}</Alert.Description>
		</Alert.Root>
	{/if}

	<section class="grid overflow-hidden rounded-lg border bg-card sm:grid-cols-2 lg:grid-cols-4" aria-label="Resources">
		{#snippet resource(Icon: typeof Cpu, label: string, value: string, sub: string, pct: number | null)}
			<div class="grid content-start gap-2 border-b p-4 last:border-b-0 sm:[&:nth-child(odd)]:border-r lg:border-r lg:border-b-0 lg:last:border-r-0">
				<div class="flex items-center gap-2 text-xs text-muted-foreground"><Icon class="size-3.5 text-faint" />{label}</div>
				{#if metrics}
					<div class="text-2xl font-medium tracking-tight tabular-nums">{value}</div>
					{#if pct !== null}<Meter value={pct} />{/if}
					<p class="text-xs text-faint">{sub}</p>
				{:else}
					<Skeleton class="h-7 w-24" /><Skeleton class="h-1 w-full" />
				{/if}
			</div>
		{/snippet}
		{@render resource(Cpu, 'CPU', `${cpu.toFixed(1)} %`, nodes.length > 1 ? `average of ${nodes.length} nodes · ${coreCount} cores` : `${coreCount} cores, host`, cpu)}
		{@render resource(MemoryStick, 'Typesense memory', bytes(memUsed), `of ${bytes(memTotal)} on the ${nodes.length > 1 ? 'hosts' : 'host'}`, percent(memUsed, memTotal))}
		{@render resource(HardDrive, 'Data volume', `${percent(diskUsed, diskTotal)} %`, `${bytes(diskUsed)} of ${bytes(diskTotal)}${nodes.length > 1 ? ' on the fullest node' : ''}, whole volume`, percent(diskUsed, diskTotal))}
		{@render resource(Database, 'Documents', count(totalDocs), `in ${plural(collections.length, 'collection')} · ${plural(aliases.length, 'alias', 'aliases')}`, null)}
	</section>

	<section class="grid overflow-hidden rounded-lg border bg-card md:grid-cols-3" aria-label="Traffic">
		{#snippet traffic(Icon: typeof Cpu, label: string, value: string, unit: string, series: number[])}
			<div class="grid gap-2 border-b p-4 last:border-b-0 md:border-r md:border-b-0 md:last:border-r-0">
				<div class="flex items-center justify-between gap-2">
					<span class="flex items-center gap-2 text-xs text-muted-foreground"><Icon class="size-3.5 text-faint" />{label}</span>
					<span class="text-lg font-medium tabular-nums">{value}<span class="ml-1 text-xs font-normal text-faint">{unit}</span></span>
				</div>
				{#if series.some((v) => v > 0)}
					<Sparkline values={series} class="h-8 w-full" />
				{:else}
					<p class="flex h-8 items-center text-xs text-faint">Idle since this page opened</p>
				{/if}
			</div>
		{/snippet}
		{@render traffic(Search, 'Searches', (history.rps.at(-1) ?? 0).toFixed(1), '/s', history.rps)}
		{@render traffic(Timer, 'Search latency', (history.latency.at(-1) ?? 0).toFixed(1), 'ms', history.latency)}
		{@render traffic(PenLine, 'Writes', (history.writes.at(-1) ?? 0).toFixed(1), '/s', history.writes)}
	</section>

	{#snippet bar(label: string, pct: number, value: string, title: string)}
		<div class="flex items-center gap-1.5" {title}>
			<span class="w-6 shrink-0 text-right text-faint">{label}</span>
			<span class="relative h-3.5 min-w-0 flex-1 overflow-hidden rounded-sm bg-muted">
				<span
					class={cn('absolute inset-y-0 left-0 transition-[width] duration-500', pct >= 90 ? 'bg-destructive/70' : pct >= 75 ? 'bg-warning/70' : 'bg-primary/45')}
					style="width: {Math.min(Math.max(pct, 0), 100)}%"
				></span>
				<span class="absolute inset-y-0 right-1 flex items-center tabular-nums">{value}</span>
			</span>
		</div>
	{/snippet}

	<section class="rounded-lg border bg-card" aria-label="Nodes">
		<header class="flex items-center justify-between border-b px-4 py-3">
			<h2 class="text-sm font-semibold">Nodes</h2>
			<Server class="size-4 text-faint" />
		</header>
		<ul class="grid divide-y md:grid-cols-[repeat(auto-fit,minmax(18rem,1fr))] md:divide-y-0">
			{#each nodes as n (n.url)}
				{@const c = cores(n)}
				{@const mem = metric(n, 'typesense_memory_active_bytes')}
				{@const memT = metric(n, 'system_memory_total_bytes')}
				{@const disk = metric(n, 'system_disk_used_bytes')}
				{@const diskT = metric(n, 'system_disk_total_bytes')}
				<li class="grid content-start gap-3 p-4 md:border-r md:last:border-r-0">
					<div class="flex items-center justify-between gap-2">
						<span class="flex min-w-0 items-center gap-2">
							<span class={cn('size-2 shrink-0 rounded-full', n.healthy ? 'bg-success' : 'bg-destructive')} aria-hidden="true"></span>
							<span class="truncate font-mono text-xs" title={n.url}>{n.name}</span>
						</span>
						<span class="shrink-0 text-xs text-muted-foreground">
							{n.healthy ? 'Healthy' : 'Unhealthy'}{n.state !== undefined ? ` · ${raftStates[n.state] ?? `state ${n.state}`}` : ''}
						</span>
					</div>
					{#if n.metrics}
						<!-- Laid out like htop: one bar per core, then memory and disk, value at the end of each bar. -->
						<div class="grid gap-2 rounded-md bg-muted/40 p-2.5 font-mono text-2xs" aria-label="CPU, memory and disk of {n.name}">
							<div class="grid grid-cols-2 gap-x-3 gap-y-1">
								{#each c as v, i (i)}
									{@render bar(String(i + 1), v, `${v.toFixed(1)}%`, `Core ${i + 1}: ${v.toFixed(1)} % busy`)}
								{/each}
							</div>
							<div class="grid gap-1 border-t border-border/60 pt-2">
								{@render bar('Mem', percent(mem, memT), `${bytes(mem)}/${bytes(memT)}`, 'Memory used by Typesense, of the memory of the host')}
								{@render bar(
									'Vol',
									percent(disk, diskT),
									`${bytes(disk)}/${bytes(diskT)}`,
									'Disk of the volume that holds the Typesense data, used by everything on it: not the size of the Typesense data, which Typesense does not report'
								)}
							</div>
							<div class="flex justify-between text-muted-foreground">
								<span>{c.length} cores</span><span>avg {metric(n, 'system_cpu_active_percentage').toFixed(1)}%</span>
							</div>
						</div>
						<dl class="grid grid-cols-3 gap-2 text-xs">
							<div><dt class="text-faint">Searches</dt><dd class="tabular-nums">{stat(n, 'search_requests_per_second').toFixed(1)}/s</dd></div>
							<div><dt class="text-faint">Latency</dt><dd class="tabular-nums">{stat(n, 'search_latency_ms').toFixed(1)} ms</dd></div>
							<div><dt class="text-faint">Writes</dt><dd class="tabular-nums">{stat(n, 'write_requests_per_second').toFixed(1)}/s</dd></div>
						</dl>
					{/if}
					{#if n.error}
						<p class="text-xs text-destructive">{n.error}</p>
					{/if}
				</li>
			{:else}
				<li class="p-4"><Skeleton class="h-24 w-full" /></li>
			{/each}
		</ul>
	</section>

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
						{#if metrics}No collection yet.{:else}<Skeleton class="mx-auto h-4 w-48" />{/if}
					</li>
				{/each}
			</ul>
		</section>
		<section class="rounded-lg border bg-card">
			<header class="flex items-center justify-between border-b px-4 py-3">
				<h2 class="text-sm font-semibold">Health details</h2>
				<Activity class="size-4 text-faint" />
			</header>
			<dl class="divide-y text-sm">
				{#each healthRows as [label, value] (label)}
					<div class="flex items-center justify-between gap-4 px-4 py-2.5">
						<dt class="text-muted-foreground">{label}</dt>
						<dd class="tabular-nums">{value}</dd>
					</div>
				{/each}
			</dl>
		</section>
	</div>
</div>
