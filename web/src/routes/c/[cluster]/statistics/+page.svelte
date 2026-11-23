<script lang="ts">
	import { page } from '$app/state';
	import { onDestroy, type Snippet } from 'svelte';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import TimeChart, { type TimePoint } from '#lib/galley/TimeChart.svelte';
	import NodeHeatmap from '#lib/galley/NodeHeatmap.svelte';
	import DateRangePicker, { presetRange, type Range } from '#lib/galley/DateRangePicker.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { statistics, errorMessage, type Statistics } from '#lib/galley/api.js';
	import { bytes, count, date } from '#lib/galley/format.js';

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
	// Average of both search endpoints, weighted by their requests.
	const searchLatency = $derived(searches ? (((data?.latency?.search ?? 0) * op('search') + (data?.latency?.multi_search ?? 0) * op('multi_search')) / searches) : 0);

	const nodes = $derived(data?.nodes ?? []);
	const cpuCell = (p: Statistics['points'][number], n: string) => {
		const v = p.nodes?.[n];
		return v?.uptime ? { pct: v.cpu, text: `${v.cpu.toFixed(1)} % CPU` } : null;
	};
	// Memory against the highest value of the range: the host memory is far too big a scale to see anything.
	const memPeak = $derived(Math.max(0, ...(data?.points ?? []).flatMap((p) => Object.values(p.nodes ?? {}).map((v) => (v.uptime ? v.mem : 0)))));
	const memCell = (p: Statistics['points'][number], n: string) => {
		const v = p.nodes?.[n];
		return v?.uptime && memPeak ? { pct: (v.mem / memPeak) * 100, text: `${bytes(v.mem)} of ${bytes(v.mem_total)} on the host` } : null;
	};

	const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
	const fmtCount = (v: number) => compact.format(Math.round(v));
	const fmtMs = (v: number) => `${v.toFixed(v < 10 ? 1 : 0)} ms`;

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
			{#snippet chart(title: string, sub: string, child: Snippet)}
				<section class="min-w-0 rounded-lg border bg-card">
					<header class="flex items-baseline justify-between gap-2 border-b px-4 py-3">
						<h2 class="text-sm font-semibold">{title}</h2>
						<span class="text-xs text-faint">{sub}</span>
					</header>
					<div class="p-4">{@render child()}</div>
				</section>
			{/snippet}

			{#snippet all()}<TimeChart label="All requests per {stepLabel}" points={allPoints} series={[{ label: 'Requests', color: S[0] }]} step={data!.step} format={fmtCount} />{/snippet}
			{@render chart('All requests', `per ${stepLabel}, without monitoring`, all)}

			{#snippet searchChart()}<TimeChart
					label="Search requests per {stepLabel}"
					points={searchPoints}
					series={[{ label: 'Searches', color: S[0] }, { label: 'Multi-search requests', color: S[1] }]}
					step={data!.step}
					format={fmtCount}
				/>{/snippet}
			{@render chart('Searches', `requests per ${stepLabel}`, searchChart)}

			{#snippet idx()}<TimeChart
					label="Indexing requests per {stepLabel}"
					points={indexPoints}
					series={[{ label: 'Imports', color: S[0] }, { label: 'Writes', color: S[1] }, { label: 'Deletes', color: S[2] }]}
					step={data!.step}
					format={fmtCount}
				/>{/snippet}
			{@render chart('Indexing', `requests per ${stepLabel}`, idx)}

			{#snippet lat()}<TimeChart label="Search latency" kind="line" points={latencyPoints} series={[{ label: 'Searches', color: S[0] }, { label: 'Multi-search requests', color: S[1] }]} step={data!.step} format={fmtMs} />{/snippet}
			{@render chart('Search latency', 'average', lat)}

			{#if nodes.length}
				{#snippet cpu()}<NodeHeatmap label="CPU by node" points={data!.points} {nodes} cell={cpuCell} step={data!.step} />{/snippet}
				{@render chart('CPU by node', `average per ${stepLabel}, all cores`, cpu)}

				{#snippet mem()}<NodeHeatmap
					label="Typesense memory by node"
					points={data!.points}
					{nodes}
					cell={memCell}
					step={data!.step}
					scale={['0', bytes(memPeak)]}
					summaryText={(pct) => bytes((pct / 100) * memPeak)}
				/>{/snippet}
				{@render chart('Typesense memory by node', `average per ${stepLabel}`, mem)}
			{/if}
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
						{#each topCollections as c (c.op + c.collection)}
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
