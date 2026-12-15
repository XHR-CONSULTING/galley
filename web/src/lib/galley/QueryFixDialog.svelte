<script lang="ts" module>
	export type FixMode = 'synonym' | 'pin';

</script>

<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Copy from '@lucide/svelte/icons/copy';
	import X from '@lucide/svelte/icons/x';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ts, errorMessage, type Collection, type CurationItem, type SearchHit, type SearchResult, type SynonymItem } from './api';
	import { clusters } from './clusters.svelte';
	import { confirm } from './confirm.svelte';
	import { display } from './display.svelte';
	import { plain } from './record';
	import { count, plural, slug } from './format';
	import { baseName } from './collections';
	import { searchableFields } from './facets';

	let {
		open = $bindable(false),
		cluster,
		collection: collectionName,
		query,
		mode
	}: { open: boolean; cluster: string; collection: string; query: string; mode: FixMode } = $props();

	const NEW_SET = '__new__';
	const MODES = {
		synonym: { resource: 'synonyms', sets: 'synonym_sets', set: 'synonym' },
		pin: { resource: 'curations', sets: 'curation_sets', set: 'curation' }
	} as const;
	const m = $derived(MODES[mode]);
	const managed = $derived(clusters.managedWarning(cluster, m.resource));
	const writable = $derived(clusters.isWritable(cluster, `${m.sets}:upsert`));
	// Linking a set to the collection is a collection update, which curators and editors lack.
	const canLink = $derived(clusters.isWritable(cluster, 'collections:update'));

	let collection = $state<Collection | null>(null);
	let sets = $state<string[]>([]);
	let target = $state('');
	let newSet = $state('');
	let term = $state('');
	let error = $state('');
	let saving = $state(false);

	// Synonym
	let words = $state('');
	let oneWay = $state('one-way');
	// What each proposed word finds, -1 when the search failed, kept while the dialog is open.
	let found = $state<Record<string, number>>({});
	// The words already sent, answered or not: not reactive, so an answer does not search the pending ones again.
	const asked = new Set<string>();

	// Pin
	let match = $state<'exact' | 'contains'>('exact');
	let search = $state('');
	let hits = $state<SearchHit[]>([]);
	let pinned = $state<{ id: string; label: string }[]>([]);

	const linked = $derived(collection?.[m.sets] ?? []);
	const setName = $derived(target === NEW_SET ? newSet.trim() : target);
	const queryBy = $derived(collection ? searchableFields(collection).slice(0, 8).join(',') : '');
	const titleField = $derived(collection ? display.get(collection).title : 'id');
	const synonyms = $derived([...new Set(words.split(',').map((w) => w.trim()).filter((w) => w && w !== term.trim()))]);
	const preview = $derived(synonyms.slice(0, 6).map((q) => ({ q, found: found[q] })));

	const item = $derived.by((): SynonymItem | CurationItem => {
		const q = term.trim();
		const id = slug(q, '-', 'query').slice(0, 60);
		if (mode === 'synonym') {
			return oneWay === 'one-way' ? { id, root: q, synonyms } : { id, synonyms: [q, ...synonyms] };
		}
		return { id, rule: { query: q, match }, includes: pinned.map((p, i) => ({ id: p.id, position: i + 1 })) };
	});
	const choices = $derived(canLink ? sets : sets.filter((s) => linked.includes(s)));
	const ready = $derived(!!term.trim() && !!setName && (canLink || linked.includes(setName)) && (mode === 'synonym' ? synonyms.length > 0 : pinned.length > 0));

	// Reset and load what the dialog needs each time it opens.
	$effect(() => {
		if (!open) return;
		term = query;
		words = '';
		search = query;
		pinned = [];
		hits = [];
		found = {};
		asked.clear();
		error = '';
		newSet = `${baseName(collectionName)}-${m.resource}`;
		load();
	});

	async function load() {
		try {
			const [c, s] = await Promise.all([
				ts<Collection>(cluster, `/collections/${encodeURIComponent(collectionName)}`),
				ts<{ name: string }[]>(cluster, `/${m.sets}`)
			]);
			collection = c;
			sets = s.map((x) => x.name).sort();
			// The set already linked to the collection, else a new one named after it.
			target = (c[m.sets] ?? []).find((n) => sets.includes(n)) ?? (canLink ? NEW_SET : '');
		} catch (e) {
			error = errorMessage(e);
		}
	}

	const searchPath = (p: URLSearchParams) => `/collections/${encodeURIComponent(collectionName)}/documents/search?${p}`;

	// Synonym: what each proposed word finds, to check it is worth adding. Each word is searched once.
	$effect(() => {
		if (mode !== 'synonym' || !open || !queryBy) return;
		const missing = preview.map((p) => p.q).filter((q) => !asked.has(q));
		if (!missing.length) return;
		const timer = setTimeout(() => {
			for (const q of missing) {
				asked.add(q);
				ts<SearchResult>(cluster, searchPath(new URLSearchParams({ q, query_by: queryBy, per_page: '0' }))).then(
					(r) => (found[q] = r.found),
					() => (found[q] = -1)
				);
			}
		}, 300);
		return () => clearTimeout(timer);
	});

	// Pin: find the documents to put first. A newer search drops the answer of an older one.
	$effect(() => {
		if (mode !== 'pin' || !open || !queryBy) return;
		const p = new URLSearchParams({ q: search.trim() || '*', query_by: queryBy, per_page: '8', enable_overrides: 'false' });
		let current = true;
		const timer = setTimeout(async () => {
			try {
				const r = await ts<SearchResult>(cluster, searchPath(p));
				if (current) hits = r.hits;
			} catch (e) {
				if (current) error = errorMessage(e);
			}
		}, 250);
		return () => {
			current = false;
			clearTimeout(timer);
		};
	});

	const labelOf = (doc: Record<string, unknown>) => plain(doc[titleField]) || String(doc.id);

	function pin(doc: Record<string, unknown>) {
		const id = String(doc.id);
		if (!pinned.some((p) => p.id === id)) pinned = [...pinned, { id, label: labelOf(doc) }];
	}

	function moveUp(i: number) {
		if (i === 0) return;
		const next = [...pinned];
		[next[i - 1], next[i]] = [next[i], next[i - 1]];
		pinned = next;
	}

	async function copy() {
		await navigator.clipboard.writeText(JSON.stringify(item, null, 2));
		toast.success(`${mode === 'synonym' ? 'Synonym' : 'Curation rule'} copied as JSON`);
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		saving = true;
		try {
			const set = encodeURIComponent(setName);
			if (sets.includes(setName)) {
				const path = `/${m.sets}/${set}/items/${encodeURIComponent(item.id)}`;
				// Saving upserts by id: an item of the same id would be replaced, so show what it holds first.
				const existing = await ts<SynonymItem | CurationItem>(cluster, path).catch(() => null);
				if (
					existing &&
					!(await confirm({
						title: `Replace ${item.id} in ${setName}?`,
						description: `This ${m.set === 'synonym' ? 'synonym' : 'curation rule'} already exists: ${JSON.stringify(existing)}. Saving replaces it.`,
						confirmLabel: 'Replace'
					}))
				)
					return;
				await ts(cluster, path, { method: 'PUT', body: JSON.stringify(item) });
			} else {
				await ts(cluster, `/${m.sets}/${set}`, { method: 'PUT', body: JSON.stringify({ items: [item] }) });
			}
			// A set only applies to the collections it is linked to.
			if (!linked.includes(setName)) {
				await ts(cluster, `/collections/${encodeURIComponent(collectionName)}`, {
					method: 'PATCH',
					body: JSON.stringify({ [m.sets]: [...linked, setName] })
				});
			}
			toast.success(mode === 'synonym' ? `“${term.trim()}” now also searches ${synonyms.join(', ')}` : `${plural(pinned.length, 'result')} pinned for “${term.trim()}”`);
			open = false;
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-xl">
		<Dialog.Header>
			<Dialog.Title>{mode === 'synonym' ? 'Add a synonym' : 'Pin results'} for “{query}”</Dialog.Title>
			<Dialog.Description>
				{mode === 'synonym'
					? 'The query found nothing: make it also search words that do find what people want.'
					: 'The query found nothing: choose the documents it should show first.'}
				Applies to <span class="font-mono text-xs">{collectionName}</span>.
			</Dialog.Description>
		</Dialog.Header>

		{#if managed}
			<Alert.Root variant="warning"><Alert.Description>{managed} Copy it as JSON to add it there.</Alert.Description></Alert.Root>
		{/if}
		{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

		<form class="grid gap-4" onsubmit={save}>
			<div class="grid gap-2">
				<Label for="fix-term">Query</Label>
				<Input id="fix-term" bind:value={term} required />
			</div>

			{#if mode === 'synonym'}
				<div class="grid gap-2">
					<Label for="fix-words">Also search for <span class="font-normal text-muted-foreground">· comma-separated</span></Label>
					<Input id="fix-words" bind:value={words} placeholder="dragon tactics, dragon tactic iv" />
					{#if preview.length}
						<p class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
							{#each preview as p (p.q)}
								<span>{p.q}: <span class={p.found === 0 ? 'text-warning' : 'text-foreground tabular-nums'}>{p.found === undefined ? '…' : p.found < 0 ? '?' : `${count(p.found)} found`}</span></span>
							{/each}
						</p>
					{/if}
				</div>
				<RadioGroup.Root bind:value={oneWay} class="grid gap-2 sm:grid-cols-2">
					<Label class="flex items-start gap-2 rounded-md border p-3 font-normal">
						<RadioGroup.Item value="one-way" class="mt-0.5" />
						<span class="grid gap-0.5"><span class="text-sm">One way</span><span class="text-xs text-muted-foreground">Searching “{term || query}” also finds these words, not the reverse.</span></span>
					</Label>
					<Label class="flex items-start gap-2 rounded-md border p-3 font-normal">
						<RadioGroup.Item value="multi-way" class="mt-0.5" />
						<span class="grid gap-0.5"><span class="text-sm">Both ways</span><span class="text-xs text-muted-foreground">Every word of the group finds the others.</span></span>
					</Label>
				</RadioGroup.Root>
			{:else}
				<div class="grid gap-2">
					<Label for="fix-match">When the query</Label>
					<Select.Root type="single" bind:value={match}>
						<Select.Trigger id="fix-match" class="w-full">{match === 'exact' ? 'is exactly this' : 'contains this'}</Select.Trigger>
						<Select.Content>
							<Select.Item value="exact" label="is exactly this">is exactly this</Select.Item>
							<Select.Item value="contains" label="contains this">contains this</Select.Item>
						</Select.Content>
					</Select.Root>
				</div>
				<div class="grid gap-2">
					<Label for="fix-search">Find the documents to show</Label>
					<Input id="fix-search" bind:value={search} placeholder="Search {collectionName}" />
					<ul class="max-h-48 divide-y overflow-auto rounded-md border text-sm">
						{#each hits as h (h.document.id)}
							{@const id = String(h.document.id)}
							<li class="flex items-center justify-between gap-2 px-3 py-1.5">
								<span class="min-w-0 truncate">{labelOf(h.document)} <span class="font-mono text-2xs text-faint">#{id}</span></span>
								<Button type="button" size="sm" variant="ghost" disabled={pinned.some((p) => p.id === id)} onclick={() => pin(h.document)}>Pin</Button>
							</li>
						{:else}
							<li class="px-3 py-4 text-center text-xs text-muted-foreground">No document found: try other words.</li>
						{/each}
					</ul>
				</div>
				{#if pinned.length}
					<div class="grid gap-1.5">
						<span class="text-sm font-medium">Shown first, in this order</span>
						<ol class="grid gap-1">
							{#each pinned as p, i (p.id)}
								<li class="flex items-center gap-2 rounded-md bg-muted/50 px-3 py-1 text-sm">
									<span class="w-4 text-xs text-faint tabular-nums">{i + 1}</span>
									<span class="min-w-0 flex-1 truncate">{p.label} <span class="font-mono text-2xs text-faint">#{p.id}</span></span>
									<Button type="button" size="icon-sm" variant="ghost" aria-label="Move up" disabled={i === 0} onclick={() => moveUp(i)}><ArrowUp /></Button>
									<Button type="button" size="icon-sm" variant="ghost" aria-label="Unpin" onclick={() => (pinned = pinned.filter((x) => x.id !== p.id))}><X /></Button>
								</li>
							{/each}
						</ol>
					</div>
				{/if}
			{/if}

			<div class="grid gap-2">
				<Label for="fix-set" class="capitalize">{m.set} set</Label>
				<Select.Root type="single" bind:value={target}>
					<Select.Trigger id="fix-set" class="w-full">
						<span class="truncate font-mono text-xs">{target === NEW_SET ? 'New set…' : target || '…'}</span>
					</Select.Trigger>
					<Select.Content>
						{#each choices as s (s)}
							<Select.Item value={s} label={s}>
								<span class="truncate font-mono text-xs">{s}</span>
								{#if linked.includes(s)}<span class="text-2xs text-faint">linked</span>{/if}
							</Select.Item>
						{/each}
						{#if canLink}<Select.Item value={NEW_SET} label="New set…">New set…</Select.Item>{/if}
					</Select.Content>
				</Select.Root>
				{#if target === NEW_SET}
					<Input bind:value={newSet} aria-label="Name of the new set" class="font-mono text-xs" required />
				{/if}
				{#if writable && !canLink && choices.length === 0}
					<p class="text-xs text-warning">No {m.set} set is linked to {collectionName}, and your key cannot link one (collections:update). Ask an admin, or copy the rule as JSON.</p>
				{:else if setName && !linked.includes(setName)}
					<p class="text-xs text-muted-foreground">The set will be linked to {collectionName}, so that it applies to its searches.</p>
				{/if}
			</div>

			<Dialog.Footer class="gap-2 sm:justify-between">
				<Button type="button" variant="ghost" onclick={copy} disabled={!ready}><Copy /> Copy as JSON</Button>
				<div class="flex gap-2">
					<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
					{#if writable}<Button type="submit" disabled={saving || !ready}>{managed ? 'Save anyway' : 'Save'}</Button>{/if}
				</div>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
