<script lang="ts" module>
	export type MasterItem = {
		name: string;
		/** Shown on the right of the row (item count…). */
		count?: number | string;
		/** Small second line (locale, linked collections…). */
		hint?: string;
		/** Flags the row, e.g. a set linked to no collection. */
		warn?: boolean;
	};
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import SearchIcon from '@lucide/svelte/icons/search';
	import { cn } from '#lib/utils.js';

	let {
		items,
		selected = $bindable(''),
		label,
		param = 'set',
		detail
	}: {
		items: MasterItem[];
		selected?: string;
		/** Heading of the list, e.g. "Sets". */
		label: string;
		/** Query parameter keeping the selection, so a link lands on it. */
		param?: string;
		detail: Snippet;
	} = $props();

	let filter = $state('');
	let list = $state<HTMLElement>();

	const shown = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		return needle ? items.filter((i) => i.name.toLowerCase().includes(needle) || i.hint?.toLowerCase().includes(needle)) : items;
	});

	// Keeps the selected row visible in the list (deep link, arrow keys), without scrolling the page.
	$effect(() => {
		void shown.length;
		const row = list?.querySelector<HTMLElement>(`[data-name="${CSS.escape(selected)}"]`);
		if (!list || !row) return;
		if (row.offsetTop < list.scrollTop || row.offsetTop + row.offsetHeight > list.scrollTop + list.clientHeight) {
			list.scrollTop = row.offsetTop - list.clientHeight / 2 + row.offsetHeight / 2;
		}
	});

	function select(name: string) {
		selected = name;
		const url = new URL(page.url.href);
		url.searchParams.set(param, name);
		replaceState(url, page.state);
	}

	// Up and down move through the list, like in a mail client.
	function onkeydown(event: KeyboardEvent) {
		if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
		event.preventDefault();
		const i = shown.findIndex((s) => s.name === selected);
		const next = shown[Math.min(shown.length - 1, Math.max(0, i + (event.key === 'ArrowDown' ? 1 : -1)))];
		if (!next) return;
		select(next.name);
		list?.querySelector<HTMLElement>(`[data-name="${CSS.escape(next.name)}"]`)?.focus();
	}
</script>

<div class="grid min-w-0 items-start gap-6 lg:grid-cols-[17rem_minmax(0,1fr)]">
	<aside class="grid min-w-0 overflow-hidden rounded-lg border bg-card lg:sticky lg:top-16">
		<header class="flex items-center justify-between border-b px-3 py-2.5">
			<h2 class="text-xs font-medium text-muted-foreground">{label}</h2>
			<span class="text-xs text-faint tabular-nums">{items.length}</span>
		</header>
		{#if items.length > 6}
			<div class="relative border-b">
				<SearchIcon class="absolute top-1/2 left-3 size-3.5 -translate-y-1/2 text-faint" />
				<input
					bind:value={filter}
					placeholder="Filter"
					aria-label="Filter {label.toLowerCase()}"
					class="h-9 w-full bg-transparent pr-3 pl-8 text-sm outline-none placeholder:text-faint"
				/>
			</div>
		{/if}
		<div bind:this={list} class="relative grid max-h-56 content-start lg:max-h-[min(70svh,40rem)] gap-px overflow-y-auto p-1.5" role="listbox" aria-label={label} tabindex="-1" {onkeydown}>
			{#each shown as item (item.name)}
				{@const active = item.name === selected}
				<button
					data-name={item.name}
					role="option"
					aria-selected={active}
					tabindex={active ? 0 : -1}
					class={cn(
						'flex min-h-9 items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-sm text-muted-foreground transition-colors hover:bg-hover hover:text-foreground',
						active && 'bg-hover text-foreground'
					)}
					onclick={() => select(item.name)}
				>
					<span class={cn('size-1.5 shrink-0 rounded-full', item.warn ? 'bg-warning' : active ? 'bg-primary' : 'bg-transparent')}></span>
					<span class="grid min-w-0 flex-1">
						<span class="truncate font-mono text-xs">{item.name}</span>
						{#if item.hint}<span class="truncate text-2xs text-faint">{item.hint}</span>{/if}
					</span>
					{#if item.count !== undefined}<span class="shrink-0 text-xs text-faint tabular-nums">{item.count}</span>{/if}
				</button>
			{:else}
				<p class="px-2.5 py-4 text-center text-xs text-faint">Nothing matches</p>
			{/each}
		</div>
	</aside>

	<section class="grid min-w-0 content-start gap-4">
		{@render detail()}
	</section>
</div>
