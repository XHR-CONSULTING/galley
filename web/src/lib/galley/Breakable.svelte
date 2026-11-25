<!-- Text holding host names: it wraps after the dots of a name rather than overflowing, and copies unchanged. Decimals (2.3 %) are left whole. -->
<script lang="ts">
	let { text }: { text: string } = $props();
	const parts = $derived(text.split(/(?<=\.)(?=[a-z])/i));
</script>

<span class="[overflow-wrap:anywhere]">{#each parts as p, i (i)}{#if i}<wbr />{/if}{p}{/each}</span>
