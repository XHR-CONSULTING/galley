<script lang="ts">
	import { page } from '$app/state';
	import { onDestroy } from 'svelte';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import TimeChart, { type Series, type TimePoint } from '#lib/galley/TimeChart.svelte';
	import ViewToggle, { type View } from '#lib/galley/ViewToggle.svelte';
	import DateRangePicker, { presetRange, type Range } from '#lib/galley/DateRangePicker.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { statistics, errorMessage, type NodePoint, type Statistics } from '#lib/galley/api.js';
	import { bytes, cores, count, date, fixed, nodeName } from '#lib/galley/format.js';
	import { average, highest, total, opsOf, searchLatencyOf, SEARCHES } from '#lib/galley/nodestats.js';

	const cluster = $derived(page.params.cluster ?? '');

	let range = $state<Range>(presetRange('24h'));
	let data = $state<Statistics | null>(null);
	let error = $state('');
	let loading = $state(false);
	let timer: ReturnType<typeof setInterval> | undefined;

	// Same keys as internal/stats/ops.go.
	const OP_LABELS: Record<string, string> = {
		search: 'Searches',
		multi_search: 'Multi-search requests',
		import: 'Import requests',
		add: 'Document adds (create, upsert)',
		update: 'Document partial updates',
		update_by_filter: 'Updates by filter',
		delete_doc: 'Document deletes',
		delete: 'Deletes by filter',
		get: 'Document reads',
		export: 'Exports',
		collection: 'Collection reads and changes',
		config: 'Configuration (aliases, synonyms, keys…)',
		monitoring: 'Monitoring (health, metrics, stats)',
		other: 'Other',
		write: 'Document writes (collected before the split)'
	};
	const ORDER = Object.keys(OP_LABELS);
	const S = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)'];

	// Only the latest request is shown: a slow 90-day answer must not replace a newer one.
	let requestId = 0;

	async function load() {
		const id = ++requestId;
		loading = true;
		try {
			// A preset follows the current time on each refresh.
			const r = range.preset === 'custom' ? range : presetRange(range.preset);
			const result = await statistics(cluster, r.from, r.to);
			if (id !== requestId) return;
			data = result;
			error = '';
		} catch (e) {
			if (id === requestId) error = errorMessage(e);
		} finally {
			if (id === requestId) loading = false;
		}
	}

	$effect(() => {
		void range;
		void cluster;
		load();
		clearInterval(timer);
		if (range.preset !== 'custom') timer = setInterval(load, 60_000);
	});
	onDestroy(() => clearInterval(timer));

	const op = (name: string) => data?.totals?.[name] ?? 0;
	const requests = $derived(ORDER.filter((o) => o !== 'monitoring').reduce((s, o) => s + op(o), 0));
	// Writes of a single document or by filter; `write` holds those collected before they were split.
	const WRITES = ['add', 'update', 'update_by_filter', 'write'];
	const DELETES = ['delete_doc', 'delete'];
	const searches = $derived(op('search') + op('multi_search'));
	const writes = $derived(WRITES.reduce((s, o) => s + op(o), 0));
	const deletes = $derived(DELETES.reduce((s, o) => s + op(o), 0));
	const indexing = $derived(op('import') + writes + deletes);

	function series(keys: string[], pick: (p: Statistics['points'][number], key: string) => number | null): TimePoint[] {
		return (data?.points ?? []).map((p) => ({ t: p.t, values: keys.map((k) => pick(p, k)) }));
	}
	const sum = (p: Statistics['points'][number], keys: string[]) => keys.reduce((s, k) => s + (p.ops[k] ?? 0), 0);
	const allPoints = $derived(series(['all'], (p) => sum(p, ORDER.filter((o) => o !== 'monitoring'))));
	const searchPoints = $derived(series(['search', 'multi_search'], (p, k) => p.ops[k] ?? 0));
	const INDEX_GROUPS: Record<string, string[]> = { import: ['import'], writes: WRITES, deletes: DELETES };
	const indexPoints = $derived(series(Object.keys(INDEX_GROUPS), (p, k) => sum(p, INDEX_GROUPS[k])));
	const latencyPoints = $derived(series(['search', 'multi_search'], (p, k) => p.latency[k] ?? null));
	const searchLatency = $derived(searchLatencyOf(data?.latency, data?.totals) ?? 0);

	const nodes = $derived(data?.nodes ?? []);
	type P = Statistics['points'][number];
	const NOT_MONITORING = ORDER.filter((o) => o !== 'monitoring');
	const INDEXING = ['import', ...WRITES, ...DELETES];

	// The role a node had at the end of the range, for the legend.
	const roles = $derived.by(() => {
		const out: Record<string, string> = {};
		for (const p of data?.points ?? []) for (const [n, v] of Object.entries(p.nodes ?? {})) if (v.role) out[n] = v.role;
		return out;
	});
	const nodeLabel = (n: string) => (roles[n] ? `${nodeName(n)} · ${roles[n]}` : nodeName(n));

	type Extra = { label: string; of: (vals: number[], p: P) => number | null };
	/**
	 * One line per node, the same colour on every chart, a gap where the node has no value; then the extra lines, dashed,
	 * computed from the values of the nodes at each point: a cluster figure next to the nodes.
	 */
	function byNode(value: (v: NodePoint) => number | null, extra: Extra[] = []) {
		const points: TimePoint[] = (data?.points ?? []).map((p) => {
			const vals = nodes.map((n) => (p.nodes?.[n] ? value(p.nodes[n]) : null));
			const seen = vals.filter((v): v is number => v !== null);
			return { t: p.t, values: [...vals, ...extra.map((e) => (seen.length ? e.of(seen, p) : null))] };
		});
		const series: Series[] = [
			...nodes.map((n, i) => ({ label: nodeLabel(n), color: S[i % S.length] })),
			...extra.map((e) => ({ label: e.label, color: 'var(--muted-foreground)', dashed: true }))
		];
		return { points, series };
	}
	/** Cluster lines computed from the nodes, without the node lines. */
	function fromNodes(value: (v: NodePoint) => number | null, lines: { label: string; of: (vals: number[]) => number }[]) {
		const points: TimePoint[] = (data?.points ?? []).map((p) => {
			const seen = nodes.map((n) => (p.nodes?.[n] ? value(p.nodes[n]) : null)).filter((v): v is number => v !== null);
			return { t: p.t, values: lines.map((l) => (seen.length ? l.of(seen) : null)) };
		});
		return { points, series: lines.map((l, i) => ({ label: l.label, color: S[i] })) };
	}

	// The containers of the nodes when Galley reads them: their own CPU, and the memory their limit is checked against.
	// Otherwise what Typesense reports: the CPU of the whole machine, and the memory of the Typesense process.
	const containers = $derived((data?.points ?? []).some((p) => nodes.some((n) => p.nodes?.[n]?.container)));
	const memLimit = $derived(Math.max(0, ...(data?.points ?? []).flatMap((p) => Object.values(p.nodes ?? {}).map((v) => v.container?.mem_limit ?? 0))));
	const cpuOf = (v: NodePoint) => (containers ? (v.container?.cpu ?? null) : v.uptime ? v.cpu : null);
	// With a limit, the share of it: the node closest to its limit is the one the kernel kills first. A chart in shares
	// leaves out the nodes without a limit, a chart in bytes has no node with one.
	function memOf(v: NodePoint): number | null {
		if (!containers) return v.uptime ? v.mem : null;
		if (!v.container) return null;
		if (!memPct) return v.container.mem;
		return v.container.mem_limit ? (v.container.mem / v.container.mem_limit) * 100 : null;
	}
	const memPct = $derived(containers && memLimit > 0);
	// Missing from the points collected before Galley kept them per node.
	const pendingOf = (v: NodePoint) => (v.ops ? v.pending : null);
	const overloadedOf = (v: NodePoint) => (v.ops ? v.overloaded : null);
	const fmtPct = (v: number) => fixed(v, ' %');
	const fmtMs = (v: number) => fixed(v, ' ms');
	const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
	const fmtCount = (v: number) => compact.format(Math.round(v));

	type ChartSpec = { title: string; sub: string; kind: 'bars' | 'line'; points: TimePoint[]; series: Series[]; format: (v: number) => string };
	/** A chart: its By node view is one line per node of node(), with the extra cluster lines; its cluster view is cluster(). */
	type ChartDef = {
		title: string;
		format: (v: number) => string;
		node: (v: NodePoint) => number | null;
		nodeSub: string;
		extra?: Extra[];
		cluster: () => Omit<ChartSpec, 'title' | 'format'>;
		/** A figure of the nodes only: no chart without them. */
		resource?: boolean;
	};
	const KEYS = ['requests', 'searches', 'indexing', 'latency', 'cpu', 'memory', 'pending', 'overloaded'] as const;
	type Key = (typeof KEYS)[number];

	const charts = $derived.by((): Record<Key, ChartDef> => {
		const per = `per ${stepLabel}`;
		const cpuWhat = containers ? 'container, in cores' : 'whole machine of each node, not Typesense alone';
		const memWhat = memPct ? `share of the container limit (${bytes(memLimit)})` : containers ? 'container working set' : 'Typesense process';
		return {
			requests: {
				title: 'All requests',
				format: fmtCount,
				node: (v) => opsOf(v.ops, NOT_MONITORING),
				nodeSub: `${per} and node, without monitoring`,
				cluster: () => ({ sub: `${per}, without monitoring`, kind: 'bars', points: allPoints, series: [{ label: 'Requests', color: S[0] }] })
			},
			searches: {
				title: 'Searches',
				format: fmtCount,
				node: (v) => opsOf(v.ops, SEARCHES),
				nodeSub: `requests ${per} and node, multi-search included`,
				cluster: () => ({
					sub: `requests ${per}`,
					kind: 'bars',
					points: searchPoints,
					series: [
						{ label: 'Searches', color: S[0] },
						{ label: 'Multi-search requests', color: S[1] }
					]
				})
			},
			indexing: {
				title: 'Indexing',
				format: fmtCount,
				node: (v) => opsOf(v.ops, INDEXING),
				nodeSub: `requests ${per} and node: imports, writes, deletes`,
				cluster: () => ({
					sub: `requests ${per}`,
					kind: 'bars',
					points: indexPoints,
					series: [
						{ label: 'Imports', color: S[0] },
						{ label: 'Writes', color: S[1] },
						{ label: 'Deletes', color: S[2] }
					]
				})
			},
			latency: {
				title: 'Search latency',
				format: fmtMs,
				node: (v) => searchLatencyOf(v.latency, v.ops),
				nodeSub: 'average per node, multi-search included',
				extra: [{ label: 'Cluster', of: (_, p) => searchLatencyOf(p.latency, p.ops) }],
				cluster: () => ({
					sub: 'average',
					kind: 'line',
					points: latencyPoints,
					series: [
						{ label: 'Searches', color: S[0] },
						{ label: 'Multi-search requests', color: S[1] }
					]
				})
			},
			cpu: {
				title: containers ? 'CPU' : 'Host CPU',
				format: containers ? cores : fmtPct,
				node: cpuOf,
				nodeSub: `${cpuWhat}, average ${per}`,
				extra: [{ label: 'Cluster average', of: average }],
				resource: true,
				cluster: () => ({
					sub: `${cpuWhat}: average of the nodes and the busiest one`,
					kind: 'line',
					...fromNodes(cpuOf, [
						{ label: 'Average', of: average },
						{ label: 'Busiest node', of: highest }
					])
				})
			},
			memory: {
				title: containers ? 'Memory' : 'Typesense memory',
				format: memPct ? fmtPct : bytes,
				node: memOf,
				nodeSub: `${memWhat}, average ${per}`,
				resource: true,
				cluster: () => ({
					sub: `${memWhat}: the highest node, the one at risk, and the average`,
					kind: 'line',
					...fromNodes(memOf, [
						{ label: 'Highest node', of: highest },
						{ label: 'Average', of: average }
					])
				})
			},
			pending: {
				title: 'Pending writes',
				format: fmtCount,
				node: pendingOf,
				nodeSub: `most write batches waiting ${per}`,
				resource: true,
				cluster: () => ({ sub: `most write batches waiting on a node ${per}`, kind: 'line', ...fromNodes(pendingOf, [{ label: 'Highest node', of: highest }]) })
			},
			overloaded: {
				title: 'Overloaded',
				format: fmtCount,
				node: overloadedOf,
				nodeSub: `requests turned away ${per} and node`,
				resource: true,
				cluster: () => ({ sub: `requests turned away ${per}`, kind: 'bars', ...fromNodes(overloadedOf, [{ label: 'Requests turned away', of: total }]) })
			}
		};
	});

	// Each chart has its own view; the page-wide toggle sets them all.
	let views = $state<Partial<Record<Key, View>>>({});
	const viewOf = (k: Key): View => (nodes.length > 1 ? (views[k] ?? 'cluster') : 'cluster');
	const allViews = $derived(KEYS.every((k) => viewOf(k) === viewOf(KEYS[0])) ? viewOf(KEYS[0]) : null);
	const setAll = (v: View) => (views = Object.fromEntries(KEYS.map((k) => [k, v])));

	function spec(k: Key, view: View): ChartSpec {
		const d = charts[k];
		return view === 'nodes'
			? { title: d.title, format: d.format, sub: d.nodeSub, kind: 'line', ...byNode(d.node, d.extra) }
			: { title: d.title, format: d.format, ...d.cluster() };
	}
	const shown = $derived(KEYS.filter((k) => nodes.length > 0 || !charts[k].resource));

	const stepLabel = $derived.by(() => {
		const s = data?.step ?? 0;
		return s >= 86400 ? 'day' : s >= 3600 ? `${s / 3600} h` : `${s / 60} min`;
	});
	const partial = $derived(data && data.since > 0 && data.since > data.from ? data.since : 0);
	const empty = $derived(data && requests === 0 && op('monitoring') === 0);
	const topCollections = $derived((data?.collections ?? []).filter((c) => c.op !== 'monitoring').slice(0, 15));
