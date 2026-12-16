<script lang="ts">
	import { page } from '$app/state';
	import { onDestroy, type Snippet } from 'svelte';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import TimeChart, { type TimePoint } from '#lib/galley/TimeChart.svelte';
	import DateRangePicker, { presetRange, type Range } from '#lib/galley/DateRangePicker.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { statistics, errorMessage, type ProxyPoint, type ProxyStatistics } from '#lib/galley/api.js';
	import { count, date, fixed } from '#lib/galley/format.js';

	const cluster = $derived(page.params.cluster ?? '');

	let range = $state<Range>(presetRange('1h'));
	let proxy = $state<ProxyStatistics | null>(null);
	let step = $state(60);
	let since = $state(0);
	let loaded = $state(false);
	let error = $state('');
	let loading = $state(false);
	let timer: ReturnType<typeof setInterval> | undefined;
	let requestId = 0;

	async function load() {
		const id = ++requestId;
		loading = true;
		try {
			const r = range.preset === 'custom' ? range : presetRange(range.preset);
			const result = await statistics(cluster, r.from, r.to);
			if (id !== requestId) return;
			proxy = result.proxy;
			step = result.step;
			since = result.since > result.from ? result.since : 0;
			loaded = true;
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
		// Galley reads the proxy every 10 seconds and writes a minute once it ends.
		if (range.preset !== 'custom') timer = setInterval(load, 30_000);
	});
	onDestroy(() => clearInterval(timer));

	// Known values of the result label of <prefix>typesense_requests_total (docs/search-proxy.md); others show as they are.
	const RESULTS: { key: string; label: string; color: string }[] = [
		{ key: 'ok', label: 'Answered', color: 'var(--series-1)' },
		{ key: 'refused', label: 'Refused (400, 404)', color: 'var(--series-3)' },
		{ key: 'not_found', label: 'Preset not found', color: 'var(--warning)' },
		{ key: 'error', label: 'Error', color: 'var(--destructive)' },
		{ key: 'unreachable', label: 'Unreachable', color: 'oklch(from var(--destructive) calc(l - 0.15) c h)' }
	];
	const RESULT_LABEL = Object.fromEntries(RESULTS.map((r) => [r.key, r.label]));
	const OPERATION_LABEL: Record<string, string> = { search: 'Search', multi_search: 'Multi-search (includes)', preset: 'Settings (preset)' };

	const points = $derived(proxy?.points ?? []);
	const series = (pick: (p: ProxyPoint) => (number | null)[]): TimePoint[] => points.map((p) => ({ t: p.t, values: pick(p) }));
	const sumCodes = (cls: string) => (proxy?.requests ?? []).filter((r) => r.keys[2]?.[0] === cls).reduce((s, r) => s + r.count, 0);

	const total = $derived((proxy?.requests ?? []).reduce((s, r) => s + r.count, 0));
	const errors5xx = $derived(sumCodes('5'));
	const errors4xx = $derived(sumCodes('4'));
	const pct = (n: number) => (total ? `${((n / total) * 100).toFixed(n && n < total / 100 ? 2 : 1)} %` : '–');

	const codePoints = $derived(series((p) => ['2', '4', '5'].map((c) => p.codes[`${c}xx`] ?? 0)));
	const latencyPoints = $derived(series((p) => [p.p50, p.p95, p.typesense_p95.search ?? null]));
	const OTHER_COLORS = ['var(--series-2)', 'var(--muted-foreground)'];
	const results = $derived.by(() => {
		const seen = new Set(points.flatMap((p) => Object.keys(p.typesense).filter((k) => p.typesense[k])));
		const known = RESULTS.filter((r) => seen.has(r.key));
		const other = [...seen].filter((k) => !RESULT_LABEL[k]).sort().map((key, i) => ({ key, label: key, color: OTHER_COLORS[i % OTHER_COLORS.length] }));
		return [...known, ...other];
	});
	const typesensePoints = $derived(series((p) => results.map((r) => p.typesense[r.key] ?? 0)));
	const noHitPoints = $derived(series((p) => [p.no_hits]));
	const replicaPoints = $derived(series((p) => [p.replicas]));

	const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
	const fmtCount = (v: number) => compact.format(Math.round(v));
	const fmtMs = (v: number) => fixed(v, ' ms');
	const fmtReplicas = (v: number) => v.toFixed(v % 1 ? 1 : 0);
	const stepLabel = $derived(step >= 86400 ? 'day' : step >= 3600 ? `${step / 3600} h` : `${step / 60} min`);
	const codeClass = (code: string) => (code.startsWith('5') ? 'text-destructive' : code.startsWith('4') ? 'text-warning' : '');
