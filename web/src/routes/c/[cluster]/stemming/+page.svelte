<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import SpellCheck from '@lucide/svelte/icons/spell-check';
	import SearchIcon from '@lucide/svelte/icons/search';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { ts, errorMessage, type Collection, type StemmingDictionary } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirm, confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { plural } from '#lib/galley/format.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'stemming/dictionaries:create'));

	let dictionaries = $state<StemmingDictionary[] | null>(null);
	let collections = $state<Collection[]>([]);
	let error = $state('');
	let selectedId = $state(page.url.searchParams.get('dictionary') ?? '');
	let filter = $state('');

	let open = $state(false);
	let editing = $state(false);
	let id = $state('');
	let text = $state('');
	let saving = $state(false);

	const masterItems = $derived((dictionaries ?? []).map((d) => ({ name: d.id, count: d.words.length })));
	const selected = $derived(dictionaries?.find((d) => d.id === selectedId) ?? null);
	const shown = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const all = [...(selected?.words ?? [])].sort((a, b) => a.root.localeCompare(b.root) || a.word.localeCompare(b.word));
		return needle ? all.filter((w) => w.word.toLowerCase().includes(needle) || w.root.toLowerCase().includes(needle)) : all;
	});
	/** The fields using each dictionary, as "collection.field". */
	const usedBy = $derived.by(() => {
		const map = new Map<string, string[]>();
		for (const c of collections) {
			for (const f of c.fields) {
				if (f.stem_dictionary) map.set(f.stem_dictionary, [...(map.get(f.stem_dictionary) ?? []), `${c.name}.${f.name}`]);
			}
		}
		return map;
	});

	/** One pair per line: "word root", "word, root", "word => root" or a JSON line {"word", "root"}. */
	const parsed = $derived.by(() => {
		const words: { word: string; root: string }[] = [];
		const bad: number[] = [];
		text.split('\n').forEach((line, i) => {
			const l = line.trim();
			if (!l) return;
			if (l.startsWith('{')) {
				try {
					const o = JSON.parse(l);
					if (typeof o.word === 'string' && typeof o.root === 'string') return void words.push({ word: o.word, root: o.root });
				} catch {
					// Reported below.
				}
				return void bad.push(i + 1);
			}
			const parts = l.split(/\s*(?:=>|->|,|\t|\s)\s*/).filter(Boolean);
			if (parts.length === 2) words.push({ word: parts[0], root: parts[1] });
			else bad.push(i + 1);
		});
		return { words, bad };
	});

	async function load() {
		try {
			const ids = (await ts<{ dictionaries: string[] }>(cluster, '/stemming/dictionaries')).dictionaries ?? [];
			const all = await Promise.all(ids.map((d) => ts<StemmingDictionary>(cluster, `/stemming/dictionaries/${encodeURIComponent(d)}`)));
			dictionaries = all.map((d) => ({ id: d.id, words: d.words ?? [] })).sort((a, b) => a.id.localeCompare(b.id));
			if (!dictionaries.some((d) => d.id === selectedId)) selectedId = dictionaries[0]?.id ?? '';
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(() => {
		load();
		// Only used to show where a dictionary is used, so loaded once and quietly.
		ts<Collection[]>(cluster, '/collections').then((c) => (collections = c), () => {});
	});

	function edit(d: StemmingDictionary | null) {
		editing = !!d;
		id = d?.id ?? '';
		text = (d?.words ?? []).map((w) => `${w.word} ${w.root}`).join('\n');
		open = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!editing && dictionaries?.some((d) => d.id === id)) return toast.error(`A dictionary named ${id} already exists`);
		saving = true;
		try {
			const importWords = (words: { word: string; root: string }[]) =>
				ts(cluster, `/stemming/dictionaries/import?id=${encodeURIComponent(id)}`, {
					method: 'POST',
					body: words.map((w) => JSON.stringify({ word: w.word, root: w.root })).join('\n'),
					headers: { 'Content-Type': 'text/plain' }
				});
			// Importing adds to a dictionary: to drop words, it is deleted and imported again.
			const previous = editing ? (selected?.words ?? []) : [];
			const kept = new Set(parsed.words.map((w) => w.word));
			const replaced = previous.some((w) => !kept.has(w.word));
			if (replaced) await ts(cluster, `/stemming/dictionaries/${encodeURIComponent(id)}`, { method: 'DELETE' });
			try {
				await importWords(parsed.words);
			} catch (e) {
				// Deleted but not imported again: put the previous words back rather than leave the fields without it.
				if (replaced) await importWords(previous).catch(() => toast.error(`Dictionary ${id} could not be restored: import its words again`));
				throw e;
			}
			toast.success(`Dictionary ${id} saved`);
			selectedId = id;
			open = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove(d: StemmingDictionary) {
		const fields = usedBy.get(d.id) ?? [];
		if (fields.length && !(await confirm({ title: `${d.id} is used by ${plural(fields.length, 'field')}`, description: `${fields.join(', ')}. Typesense may refuse new documents in these collections without it.`, confirmLabel: 'Continue' }))) return;
		if (!(await confirmDelete(cluster, `/stemming/dictionaries/${encodeURIComponent(d.id)}`, { title: `Delete dictionary ${d.id}?`, typeToConfirm: d.id }, `Dictionary ${d.id} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Stemming" description="Dictionaries mapping irregular words to their root (mice → mouse), used by fields that set stem_dictionary">
		{#snippet actions()}
			{#if writable}<Button onclick={() => edit(null)}><Plus /> New dictionary</Button>{/if}
		{/snippet}
	</PageHeader>

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if dictionaries && dictionaries.length === 0}
		<EmptyState icon={SpellCheck} title="No stemming dictionary" description="Typesense's built-in stemmer handles regular words. Add a dictionary for the irregular ones and your own vocabulary, then set stem_dictionary on a field." />
	{:else if dictionaries}
		<MasterDetail items={masterItems} bind:selected={selectedId} label="Dictionaries" param="dictionary">
			{#snippet detail()}
				{#if selected}
					{@const fields = usedBy.get(selected.id) ?? []}
					<DetailHeader title={selected.id}>
						{#snippet meta()}
							<span class="tabular-nums">{plural(selected.words.length, 'word')}</span>
							<span class="text-faint">·</span>
							{#if fields.length}
								<span>used by <span class="font-mono text-xs text-foreground">{fields.join(', ')}</span></span>
							{:else}
								<span class="inline-flex items-center gap-1.5 text-warning"><TriangleAlert class="size-3.5" /> No field uses it</span>
							{/if}
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete dictionary" title="Delete dictionary" onclick={() => remove(selected)}><Trash2 /></Button>
								<Button variant="outline" onclick={() => edit(selected)}><Pencil /> Edit</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					{#if selected.words.length > 12}
						<div class="relative w-full sm:w-72">
							<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
							<Input bind:value={filter} placeholder="Filter words" class="pl-8" />
						</div>
					{/if}
					<div class="table-frame">
						<Table.Root>
							<Table.Header>
								<Table.Row><Table.Head>Word</Table.Head><Table.Head>Root</Table.Head></Table.Row>
							</Table.Header>
							<Table.Body>
								{#each shown as w (w.word)}
									<Table.Row><Table.Cell class="font-mono text-xs">{w.word}</Table.Cell><Table.Cell class="font-mono text-xs">{w.root}</Table.Cell></Table.Row>
								{:else}
									<Table.Row><Table.Cell colspan={2} class="py-6 text-center text-muted-foreground">{filter ? 'No word matches this filter.' : 'This dictionary is empty.'}</Table.Cell></Table.Row>
								{/each}
							</Table.Body>
						</Table.Root>
					</div>
				{/if}
			{/snippet}
		</MasterDetail>
	{:else if !error}
		<div class="grid gap-6 lg:grid-cols-[17rem_1fr]"><Skeleton class="h-72" /><Skeleton class="h-72" /></div>
	{/if}
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title>{editing ? `Edit ${id}` : 'New stemming dictionary'}</Dialog.Title>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={save}>
			<div class="grid gap-2">
				<Label for="st-id">Name</Label>
				<Input id="st-id" bind:value={id} disabled={editing} required pattern={"[A-Za-z0-9_\\-]+"} placeholder="irregular-plurals" />
			</div>
			<div class="grid gap-2">
				<Label for="st-words">Words <span class="font-normal text-muted-foreground">· one “word root” pair per line · {parsed.words.length}</span></Label>
				<Textarea id="st-words" bind:value={text} rows={12} class="font-mono text-xs" placeholder={'mice mouse\ngeese goose\nchildren child'} />
				{#if parsed.bad.length}<p class="text-xs text-destructive">Lines {parsed.bad.slice(0, 8).join(', ')}{parsed.bad.length > 8 ? '…' : ''} are not a word and a root.</p>{/if}
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !id || parsed.words.length === 0 || parsed.bad.length > 0}>Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
