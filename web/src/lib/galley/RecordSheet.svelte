<script lang="ts">
	import { toast } from 'svelte-sonner';
	import ChevronUp from '@lucide/svelte/icons/chevron-up';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import Copy from '@lucide/svelte/icons/copy';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Pin from '@lucide/svelte/icons/pin';
	import ImageOff from '@lucide/svelte/icons/image-off';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import type { Collection, SearchHit } from './api';
	import { confirmDelete } from './confirm.svelte';
	import { clusters } from './clusters.svelte.js';
	import { fillTemplate, highlightOf, markHtml, plain } from './record';
	import type { DisplayPrefs } from './display.svelte';
	import RecordView from './RecordView.svelte';
	import JsonView from './JsonView.svelte';

	let {
		open = $bindable(false),
		cluster,
		collection,
		hits,
		index = $bindable(0),
		prefs,
		onedit,
		onchange
	}: {
		open?: boolean;
		cluster: string;
		collection: Collection;
		hits: SearchHit[];
		index?: number;
		prefs: DisplayPrefs;
		onedit: (doc: Record<string, unknown>) => void;
		onchange: () => void;
	} = $props();

	let tab = $state('attributes');
	let imageFailed = $state(false);

	const canEdit = $derived(clusters.isWritable(cluster, 'documents:upsert'));
	const canDelete = $derived(clusters.isWritable(cluster, 'documents:delete'));
	const hit = $derived(hits[index] ?? null);
	const doc = $derived(hit?.document ?? null);
	const image = $derived(doc ? fillTemplate(prefs.image, doc) : '');
	const title = $derived.by(() => {
		if (!doc) return '';
		const h = highlightOf(hit, prefs.title);
		return typeof h === 'string' ? markHtml(h) : markHtml(plain(doc[prefs.title] ?? doc.id));
	});

	$effect(() => {
		void image;
		imageFailed = false;
	});

	function go(delta: number) {
		const next = index + delta;
		if (next >= 0 && next < hits.length) index = next;
	}

	function onkeydown(event: KeyboardEvent) {
		if (!open || event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
		if (event.key === 'j' || event.key === 'ArrowDown') {
			event.preventDefault();
			go(1);
		} else if (event.key === 'k' || event.key === 'ArrowUp') {
			event.preventDefault();
			go(-1);
		}
	}

	async function copy(text: string, label: string) {
		await navigator.clipboard.writeText(text);
		toast.success(`${label} copied`);
	}

	async function remove() {
		if (!doc) return;
		const id = String(doc.id);
		if (!(await confirmDelete(cluster, `/collections/${encodeURIComponent(collection.name)}/documents/${encodeURIComponent(id)}`, { title: `Delete record ${id}?`, description: `It is removed from ${collection.name}.` }, `Record ${id} deleted`))) return;
		open = false;
		onchange();
	}
</script>

<svelte:window {onkeydown} />

<Sheet.Root bind:open>
	<Sheet.Content side="right" class="gap-0 p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-2xl">
		{#if doc}
			<div class="flex items-center gap-1 border-b px-4 py-2.5 pr-12">
				<Button variant="ghost" size="icon-sm" aria-label="Previous record" disabled={index <= 0} onclick={() => go(-1)}><ChevronUp /></Button>
				<Button variant="ghost" size="icon-sm" aria-label="Next record" disabled={index >= hits.length - 1} onclick={() => go(1)}><ChevronDown /></Button>
				<span class="ml-1 text-xs text-muted-foreground tabular-nums">{index + 1} of {hits.length} on this page</span>
				<span class="ml-auto hidden text-2xs text-muted-foreground sm:inline"><kbd class="kbd">J</kbd> <kbd class="kbd">K</kbd> to browse</span>
			</div>

			<Sheet.Header class="gap-3 border-b p-5">
				<div class="flex gap-4">
					{#if prefs.image}
						<div class="flex aspect-video w-36 shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted">
							{#if image && !imageFailed}
								<img src={image} alt="" class="size-full object-cover" onerror={() => (imageFailed = true)} />
							{:else}
								<ImageOff class="size-5 text-muted-foreground/60" />
							{/if}
						</div>
					{/if}
					<div class="grid min-w-0 content-start gap-1.5">
						<Sheet.Title class="text-lg leading-snug">
							<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped by markHtml -->
							{@html title}
						</Sheet.Title>
						<div class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
							<button class="id-chip" onclick={() => copy(String(doc.id), 'id')} title="Copy id">
								<span class="opacity-60">id</span>{doc.id}<Copy class="size-3" />
							</button>
							<span>{Object.keys(doc).length} attributes</span>
							{#if hit?.curated}<span class="inline-flex items-center gap-1 text-success"><Pin class="size-3" /> pinned by a curation</span>{/if}
						</div>
					</div>
				</div>
			</Sheet.Header>

			<Tabs.Root bind:value={tab} class="min-h-0 flex-1 gap-0">
				<div class="flex items-center justify-between gap-2 border-b px-5 py-2">
					<Tabs.List>
						<Tabs.Trigger value="attributes">Attributes</Tabs.Trigger>
						<Tabs.Trigger value="json">JSON</Tabs.Trigger>
						{#if hit?.text_match_info}<Tabs.Trigger value="ranking">Ranking</Tabs.Trigger>{/if}
					</Tabs.List>
					<Button variant="ghost" size="sm" onclick={() => copy(JSON.stringify(doc, null, 2), 'JSON')}><Copy /> Copy JSON</Button>
				</div>
				<div class="min-h-0 flex-1 overflow-y-auto p-5">
					<Tabs.Content value="attributes"><RecordView record={doc} {collection} {hit} /></Tabs.Content>
					<Tabs.Content value="json"><JsonView value={doc} class="text-xs" /></Tabs.Content>
					<Tabs.Content value="ranking">
						{#if hit?.text_match_info}
							<p class="mb-3 text-sm text-muted-foreground">How Typesense scored this record for the current query. Higher ranks first.</p>
							<dl class="divide-y rounded-lg border">
								{#each [['text_match', hit.text_match], ...Object.entries(hit.text_match_info)] as [k, v] (k)}
									<div class="flex items-center justify-between gap-4 px-3 py-2">
										<dt class="font-mono text-xs text-muted-foreground">{k}</dt>
										<dd class="font-mono text-sm tabular-nums">{String(v)}</dd>
									</div>
								{/each}
							</dl>
						{/if}
					</Tabs.Content>
				</div>
			</Tabs.Root>

			{#if canEdit || canDelete}
				<Sheet.Footer class="flex-row justify-between border-t px-5 py-3">
					<span>{#if canDelete}<Button variant="ghost" class="text-destructive hover:text-destructive" onclick={remove}><Trash2 /> Delete</Button>{/if}</span>
					{#if canEdit}<Button variant="outline" onclick={() => onedit(doc)}><Pencil /> Edit JSON</Button>{/if}
				</Sheet.Footer>
			{/if}
		{/if}
	</Sheet.Content>
</Sheet.Root>
