<script lang="ts">
	import { cn } from '#lib/utils.js';

	let { class: className = '' }: { class?: string } = $props();
</script>

<svg viewBox="0 0 32 32" class={cn('size-6', className)} aria-hidden="true">
	<rect x="3" y="3" width="26" height="26" rx="7" class="fill-primary" />
	<path d="M10 11h12M10 16h9M10 21h12" class="stroke-primary-foreground" stroke-width="2.4" stroke-linecap="round" />
</svg>
