<script lang="ts">
	import { cn } from '#lib/utils.js';

	let {
		value,
		relative = false,
		accent = false,
		warning = 75,
		critical = 90
	}: { value: number; relative?: boolean; accent?: boolean; /** Thresholds of an absolute bar, in %. */ warning?: number; critical?: number } = $props();

	// Relative bars compare items: neutral, with the accent kept for the one that leads. Absolute ones warn when nearly full.
	const tone = $derived(
		relative ? (accent ? 'bg-primary' : 'bg-foreground/20') : value > critical ? 'bg-destructive' : value > warning ? 'bg-warning' : 'bg-primary'
	);
</script>

<div class="h-1 w-full overflow-hidden rounded-full bg-muted" role="meter" aria-valuenow={value} aria-valuemin={0} aria-valuemax={100}>
	<div
		class={cn('h-full w-full origin-left rounded-full transition-transform duration-500 ease-out', tone)}
		style="transform: scaleX({Math.min(Math.max(value, 0), 100) / 100})"
	></div>
</div>
