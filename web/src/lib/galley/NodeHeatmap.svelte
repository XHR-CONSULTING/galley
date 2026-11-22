<script lang="ts" module>
	/** A cell: share of the capacity used, 0 to 100, and its text; null when the node did not answer. */
	export type Cell = { pct: number; text: string } | null;
</script>

<script lang="ts">
	import type { StatsPoint } from './api.js';
	import { axisTime } from './format';

	let {
		points,
		nodes,
		cell,
		step,
		label,
		scale = ['0 %', '100 %'],
		summaryText = (pct: number) => `${Math.round(pct)}%`
	}: {
		points: StatsPoint[];
		/** Node URLs, one row each. */
		nodes: string[];
		cell: (p: StatsPoint, node: string) => Cell;
		/** Text of the average and peak columns, from a 0-100 value. */
		summaryText?: (pct: number) => string;
		/** Seconds between two points. */
		step: number;
		label: string;
		/** Legend of the colour scale, low and high end. */
		scale?: [string, string];
	} = $props();

	let width = $state(0);
	let hover = $state<{ row: number; col: number } | null>(null);

	// Narrow screens give the time axis more room.
	const LABEL_W = $derived(width < 560 ? 96 : 150);
	const SIDE_W = $derived(width < 560 ? 72 : 150);
	const ROW_H = 22;
	const plotW = $derived(Math.max(width - LABEL_W - SIDE_W - 16, 0));
	const band = $derived(points.length ? plotW / points.length : 0);

	const grid = $derived(nodes.map((n) => points.map((p) => cell(p, n))));
	const summary = $derived(
		grid.map((row) => {
			const seen = row.filter((c): c is NonNullable<Cell> => c !== null);
			if (!seen.length) return null;
			const avg = seen.reduce((s, c) => s + c.pct, 0) / seen.length;
			const peak = seen.reduce((m, c) => (c.pct > m.pct ? c : m));
			return { avg, peak };
		})
	);

	function host(url: string): string {
		try {
			const u = new URL(url);
			return u.port === '8108' ? u.hostname : u.host;
		} catch {
			return url;
		}
	}

	const spanDays = $derived(points.length ? (points[points.length - 1].t - points[0].t) / 86400 : 0);
	const time = (t: number, long = false) => axisTime(t, step, spanDays, long);

	const xLabels = $derived.by(() => {
		if (!band) return [];
		const every = Math.max(1, Math.ceil(90 / band));
		return points.map((p, i) => ({ i, t: p.t })).filter(({ i }) => i % every === 0 && (i + 0.5) * band <= plotW - 30);
	});

	// One hue, light to dark: the busier, the darker. Empty cells stay the track colour.
	const fill = (pct: number) => `color-mix(in oklab, var(--series-1) ${Math.round(12 + Math.min(Math.max(pct, 0), 100) * 0.88)}%, var(--card))`;

	function move(e: PointerEvent) {
		const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
		const col = Math.floor((e.clientX - rect.left) / band);
		const row = Math.floor((e.clientY - rect.top) / (ROW_H + 4));
		hover = col >= 0 && col < points.length && row >= 0 && row < nodes.length ? { row, col } : null;
	}

	const tip = $derived(hover ? { node: nodes[hover.row], t: points[hover.col].t, c: grid[hover.row][hover.col] } : null);
</script>

<figure class="grid gap-2" aria-label={label} bind:clientWidth={width}>
	<div class="flex items-center justify-end gap-2 text-2xs text-faint">
		<span>{scale[0]}</span>
		<span class="h-2 w-24 rounded-sm" style="background: linear-gradient(to right, {fill(0)}, {fill(100)})"></span>
		<span>{scale[1]}</span>
	</div>
	{#if width}
		<div class="flex gap-2 font-mono text-2xs">
			<div class="grid shrink-0 gap-1" style="width: {LABEL_W}px">
				{#each nodes as n (n)}
					<span class="flex items-center truncate text-muted-foreground" style="height: {ROW_H}px" title={n}>{host(n)}</span>
				{/each}
			</div>

			<div class="relative shrink-0" style="width: {plotW}px">
				<div class="grid gap-1" role="img" aria-label={label} onpointermove={move} onpointerleave={() => (hover = null)}>
					{#each grid as row, r (nodes[r])}
						<div class="flex overflow-hidden rounded-sm bg-muted" style="height: {ROW_H}px">
							{#each row as c, i (i)}
								<span
									class="h-full shrink-0"
									style="width: {band}px; background: {c ? fill(c.pct) : 'transparent'}; {hover?.col === i && hover?.row === r ? 'outline: 2px solid var(--foreground); outline-offset: -2px' : ''}"
								></span>
							{/each}
						</div>
					{/each}
				</div>
				<div class="relative mt-2 h-4 text-faint">
					{#each xLabels as l (l.i)}
						<span class="absolute -translate-x-1/2 tabular-nums" style="left: {(l.i + 0.5) * band}px">{time(l.t)}</span>
					{/each}
				</div>

				{#if tip}
					<div
						class="pointer-events-none absolute z-10 grid min-w-40 gap-1 rounded-md border bg-popover px-3 py-2 font-sans text-xs shadow-md"
						style="left: {(hover!.col + 0.5) * band}px; top: {hover!.row * (ROW_H + 4) + ROW_H + 6}px; transform: translateX({hover!.col > points.length / 2 ? 'calc(-100% - 8px)' : '8px'})"
					>
						<div class="font-medium">{time(tip.t, true)}</div>
						<div class="flex justify-between gap-4 whitespace-nowrap"><span class="text-muted-foreground">{host(tip.node)}</span><span class="tabular-nums">{tip.c ? tip.c.text : 'no data'}</span></div>
					</div>
				{/if}
			</div>

			<div class="grid shrink-0 gap-1" style="width: {SIDE_W}px">
				{#each summary as s, r (nodes[r])}
					<span class="flex items-center justify-end gap-2 whitespace-nowrap tabular-nums" style="height: {ROW_H}px">
						{#if s}
							{#if SIDE_W > 72}<span class="text-muted-foreground" title="Average over the range">avg {summaryText(s.avg)}</span>{/if}
							<span title="Peak: {s.peak.text}">max {summaryText(s.peak.pct)}</span>
						{:else}
							<span class="text-faint">no data</span>
						{/if}
					</span>
				{/each}
			</div>
		</div>
	{/if}
</figure>