</script>

<div class="page">
	<PageHeader title="Statistics" description="Requests counted on every node by Galley, which reads each node every 10 seconds. Close to the real counts, not exact.">
		{#snippet actions()}
			<div class="flex items-center gap-2">
				{#if nodes.length > 1}<ViewToggle label="View of every chart" value={allViews} onchange={setAll} />{/if}
				<DateRangePicker bind:value={range} />
				<Button variant="outline" size="icon-sm" onclick={load} disabled={loading} aria-label="Refresh">
					<RefreshCw class="size-4 {loading ? 'animate-spin' : ''}" />
				</Button>
			</div>
		{/snippet}
	</PageHeader>

	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Title>Cannot load the statistics</Alert.Title>
			<Alert.Description>{error}</Alert.Description>
		</Alert.Root>
	{:else if partial}
		<Alert.Root>
			<Alert.Description>Galley has collected statistics since {date(partial)}: the range before is empty.</Alert.Description>
		</Alert.Root>
	{/if}

	<section class="grid overflow-hidden rounded-lg border bg-card sm:grid-cols-2 lg:grid-cols-4" aria-label="Totals">
		{#snippet tile(label: string, value: string, sub: string)}
			<div class="grid content-start gap-1 border-b p-4 last:border-b-0 sm:[&:nth-child(odd)]:border-r lg:border-r lg:border-b-0 lg:last:border-r-0">
				<div class="text-xs text-muted-foreground">{label}</div>
				{#if data}
					<div class="text-2xl font-medium tracking-tight tabular-nums">{value}</div>
					<p class="text-xs text-faint">{sub}</p>
				{:else}
					<Skeleton class="h-7 w-24" />
				{/if}
			</div>
		{/snippet}
		{@render tile('Searches', count(Math.round(searches)), `${count(Math.round(op('search')))} single · ${count(Math.round(op('multi_search')))} multi-search`)}
		{@render tile('Search latency', searchLatency ? fmtMs(searchLatency) : '–', 'average, weighted by requests')}
		{@render tile('Indexing requests', count(Math.round(indexing)), `${count(Math.round(op('import')))} imports · ${count(Math.round(writes))} writes · ${count(Math.round(deletes))} deletes`)}
		{@render tile('All requests', count(Math.round(requests)), 'without monitoring calls')}
	</section>

	{#if empty}
		<p class="rounded-lg border bg-card px-4 py-8 text-center text-sm text-muted-foreground">No request in this range.</p>
	{/if}

	{#if data}
		<div class="grid grid-cols-[minmax(0,1fr)] gap-4 xl:grid-cols-2">
			{#each shown as k (k)}
				{@const view = viewOf(k)}
				{@const c = spec(k, view)}
				<section class="min-w-0 rounded-lg border bg-card">
					<header class="flex items-center justify-between gap-3 border-b px-4 py-2.5">
						<div class="grid min-w-0 gap-0.5">
							<h2 class="text-sm font-semibold">{c.title}</h2>
							<span class="truncate text-xs text-faint" title={c.sub}>{c.sub}</span>
						</div>
						{#if nodes.length > 1}<ViewToggle label="View of {c.title}" value={view} onchange={(v) => (views = { ...views, [k]: v })} />{/if}
					</header>
					<div class="p-4">
						<TimeChart label="{c.title}, {view === 'nodes' ? 'by node' : 'cluster'}" kind={c.kind} points={c.points} series={c.series} step={data.step} format={c.format} />
					</div>
				</section>
			{/each}
		</div>

		<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-4 xl:grid-cols-2">
			<section class="min-w-0 rounded-lg border bg-card">
				<header class="border-b px-4 py-3"><h2 class="text-sm font-semibold">Requests by operation</h2></header>
				<Table.Root>
					<Table.Header>
						<Table.Row><Table.Head>Operation</Table.Head><Table.Head class="text-right">Requests</Table.Head><Table.Head class="text-right">Avg latency</Table.Head></Table.Row>
					</Table.Header>
					<Table.Body>
						{#each ORDER.filter((o) => op(o) > 0) as o (o)}
							<Table.Row>
								<Table.Cell class={o === 'monitoring' ? 'text-muted-foreground' : ''}>{OP_LABELS[o]}</Table.Cell>
								<Table.Cell class="text-right tabular-nums">{count(Math.round(op(o)))}</Table.Cell>
								<Table.Cell class="text-right text-muted-foreground tabular-nums">{data.latency?.[o] ? fmtMs(data.latency[o]) : '–'}</Table.Cell>
							</Table.Row>
						{:else}
							<Table.Row><Table.Cell colspan={3} class="py-6 text-center text-muted-foreground">No request.</Table.Cell></Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</section>

			<section class="min-w-0 rounded-lg border bg-card">
				<header class="border-b px-4 py-3"><h2 class="text-sm font-semibold">Busiest collections</h2></header>
				<Table.Root>
					<Table.Header>
						<Table.Row><Table.Head>Collection</Table.Head><Table.Head>Operation</Table.Head><Table.Head class="text-right">Requests</Table.Head></Table.Row>
					</Table.Header>
					<Table.Body>
						{#each topCollections as c (`${c.op}/${c.collection}`)}
							<Table.Row>
								<Table.Cell class="max-w-64 truncate font-mono text-xs">{c.collection}</Table.Cell>
								<Table.Cell class="text-muted-foreground">{OP_LABELS[c.op] ?? c.op}</Table.Cell>
								<Table.Cell class="text-right tabular-nums">{count(Math.round(c.count))}</Table.Cell>
							</Table.Row>
						{:else}
							<Table.Row><Table.Cell colspan={3} class="py-6 text-center text-muted-foreground">No request on a collection.</Table.Cell></Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</section>
		</div>
	{/if}
</div>
