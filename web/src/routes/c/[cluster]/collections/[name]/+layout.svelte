<script lang="ts">
	import { page } from '$app/state';

	let { children } = $props();
</script>

<!-- The page loads its collection once: going to another collection must mount it again. -->
{#key page.params.name}
	{@render children()}
{/key}
