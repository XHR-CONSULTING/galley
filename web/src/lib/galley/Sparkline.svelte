<script lang="ts">
	let { values, class: className = '' }: { values: number[]; class?: string } = $props();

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
		<path d="{path} L{width},{height} L0,{height} Z" class="fill-primary/8" />
		<path d={path} fill="none" class="stroke-primary" stroke-width="1.5" vector-effect="non-scaling-stroke" />
	{/if}
</svg>
