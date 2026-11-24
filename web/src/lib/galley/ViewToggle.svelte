<script lang="ts" module>
	/** A chart of the whole cluster, or one line per node. */
	export type View = 'cluster' | 'nodes';
</script>

<script lang="ts">
	let {
		value,
		label,
		onchange
	}: {
		/** The view shown; null when none is (charts on different views, for the page-wide toggle). */
		value: View | null;
		/** Accessible name of the group. */
		label: string;
		onchange: (v: View) => void;
	} = $props();

	const OPTIONS: { value: View; text: string }[] = [
		{ value: 'cluster', text: 'Cluster' },
		{ value: 'nodes', text: 'By node' }
	];
</script>

<div role="group" aria-label={label} class="inline-flex shrink-0 rounded-md border bg-muted p-0.5 text-xs">
	{#each OPTIONS as o (o.value)}
		<button
			type="button"
			aria-pressed={value === o.value}
			onclick={() => onchange(o.value)}
			class="rounded-[5px] px-2 py-0.5 whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none {value === o.value
				? 'bg-card text-foreground shadow-sm'
				: 'text-muted-foreground hover:text-foreground'}"
		>
			{o.text}
		</button>
	{/each}
</div>