</script>

<div class="page">
	<PageHeader
		title="Search proxy"
		description="Requests that reach the search proxy, read by Galley on its /metrics every 10 seconds, every replica."
	>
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
	{:else if loaded && !proxy}
		<Alert.Root>
			<Alert.Title>Nothing read from the search proxy in this range</Alert.Title>
			<Alert.Description>Galley reads it every 10 seconds and counts from its second reading: the first minute shows up a minute after Galley starts.</Alert.Description>
		</Alert.Root>
	{:else if since}
		<Alert.Root>
			<Alert.Description>Galley has collected statistics since {date(since)}: the range before is empty.</Alert.Description>
		</Alert.Root>
	{/if}

	<section class="grid overflow-hidden rounded-lg border bg-card sm:grid-cols-2 lg:grid-cols-4" aria-label="Totals">
		{#snippet tile(label: string, value: string, sub: string, tone = '')}
			<div class="grid content-start gap-1 border-b p-4 last:border-b-0 sm:[&:nth-child(odd)]:border-r lg:border-r lg:border-b-0 lg:last:border-r-0">
				<div class="text-xs text-muted-foreground">{label}</div>
				{#if loaded}
					<div class="text-2xl font-medium tracking-tight tabular-nums {tone}">{value}</div>
					<p class="text-xs text-faint">{sub}</p>
				{:else}
					<Skeleton class="h-7 w-24" />
				{/if}
			</div>
		{/snippet}
		{@render tile('Requests', count(Math.round(total)), `${count(Math.round(errors4xx))} refused searches (4xx)`)}
		{@render tile('Failed searches (5xx)', pct(errors5xx), `${count(Math.round(errors5xx))} requests`, errors5xx ? 'text-destructive' : '')}
		{@render tile('Latency, 95th percentile', proxy?.p95 != null ? fmtMs(proxy.p95) : '–', proxy?.p50 != null ? `median ${fmtMs(proxy.p50)}` : 'no request')}
		{@render tile('Searches without hits', count(Math.round(proxy?.no_hits ?? 0)), 'searches that found no document')}
	</section>

	{#if proxy}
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

			{#snippet codes()}<TimeChart
					label="Requests by status per {stepLabel}"
					points={codePoints}
					series={[
						{ label: '2xx', color: 'var(--series-2)' },
						{ label: '4xx', color: 'var(--warning)' },
						{ label: '5xx', color: 'var(--destructive)' }
					]}
					{step}
					format={fmtCount}
				/>{/snippet}
			{@render chart('Requests', `by status, per ${stepLabel}`, codes)}

			{#snippet latency()}<TimeChart
					label="Latency"
					kind="line"
					points={latencyPoints}
					series={[
						{ label: 'Proxy, median', color: 'var(--series-2)' },
						{ label: 'Proxy, 95th percentile', color: 'var(--series-1)' },
						{ label: 'Typesense search, 95th percentile', color: 'var(--series-3)' }
					]}
					{step}
					format={fmtMs}
				/>{/snippet}
			{@render chart('Latency', 'proxy includes Typesense', latency)}

			{#snippet calls()}<TimeChart
					label="Calls to Typesense per {stepLabel}"
					points={typesensePoints}
					series={results.map((r) => ({ label: r.label, color: r.color }))}
					{step}
					format={fmtCount}
				/>{/snippet}
			{@render chart('Calls to Typesense', `by result, per ${stepLabel}`, calls)}

			{#snippet noHits()}<TimeChart label="Searches without hits per {stepLabel}" points={noHitPoints} series={[{ label: 'Without hits', color: 'var(--series-3)' }]} {step} format={fmtCount} />{/snippet}
			{@render chart('Searches without hits', `per ${stepLabel}`, noHits)}

			{#snippet replicas()}<TimeChart label="Replicas answering" kind="line" points={replicaPoints} series={[{ label: 'Replicas', color: 'var(--series-1)' }]} {step} format={fmtReplicas} />{/snippet}
			{@render chart('Replicas answering', 'average, as read by Galley', replicas)}
		</div>

		<div class="grid grid-cols-[minmax(0,1fr)] items-start gap-4 xl:grid-cols-2">
			<section class="min-w-0 rounded-lg border bg-card">
				<header class="border-b px-4 py-3"><h2 class="text-sm font-semibold">Requests by endpoint</h2></header>
				<Table.Root>
					<Table.Header>
						<Table.Row><Table.Head>Endpoint</Table.Head><Table.Head>Method</Table.Head><Table.Head>Status</Table.Head><Table.Head class="text-right">Requests</Table.Head></Table.Row>
					</Table.Header>
					<Table.Body>
						{#each proxy.requests ?? [] as r (r.keys.join('|'))}
							<Table.Row>
								<Table.Cell class="font-mono text-xs">{r.keys[0] === 'unknown' ? 'other paths' : r.keys[0]}</Table.Cell>
								<Table.Cell class="text-muted-foreground">{r.keys[1]}</Table.Cell>
								<Table.Cell class="tabular-nums {codeClass(r.keys[2])}">{r.keys[2]}</Table.Cell>
								<Table.Cell class="text-right tabular-nums">{count(Math.round(r.count))}</Table.Cell>
							</Table.Row>
						{:else}
							<Table.Row><Table.Cell colspan={4} class="py-6 text-center text-muted-foreground">No request.</Table.Cell></Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</section>

			<section class="min-w-0 rounded-lg border bg-card">
				<header class="border-b px-4 py-3"><h2 class="text-sm font-semibold">Calls to Typesense</h2></header>
				<Table.Root>
					<Table.Header>
						<Table.Row><Table.Head>Operation</Table.Head><Table.Head>Result</Table.Head><Table.Head class="text-right">Calls</Table.Head><Table.Head class="text-right">95th pct.</Table.Head></Table.Row>
					</Table.Header>
					<Table.Body>
						{#each proxy.typesense ?? [] as r (r.keys.join('|'))}
							<Table.Row>
								<Table.Cell>{OPERATION_LABEL[r.keys[0]] ?? r.keys[0]}</Table.Cell>
								<Table.Cell class={r.keys[1] === 'ok' ? 'text-muted-foreground' : 'text-destructive'}>{RESULT_LABEL[r.keys[1]] ?? r.keys[1]}</Table.Cell>
								<Table.Cell class="text-right tabular-nums">{count(Math.round(r.count))}</Table.Cell>
								<Table.Cell class="text-right text-muted-foreground tabular-nums">{proxy.typesense_p95[r.keys[0]] != null ? fmtMs(proxy.typesense_p95[r.keys[0]]!) : '–'}</Table.Cell>
							</Table.Row>
						{:else}
							<Table.Row><Table.Cell colspan={4} class="py-6 text-center text-muted-foreground">No call.</Table.Cell></Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</section>
		</div>

		{#if proxy.stale}
			<Alert.Root>
				<Alert.Description>
					The proxy could not refresh its settings from Typesense {count(Math.round(proxy.stale))} times in this range, and kept the previous ones meanwhile.
				</Alert.Description>
			</Alert.Root>
		{/if}
	{/if}
</div>
