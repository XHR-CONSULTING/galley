<script lang="ts" module>
	/** Colour of a figure with thresholds, after its level; neutral for one without. */
	export type Tone = 'neutral' | 'ok' | 'warning' | 'critical';
</script>

<script lang="ts">
	let {
		values,
		tone = 'neutral',
		class: className = ''
	}: {
		values: number[];
		tone?: Tone;
		class?: string;
	} = $props();

	const TONES = {
		neutral: ['fill-primary/8', 'stroke-primary'],
		ok: ['fill-success/8', 'stroke-success'],
		warning: ['fill-warning/12', 'stroke-warning'],
		critical: ['fill-destructive/12', 'stroke-destructive']
	};

	const width = 120;
	const height = 32;

	const path = $derived.by(() => {
		if (values.length < 2) return '';
		const max = Math.max(...values, 1e-9);
		const step = width / (values.length - 1);
		return values
			.map((v, i) => `${i === 0 ? 'M' : 'L'}${(i * step).toFixed(1)},${(height - 2 - (v / max) * (height - 4)).toFixed(1)}`)
			.join(' ');
	});
</script>

<svg viewBox="0 0 {width} {height}" preserveAspectRatio="none" class={className} aria-hidden="true">
	{#if path}
		<path d="{path} L{width},{height} L0,{height} Z" class={TONES[tone][0]} />
		<path d={path} fill="none" class={TONES[tone][1]} stroke-width="1.5" vector-effect="non-scaling-stroke" />
	{/if}
</svg>
