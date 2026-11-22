<script lang="ts">
	import ExternalLink from '@lucide/svelte/icons/external-link';
	import Self from './RecordValue.svelte';
	import { classify, formatNumber, markHtml, toDate } from './record';
	import { date, relative } from './format';

	let {
		name,
		value,
		highlight,
		depth = 0
	}: { name: string; value: unknown; highlight?: string | (string | undefined)[]; depth?: number } = $props();

	const CHIP_LIMIT = 12;
	const TEXT_LIMIT = 280;

	const kind = $derived(classify(name, value));
	let expanded = $state(false);
</script>

{#if kind === 'null'}
	<span class="font-mono text-xs text-faint">null</span>
{:else if kind === 'bool'}
	<span class="value-pill {value ? 'is-true' : 'is-false'}">{value ? 'true' : 'false'}</span>
{:else if kind === 'flag'}
	<span class="inline-flex items-center gap-1.5">
		<span class="value-pill {value === 1 ? 'is-true' : 'is-false'}">{value === 1 ? 'yes' : 'no'}</span>
		<span class="font-mono text-2xs text-muted-foreground">{value}</span>
	</span>
{:else if kind === 'number'}
	<span class="font-mono text-sm tabular-nums">{formatNumber(value as number)}</span>
{:else if kind === 'date'}
	{@const d = toDate(value as number)}
	<span class="inline-flex flex-wrap items-baseline gap-x-2">
		<span>{date(d.getTime() / 1000)}</span>
		<span class="text-xs text-muted-foreground">{relative(d.getTime() / 1000)}</span>
		<span class="font-mono text-2xs text-muted-foreground/70">{value}</span>
	</span>
{:else if kind === 'image'}
	<a href={value as string} target="_blank" rel="noreferrer noopener" class="group inline-flex items-center gap-3">
		<img src={value as string} alt="" loading="lazy" class="h-14 w-auto max-w-40 rounded border bg-muted object-cover" />
		<span class="truncate font-mono text-xs text-muted-foreground group-hover:text-foreground">{value}</span>
	</a>
{:else if kind === 'url'}
	<a href={value as string} target="_blank" rel="noreferrer noopener" class="inline-flex max-w-full items-center gap-1 text-primary hover:underline">
		<span class="truncate">{value}</span><ExternalLink class="size-3 shrink-0" />
	</a>
{:else if kind === 'string'}
	{@const text = value as string}
	{#if typeof highlight === 'string'}
		<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped by markHtml -->
		<span class="break-words whitespace-pre-wrap">{@html markHtml(highlight)}</span>
	{:else if text.length > TEXT_LIMIT && !expanded}
		<span class="break-words whitespace-pre-wrap">{text.slice(0, TEXT_LIMIT)}…</span>
		<button class="ml-1 text-xs font-medium text-primary hover:underline" onclick={() => (expanded = true)}>more</button>
	{:else}
		<span class="break-words whitespace-pre-wrap">{text}</span>
	{/if}
{:else if kind === 'array'}
	{@const items = value as unknown[]}
	{#if items.length === 0}
		<span class="font-mono text-xs text-muted-foreground/70">[ ]</span>
	{:else if items.every((v) => v === null || typeof v !== 'object')}
		{@const shown = expanded ? items : items.slice(0, CHIP_LIMIT)}
		<span class="flex flex-wrap gap-1">
			{#each shown as item, i (i)}
				{@const h = Array.isArray(highlight) ? highlight[i] : undefined}
				<span class="chip {h ? 'is-match' : ''}">
					{#if h}
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped by markHtml -->
						{@html markHtml(h)}
					{:else}
						{item === null ? 'null' : String(item)}
					{/if}
				</span>
			{/each}
			{#if items.length > CHIP_LIMIT}
				<button class="chip border-dashed text-primary" onclick={() => (expanded = !expanded)}>
					{expanded ? 'less' : `+${items.length - CHIP_LIMIT}`}
				</button>
			{/if}
		</span>
	{:else}
		<div class="grid gap-1.5">
			{#each items as item, i (i)}
				<div class="flex gap-2 rounded-md border bg-muted/30 p-2">
					<span class="font-mono text-2xs text-muted-foreground">{i}</span>
					<div class="min-w-0 flex-1"><Self name={name} value={item} depth={depth + 1} /></div>
				</div>
			{/each}
		</div>
	{/if}
{:else}
	{@const entries = Object.entries(value as Record<string, unknown>)}
	{#if entries.length === 0}
		<span class="font-mono text-xs text-muted-foreground/70">{'{ }'}</span>
	{:else}
		<dl class="grid grid-cols-[minmax(4rem,max-content)_1fr] gap-x-4 gap-y-1 rounded-md border bg-muted/30 px-3 py-2">
			{#each entries as [k, v] (k)}
				<dt class="truncate font-mono text-xs leading-6 text-muted-foreground">{k}</dt>
				<dd class="min-w-0 leading-6"><Self name={k} value={v} depth={depth + 1} /></dd>
			{/each}
		</dl>
	{/if}
{/if}
