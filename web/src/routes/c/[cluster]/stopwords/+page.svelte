<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import TextQuote from '@lucide/svelte/icons/text-quote';
	import SearchIcon from '@lucide/svelte/icons/search';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { ts, errorMessage, type StopwordSet } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { plural } from '#lib/galley/format.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import ManagedNotice from '#lib/galley/ManagedNotice.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'stopwords:upsert'));

	let sets = $state<StopwordSet[] | null>(null);
	let error = $state('');
	let open = $state(false);
	let editing = $state(false);
	let id = $state('');
	let locale = $state('');
	let words = $state('');
	let saving = $state(false);
	let selectedId = $state(page.url.searchParams.get('set') ?? '');
	let filter = $state('');

	const masterItems = $derived((sets ?? []).map((set) => ({ name: set.id, count: set.stopwords.length, hint: set.locale })));
	const selected = $derived(sets?.find((s) => s.id === selectedId) ?? null);
	const shownWords = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const all = [...(selected?.stopwords ?? [])].sort();
		return needle ? all.filter((w) => w.toLowerCase().includes(needle)) : all;
	});

	const parsed = $derived([...new Set(words.split(/[\n,]/).map((w) => w.trim()).filter(Boolean))]);

	async function load() {
		try {
			sets = (await ts<{ stopwords: StopwordSet[] }>(cluster, '/stopwords')).stopwords.sort((a, b) => a.id.localeCompare(b.id));
			if (!sets.some((s) => s.id === selectedId)) selectedId = sets[0]?.id ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	function edit(set: StopwordSet | null) {
		editing = !!set;
		id = set?.id ?? '';
		locale = set?.locale ?? '';
		words = [...(set?.stopwords ?? [])].sort().join('\n');
		open = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!editing && sets?.some((s) => s.id === id)) return toast.error(`A stopword set named ${id} already exists`);
		saving = true;
		try {
			const body: Record<string, unknown> = { stopwords: parsed };
			if (locale.trim()) body.locale = locale.trim();
			await ts(cluster, `/stopwords/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(body) });
			toast.success(`Stopwords ${id} saved`);
			selectedId = id;
			open = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove(set: StopwordSet) {
		if (!(await confirmDelete(cluster, `/stopwords/${encodeURIComponent(set.id)}`, {
			title: `Delete stopwords ${set.id}?`,
			description: 'Searches passing this set in the stopwords parameter will fail.'
		}, `Stopwords ${set.id} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Stopwords" description="Words removed from queries when a search passes the set in its stopwords parameter">
		{#snippet actions()}
			{#if writable}<Button onclick={() => edit(null)}><Plus /> New set</Button>{/if}
		{/snippet}
	</PageHeader>

	<ManagedNotice {cluster} resource="stopwords" />

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if sets && sets.length === 0}
		<EmptyState icon={TextQuote} title="No stopwords set" description="Create a set, then pass stopwords=<set> in your searches" />
	{:else if sets}
		<MasterDetail items={masterItems} bind:selected={selectedId} label="Stopword sets">
			{#snippet detail()}
				{#if selected}
					<DetailHeader title={selected.id}>
						{#snippet meta()}
							<span class="tabular-nums">{plural(selected.stopwords.length, 'word')}</span>
							{#if selected.locale}<span class="text-faint">·</span><span class="chip">{selected.locale}</span>{/if}
							<span class="text-faint">·</span>
							<span>used with <code class="font-mono text-xs text-foreground">stopwords={selected.id}</code></span>
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete set" title="Delete set" onclick={() => remove(selected)}><Trash2 /></Button>
								<Button variant="outline" onclick={() => edit(selected)}><Pencil /> Edit</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					{#if selected.stopwords.length > 12}
						<div class="relative w-full sm:w-72">
							<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
							<Input bind:value={filter} placeholder="Filter words" class="pl-8" />
						</div>
					{/if}
					<div class="flex flex-wrap gap-1.5 rounded-lg border bg-card p-4">
						{#each shownWords as word (word)}
							<span class="chip">{word}</span>
						{:else}
							<p class="w-full py-6 text-center text-sm text-muted-foreground">{filter ? 'No word matches this filter.' : 'This set is empty.'}</p>
						{/each}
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
			<Dialog.Title>{editing ? `Edit ${id}` : 'New stopwords set'}</Dialog.Title>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={save}>
			<div class="grid grid-cols-[1fr_8rem] gap-3">
				<div class="grid gap-2">
					<Label for="sw-id">Name</Label>
					<Input id="sw-id" bind:value={id} disabled={editing} required pattern={"[^\\/]+"} />
				</div>
				<div class="grid gap-2">
					<Label for="sw-locale">Locale</Label>
					<Input id="sw-locale" bind:value={locale} placeholder="en" />
				</div>
			</div>
			<div class="grid gap-2">
				<Label for="sw-words">Words <span class="font-normal text-muted-foreground">· one per line or comma-separated · {parsed.length}</span></Label>
				<Textarea id="sw-words" bind:value={words} rows={10} class="font-mono text-xs" />
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !id || parsed.length === 0}>Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
