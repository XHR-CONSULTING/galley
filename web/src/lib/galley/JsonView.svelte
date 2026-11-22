<script lang="ts">
	import { cn } from '#lib/utils.js';

	let { value, class: className = '' }: { value: unknown; class?: string } = $props();

	const escape = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

	const html = $derived(
		escape(JSON.stringify(value, null, 2) ?? '').replace(
			/("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
			(match, str: string, colon: string, keyword: string, num: string) => {
				if (str) return colon ? `<span class="text-syntax-key">${str}</span>${colon}` : `<span class="text-syntax-string">${str}</span>`;
				if (keyword) return `<span class="text-syntax-keyword">${keyword}</span>`;
				if (num) return `<span class="text-syntax-number">${num}</span>`;
				return match;
			}
		)
	);
</script>

<!-- eslint-disable-next-line svelte/no-at-html-tags -- input is escaped above -->
<pre class={cn('overflow-auto rounded-md border bg-background p-3 font-mono text-xs leading-relaxed', className)}>{@html html}</pre>
