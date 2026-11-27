<script lang="ts" module>
	export type Series = {
		label: string;
		/** CSS colour, e.g. var(--series-1). */
		color: string;
		/** A dashed line: a value computed from the other series, such as their average. */
		dashed?: boolean;
	};
	/** One x position: values in the order of the series, null where there is no data. */
	export type TimePoint = { t: number; values: (number | null)[] };
</script>

<script lang="ts">
	import Breakable from './Breakable.svelte';
	import { axisRange, axisTime } from './format';

	let {
		points,
		series,
		kind = 'bars',
		step,
		format = (v: number) => String(Math.round(v)),
		height = 180,
		label
	}: {
		points: TimePoint[];
		series: Series[];
		/** Bars are stacked; lines are not. */
		kind?: 'bars' | 'line';
		/** Seconds between two points, to label the x axis. */
		step: number;
		format?: (v: number) => string;
		height?: number;
		/** Accessible name of the chart. */
		label: string;
	} = $props();

	let width = $state(0);
	// Where the pointer is in the plot; the column under it follows new data and a new width.
	let pointerX = $state<number | null>(null);
	// Series put forward from the legend, the others fade; null shows them all alike.
	let focused = $state<number | null>(null);
	const focus = $derived(focused !== null && focused < series.length ? focused : null);
	const faded = (si: number) => focus !== null && focus !== si;

	const pad = { top: 8, right: 8, bottom: 22, left: 48 };
	const plotW = $derived(Math.max(width - pad.left - pad.right, 0));
	const plotH = $derived(height - pad.top - pad.bottom);

	function total(p: TimePoint): number {
		return p.values.reduce<number>((s, v) => s + (v ?? 0), 0);
	}

	// Y scale: from 0, about three grid lines on round values (1, 2, 5 × 10^n).
	const yStep = $derived.by(() => {
		const raw = Math.max(0, ...points.map((p) => (kind === 'bars' ? total(p) : Math.max(0, ...p.values.map((v) => v ?? 0)))));
		if (raw <= 0) return { step: 1, max: 1 };
		const rough = raw / 3;
		const mag = 10 ** Math.floor(Math.log10(rough));
		const n = rough / mag;
		const step = (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * mag;
		return { step, max: Math.ceil(raw / step) * step };
	});
	const yMax = $derived(yStep.max);
	const ticks = $derived(Array.from({ length: Math.round(yStep.max / yStep.step) + 1 }, (_, i) => i * yStep.step));
	const y = (v: number) => pad.top + plotH - (v / yMax) * plotH;

	const band = $derived(points.length ? plotW / points.length : 0);
	const x = (i: number) => pad.left + i * band + band / 2;

	// X labels: about one every 90 px, on round positions.
	const xLabels = $derived.by(() => {
		if (!points.length || !band) return [];
		const every = Math.max(1, Math.ceil(90 / band));
		// Labels are centred: keep them clear of the right edge.
		return points.map((p, i) => ({ i, t: p.t })).filter(({ i }) => i % every === 0 && x(i) <= width - pad.right - 30);
	});

	const spanDays = $derived(points.length ? (points[points.length - 1].t - points[0].t) / 86400 : 0);
	const timeLabel = (t: number) => axisTime(t, step, spanDays);

	// Stacked bars: one rect per series per point, a 2 px gap between segments.
	const bars = $derived.by(() => {
		if (kind !== 'bars') return [];
		const w = Math.max(band - Math.min(2, band * 0.3), 1);
		const out: { x: number; y: number; w: number; h: number; color: string; top: boolean; s: number }[] = [];
		points.forEach((p, i) => {
			let acc = 0;
			const visible = p.values.map((v, s) => ({ v: v ?? 0, s })).filter(({ v }) => v > 0);
			visible.forEach(({ v, s }, k) => {
				const y0 = y(acc);
				acc += v;
				const y1 = y(acc);
				const gap = k > 0 ? 2 : 0;
				const h = y0 - y1 - gap;
				if (h > 0.5) out.push({ x: pad.left + i * band + (band - w) / 2, y: y1, w, h, color: series[s].color, top: k === visible.length - 1, s });
			});
		});
		return out;
	});

	const lines = $derived.by(() => {
		if (kind !== 'line') return [];
		return series.map((s, si) => {
			const has = (i: number) => points[i]?.values[si] != null;
			let d = '';
			points.forEach((p, i) => {
				if (!has(i)) return;
				d += `${has(i - 1) ? 'L' : 'M'}${x(i).toFixed(1)},${y(p.values[si]!).toFixed(1)}`;
				// A point between two gaps: a zero-length segment, drawn as a dot by the round cap.
				if (!has(i - 1) && !has(i + 1)) d += 'l0,0';
			});
			return { d, color: s.color, dashed: s.dashed, si };
		})
			// The series put forward is drawn last, over the others.
			.sort((a, b) => Number(a.si === focus) - Number(b.si === focus));
	});

	function move(e: PointerEvent) {
		// The plot rect already starts at pad.left. A touch drag goes on past its edges: it stays on the first or last column.
		const px = e.clientX - (e.currentTarget as SVGElement).getBoundingClientRect().left;
		pointerX = Math.min(Math.max(px, 0), plotW - 0.5);
	}
	// A touch leaves the tooltip open; a pointer that can hover closes it on its way out.
	function leave(e: PointerEvent) {
		if (e.pointerType !== 'touch') pointerX = null;
	}
	// While the tooltip is open, a tap anywhere else closes it.
	let plot = $state<SVGRectElement>();
	const open = $derived(pointerX !== null);
	$effect(() => {
		if (!open) return;
		const close = (e: PointerEvent) => {
			if (e.target !== plot) pointerX = null;
		};
		// On capture, so that a control stopping the event still closes the tooltip.
		window.addEventListener('pointerdown', close, true);
		return () => window.removeEventListener('pointerdown', close, true);
	});
	const hover = $derived.by(() => {
		if (pointerX === null) return null;
		const i = Math.floor(pointerX / band);
		return i >= 0 && i < points.length ? i : null;
	});

	const tip = $derived(hover === null ? null : points[hover]);
	const tipLeft = $derived(hover === null ? 0 : x(hover));
	// The tooltip goes on the wider side of the cursor, and never past the chart: long node names wrap.
	const tipRoom = $derived(Math.min(448, Math.max(tipLeft, width - tipLeft) - 12));
</script>

<figure class="grid min-w-0 grid-cols-1 gap-2" aria-label={label}>
	{#if series.length > 1}
		<figcaption class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
			{#each series as s, si (s.label)}
				<button
					type="button"
					class="flex max-w-full min-w-0 items-start gap-1.5 rounded-sm text-left transition-opacity hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none {faded(si) ? 'opacity-40' : ''} {focus === si ? 'text-foreground' : ''}"
					aria-pressed={focus === si}
					title={focus === si ? 'Show every series' : `Put ${s.label} forward`}
					onclick={() => (focused = focus === si ? null : si)}
				>
					{#if s.dashed}
						<span class="mt-2 inline-block w-3 shrink-0 border-t-2 border-dashed" style="border-color: {s.color}"></span>
					{:else}
						<span class="mt-1 inline-block size-2.5 shrink-0 rounded-sm" style="background: {s.color}"></span>
					{/if}<span class="min-w-0"><Breakable text={s.label} /></span>
				</button>
			{/each}
		</figcaption>
	{/if}
	<div class="relative" bind:clientWidth={width} style="height: {height}px">
		{#if width}
			<svg {width} {height} role="img" aria-label={label} class="block overflow-visible">
				{#each ticks as v, i (i)}
					<line x1={pad.left} x2={width - pad.right} y1={y(v)} y2={y(v)} class={i === 0 ? 'stroke-border' : 'stroke-border/50'} stroke-width="1" />
					<text x={pad.left - 8} y={y(v)} dy="0.32em" text-anchor="end" class="fill-faint text-2xs tabular-nums">{format(v)}</text>
				{/each}
				{#each xLabels as l (l.i)}
					<text x={x(l.i)} y={height - 6} text-anchor="middle" class="fill-faint text-2xs tabular-nums">{timeLabel(l.t)}</text>
				{/each}

				{#if hover !== null}
					<rect x={pad.left + hover * band} y={pad.top} width={band} height={plotH} class="fill-foreground/5" />
				{/if}

				{#each bars as b, i (i)}
					{#if b.top && b.h > 4}
						<path
							d="M{b.x},{b.y + b.h} V{b.y + Math.min(2, b.w / 2)} q0,-{Math.min(2, b.w / 2)} {Math.min(2, b.w / 2)},-{Math.min(2, b.w / 2)} H{b.x + b.w - Math.min(2, b.w / 2)} q{Math.min(2, b.w / 2)},0 {Math.min(2, b.w / 2)},{Math.min(2, b.w / 2)} V{b.y + b.h} Z"
							style="fill: {b.color}"
							opacity={faded(b.s) ? 0.2 : 1}
						/>
					{:else}
						<rect x={b.x} y={b.y} width={b.w} height={b.h} style="fill: {b.color}" opacity={faded(b.s) ? 0.2 : 1} />
					{/if}
				{/each}

				{#each lines as l (l.si)}
					<path
						d={l.d}
						fill="none"
						stroke-width={focus === l.si ? 2.5 : 2}
						stroke-linejoin="round"
						stroke-linecap="round"
						stroke-dasharray={l.dashed ? '5 4' : undefined}
						opacity={faded(l.si) ? 0.15 : 1}
						style="stroke: {l.color}"
					/>
				{/each}
				{#if kind === 'line' && tip}
					<line x1={tipLeft} x2={tipLeft} y1={pad.top} y2={pad.top + plotH} class="stroke-foreground/30" stroke-width="1" />
					{#each tip.values as v, si (si)}
						{#if v !== null}
							<circle cx={tipLeft} cy={y(v)} r="4" class="stroke-card" stroke-width="2" style="fill: {series[si].color}" />
						{/if}
					{/each}
				{/if}

				<!-- On a touch screen: a tap shows the tooltip, a sideways drag moves it, the page still scrolls up and down,
				     and the tooltip stays once the finger is lifted, until a tap elsewhere. -->
				<rect
					bind:this={plot}
					x={pad.left}
					y={pad.top}
					width={plotW}
					height={plotH}
					fill="transparent"
					role="presentation"
					style="touch-action: pan-y"
					onpointerdown={move}
					onpointermove={move}
					onpointerleave={leave}
					onpointercancel={() => (pointerX = null)}
				/>
			</svg>

			{#if tip}
				<div
					class="pointer-events-none absolute top-0 z-10 grid grid-cols-1 gap-1 rounded-md border bg-popover px-3 py-2 text-xs shadow-md"
					style="{tipLeft > width / 2 ? `right: ${width - tipLeft + 12}px` : `left: ${tipLeft + 12}px`}; max-width: {tipRoom}px; min-width: min(10rem, {tipRoom}px)"
				>
					<div class="font-medium">{axisRange(tip.t, step, spanDays)}</div>
					{#each series as s, si (s.label)}
						<div class="flex items-center justify-between gap-4 {s.dashed ? 'border-t pt-1' : ''} {focus === si ? 'font-medium' : ''}">
							<span class="flex min-w-0 items-start gap-1.5 text-muted-foreground">
								<span class="mt-1 inline-block size-2 shrink-0 rounded-sm" style="background: {s.color}"></span><span class="min-w-0"><Breakable text={s.label} /></span>
							</span>
							<span class="shrink-0 tabular-nums">{tip.values[si] === null ? '–' : format(tip.values[si] ?? 0)}</span>
						</div>
					{/each}
					{#if kind === 'bars' && series.length > 1}
						<div class="flex justify-between gap-4 border-t pt-1"><span class="text-muted-foreground">Total</span><span class="tabular-nums">{format(total(tip))}</span></div>
					{/if}
				</div>
			{/if}
		{/if}
	</div>
</figure>
