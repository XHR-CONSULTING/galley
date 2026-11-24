<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { clusterHealth, errorMessage, statistics, type ClusterHealth, type HealthStatus, type NodeHealth, type NodePoint, type Statistics } from './api.js';
	import { bytes } from './format.js';
	import Meter from './Meter.svelte';
	import Sparkline from './Sparkline.svelte';
	import { cn } from '#lib/utils.js';

	let { cluster }: { cluster: string } = $props();

	let health = $state<ClusterHealth | null>(null);
	let hour = $state<Statistics | null>(null);
	let error = $state('');
	let timer: ReturnType<typeof setTimeout> | undefined;
	let stopped = false;
	let polls = 0;

	// Galley reads the nodes every 10 seconds: no use asking more often. The last hour, for the sparklines, every minute.
	async function poll() {
		try {
			const now = Math.floor(Date.now() / 1000);
			const [h, s] = await Promise.all([clusterHealth(cluster), polls % 6 === 0 ? statistics(cluster, now - 3600, now) : Promise.resolve(hour)]);
			health = h;
			hour = s;
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
		polls++;
		if (!stopped) timer = setTimeout(poll, 10_000);
	}
	onMount(poll);
	onDestroy(() => {
		stopped = true;
		clearTimeout(timer);
	});

	const STATUS: Record<HealthStatus, { label: string; dot: string; text: string }> = {
		ok: { label: 'Healthy', dot: 'bg-success', text: 'text-success' },
		unknown: { label: 'Checking…', dot: 'bg-muted-foreground', text: 'text-muted-foreground' },
		warning: { label: 'Degraded', dot: 'bg-warning', text: 'text-warning' },
		critical: { label: 'Unhealthy', dot: 'bg-destructive', text: 'text-destructive' }
	};
	type Tone = 'neutral' | 'ok' | 'warning' | 'critical';
	const tone = (s: HealthStatus | undefined): Tone => (s === 'warning' || s === 'critical' ? s : 'ok');

	function host(url: string): string {
		try {
			const u = new URL(url);
			return u.port === '8108' ? u.hostname : u.host;
		} catch {
			return url;
		}
	}

	// --- The last hour, one value per minute.
	const points = $derived(hour?.points ?? []);
	const nodes = $derived(health?.nodes ?? []);
	const per = (ops: Record<string, number> | undefined, keys: string[]) => (ops ? keys.reduce((s, k) => s + (ops[k] ?? 0), 0) : null);
	const SEARCHES = ['search', 'multi_search'];
	const NOT_MONITORING = (ops: Record<string, number>) => Object.keys(ops).filter((k) => k !== 'monitoring');
	function latencyOf(lat: Record<string, number> | undefined, ops: Record<string, number> | undefined): number | null {
		const n = per(ops, SEARCHES);
		return lat && ops && n ? ((lat.search ?? 0) * (ops.search ?? 0) + (lat.multi_search ?? 0) * (ops.multi_search ?? 0)) / n : null;
	}
	const memPct = (v: NodePoint) =>
		v.container?.mem_limit ? (v.container.mem / v.container.mem_limit) * 100 : v.uptime && v.mem_total ? (v.mem / v.mem_total) * 100 : null;

	/** A node's values over the hour, the minutes without one left out. */
	function nodeSeries(url: string, value: (v: NodePoint) => number | null): number[] {
		return points.map((p) => (p.nodes?.[url] ? value(p.nodes[url]) : null)).filter((v): v is number => v !== null);
	}
	/** The cluster's values over the hour, each minute computed from the nodes that have a value. */
	function clusterSeries(value: (v: NodePoint) => number | null, of: (vals: number[]) => number): number[] {
		return points
			.map((p) => {
				const vals = nodes.map((n) => (p.nodes?.[n.url] ? value(p.nodes[n.url]) : null)).filter((v): v is number => v !== null);
				return vals.length ? of(vals) : null;
			})
			.filter((v): v is number => v !== null);
	}
	const avg = (vals: number[]) => vals.reduce((s, v) => s + v, 0) / vals.length;
	const highest = (vals: number[]) => Math.max(...vals);
	const total = (vals: number[]) => vals.reduce((s, v) => s + v, 0);
	const cpuOf = (v: NodePoint) => (v.uptime ? v.cpu : null);
	const requestsOf = (v: NodePoint) => (v.ops ? (per(v.ops, NOT_MONITORING(v.ops)) ?? 0) / 60 : null);

	const clusterLatency = $derived(points.map((p) => latencyOf(p.latency, p.ops)).filter((v): v is number => v !== null));

	const fmtPct = (v: number) => `${v.toFixed(v < 10 ? 1 : 0)} %`;
	const fmtRate = (v: number) => `${v.toFixed(v < 10 ? 1 : 0)}/s`;
	const fmtMs = (v: number) => `${v.toFixed(v < 10 ? 1 : 0)} ms`;
	const fmtCores = (v: number) => `${v < 0.01 ? v.toFixed(3) : v < 1 ? v.toFixed(2) : v.toFixed(1)} cores`;
</script>

{#snippet dot(status: HealthStatus, size = 'size-2.5')}
	<span class="relative flex shrink-0 {size}">
		{#if status === 'ok'}<span class="absolute inline-flex size-full animate-ping rounded-full bg-success opacity-50"></span>{/if}
		<span class={cn('relative inline-flex size-full rounded-full', STATUS[status].dot)}></span>
	</span>
{/snippet}

<!-- One figure: its value now, what it means, and the last hour. -->
{#snippet figure(label: string, value: string, sub: string, level: Tone, spark: number[] | null, pct: number | null = null, thresholds: [number, number] = [75, 90])}
	<div class="grid min-w-0 content-start gap-1.5">
		<div class="flex items-baseline justify-between gap-2">
			<span class="text-xs text-muted-foreground">{label}</span>
			<span class={cn('text-base font-medium tabular-nums', level === 'warning' && 'text-warning', level === 'critical' && 'text-destructive')}>{value}</span>
		</div>
		{#if pct !== null}<Meter value={pct} warning={thresholds[0]} critical={thresholds[1]} />{/if}
		{#if spark}
			{#if spark.length > 1}
				<Sparkline values={spark} tone={level} class="h-7 w-full" />
			{:else}
				<span class="flex h-7 items-center text-2xs text-faint">Collecting the last hour…</span>
			{/if}
		{/if}
		<span class="truncate text-2xs text-faint" title={sub}>{sub}</span>
	</div>
{/snippet}

{#if error && !health}
	<Alert.Root variant={error.includes('GALLEY_DATA_DIR') ? 'default' : 'destructive'}>
		<Alert.Title>No health view</Alert.Title>
		<Alert.Description>{error}</Alert.Description>
	</Alert.Root>
{:else if !health}
	<Skeleton class="h-40 w-full" />
{:else}
	{@const h = health}
	{@const t = h.thresholds}
	<section class="rounded-lg border bg-card" aria-label="Cluster health">
		<header class="grid gap-2 border-b px-4 py-3">
			<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
				{@render dot(h.status)}
				<h2 class={cn('text-sm font-semibold', STATUS[h.status].text)}>{STATUS[h.status].label}</h2>
				<span class={cn('text-sm tabular-nums', h.up < h.total && 'font-medium text-destructive')}>{h.up}/{h.total} nodes</span>
				{#if h.total > 1}
					<span class="text-xs text-muted-foreground">{h.leader ? `leader ${host(h.leader)}` : 'no leader'}</span>
				{/if}
			</div>
			{#if h.reasons.length}
				<ul class="grid gap-0.5 text-xs">
					{#each h.reasons as r (r)}<li class={STATUS[h.status].text}>{r}</li>{/each}
				</ul>
			{/if}
		</header>
		<div class="grid gap-x-6 gap-y-4 p-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
			{@render figure(
				'CPU',
				fmtPct(h.cpu),
				h.total > 1 && h.busiest ? `average · busiest ${host(h.busiest)} ${fmtPct(h.cpu_max)}` : 'of the machine',
				tone(h.alerts.cpu),
				clusterSeries(cpuOf, avg)
			)}
			{@render figure(
				'Memory',
				fmtPct(h.memory),
				h.total > 1 && h.memory_node ? `highest node: ${host(h.memory_node)}` : 'of the limit',
				tone(h.alerts.memory),
				clusterSeries(memPct, highest)
			)}
			{@render figure('Requests', fmtRate(h.rps), `${fmtRate(h.search_rps)} searches · ${fmtRate(h.write_rps)} writes`, 'neutral', clusterSeries(requestsOf, total))}
			{@render figure(
				'Search latency',
				h.search_rps ? fmtMs(h.search_latency) : '–',
				h.total > 1 && h.search_rps ? `weighted · slowest node ${fmtMs(h.latency_max)}` : 'average',
				tone(h.alerts.latency),
				clusterLatency
			)}
			{@render figure('Pending writes', String(h.pending), 'most on a node', tone(h.alerts.pending), null)}
			{@render figure('Overloaded', fmtRate(h.overloaded), 'requests turned away', tone(h.alerts.overloaded), null)}
		</div>
	</section>

	<ul class="grid gap-4 md:grid-cols-[repeat(auto-fit,minmax(18rem,1fr))]" aria-label="Nodes">
		{#each nodes as n (n.url)}
			{@render nodeCard(n, t)}
		{/each}
	</ul>
{/if}

{#snippet nodeCard(n: NodeHealth, t: ClusterHealth['thresholds'])}
	<li class={cn('grid content-start gap-4 rounded-lg border bg-card p-4', n.status === 'critical' && 'border-destructive/50', n.status === 'warning' && 'border-warning/50')}>
		<div class="grid gap-1">
			<div class="flex items-center justify-between gap-2">
				<span class="flex min-w-0 items-center gap-2">
					{@render dot(n.status, 'size-2')}
					<span class="truncate font-mono text-xs font-medium" title={n.url}>{host(n.url)}</span>
				</span>
				<span class="flex shrink-0 items-center gap-2 text-xs">
					{#if n.role}<span class={cn('rounded px-1.5 py-0.5', n.role === 'leader' ? 'bg-primary/12 text-primary' : 'bg-muted text-muted-foreground')}>{n.role}</span>{/if}
					<span class={STATUS[n.status].text}>{STATUS[n.status].label}</span>
				</span>
			</div>
			{#each n.reasons as r (r)}<p class={cn('text-xs', STATUS[n.status].text)}>{r}</p>{/each}
		</div>
		{#if n.reachable}
			<div class="grid gap-4">
				{@render figure(
					'CPU',
					fmtPct(n.cpu),
					n.container_cpu !== null ? `of the machine · container ${fmtCores(n.container_cpu)}` : 'of the machine',
					tone(n.alerts.cpu),
					nodeSeries(n.url, cpuOf),
					n.cpu,
					[t.cpu_warning, t.cpu_critical]
				)}
				{@render figure(
					'Memory',
					fmtPct(n.memory),
					`${bytes(n.memory_used)} of ${bytes(n.memory_limit)} ${n.memory_of_container ? 'container limit' : 'on the machine'}`,
					tone(n.alerts.memory),
					nodeSeries(n.url, memPct),
					n.memory,
					[t.memory_warning, t.memory_critical]
				)}
				{@render figure(
					'Data volume',
					fmtPct(n.disk),
					`${bytes(n.disk_used)} of ${bytes(n.disk_total)}`,
					tone(n.alerts.disk),
					null,
					n.disk,
					[t.disk_warning, t.disk_critical]
				)}
				{@render figure('Requests', fmtRate(n.rps), `${fmtRate(n.search_rps)} searches · ${fmtRate(n.write_rps)} writes`, 'neutral', nodeSeries(n.url, requestsOf))}
				{@render figure(
					'Search latency',
					n.search_rps ? fmtMs(n.search_latency) : '–',
					'average of its searches',
					tone(n.alerts.latency),
					nodeSeries(n.url, (v) => latencyOf(v.latency, v.ops))
				)}
				<div class="flex items-baseline justify-between gap-2 text-xs">
					<span class="text-muted-foreground">Pending writes</span>
					<span class={cn('tabular-nums', n.alerts.pending === 'warning' && 'text-warning')}>{n.pending}</span>
				</div>
			</div>
		{/if}
	</li>
{/snippet}
