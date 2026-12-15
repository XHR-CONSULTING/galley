<script lang="ts">
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import SearchIcon from '@lucide/svelte/icons/search';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import Link2 from '@lucide/svelte/icons/link-2';
	import Plus from '@lucide/svelte/icons/plus';
	import Ellipsis from '@lucide/svelte/icons/ellipsis';
	import Table2 from '@lucide/svelte/icons/table-2';
	import SearchCode from '@lucide/svelte/icons/search-code';
	import ListTree from '@lucide/svelte/icons/list-tree';
	import Copy from '@lucide/svelte/icons/copy';
	import CopyPlus from '@lucide/svelte/icons/copy-plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Database from '@lucide/svelte/icons/database';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, errorMessage, type Alias, type Collection } from '#lib/galley/api.js';
	import { count, date, relative } from '#lib/galley/format.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { collectionHref, copyName, deleteCollection, schemaOf } from '#lib/galley/collections.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import CollectionForm from '#lib/galley/CollectionForm.svelte';
	import SchemaFromFile from '#lib/galley/SchemaFromFile.svelte';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { forImport, type Doc } from '#lib/galley/infer.js';
	import type { Field } from '#lib/galley/api.js';
	import { cn } from '#lib/utils.js';

	type SortKey = 'name' | 'num_documents' | 'fields' | 'created_at';
	type Scope = 'all' | 'aliased' | 'unaliased';

	const cluster = $derived(page.params.cluster ?? '');

	let collections = $state<Collection[] | null>(null);
	let aliases = $state<Alias[]>([]);
	let error = $state('');
	let filter = $state('');
	let scope = $state<Scope>('all');
	let sortKey = $state<SortKey>('name');
	let sortDesc = $state(false);
	let createOpen = $state(false);
	let creating = $state(false);
	let schema = $state('');
	let cloneOf = $state('');
	// Documents read from a file to detect the schema, imported after the creation when importSample is set.
	// Raw: replaced whole, never mutated, and possibly large, so not worth a deep proxy.
	let sample = $state.raw<Doc[]>([]);
	let importSample = $state(true);
	let formKey = $state(0);
	const fromFile = $derived(clusters.feature('schema_from_file') && !cloneOf);

	function detected(s: Record<string, unknown>, docs: Doc[]) {
		schema = JSON.stringify(s, null, 2);
		sample = docs;
		// The form reads the schema when it mounts.
		formKey++;
	}

	const writable = $derived(clusters.isWritable(cluster, 'collections:create'));
	const deletable = $derived(clusters.isWritable(cluster, 'collections:delete'));
	const schemaError = $derived.by(() => {
		try {
			const v = JSON.parse(schema);
			return v?.name ? '' : 'name is required';
		} catch (e) {
			return errorMessage(e);
		}
	});

	function openClone(c: Collection) {
		cloneOf = c.name;
		schema = JSON.stringify(schemaOf(c, copyName(c.name)), null, 2);
		createOpen = true;
	}

	function openCreate() {
		cloneOf = '';
		sample = [];
		importSample = true;
		const stamp = new Date().toISOString().replace(/\D/g, '').slice(0, 14);
		schema = JSON.stringify(
			{
				name: `products_${stamp}`,
				fields: [
					{ name: 'name', type: 'string' },
					{ name: 'brand', type: 'string', facet: true },
					{ name: 'price', type: 'float' },
					{ name: 'popularity', type: 'int32', sort: true },
					{ name: '.*_facet', type: 'auto', facet: true }
				],
				default_sorting_field: 'popularity'
			},
			null,
			2
		);
		createOpen = true;
	}

	async function create() {
		creating = true;
		let created: Collection;
		try {
			created = await ts<Collection>(cluster, '/collections', { method: 'POST', body: schema });
		} catch (e) {
			toast.error(errorMessage(e));
			creating = false;
			return;
		}
		toast.success(`Collection ${created.name} created`);
		// The collection exists from here: an import failure is reported, never left in the creation dialog.
		if (fromFile && importSample && sample.length) {
			try {
				const raw = await ts<unknown>(cluster, `/collections/${encodeURIComponent(created.name)}/documents/import?action=create`, {
					method: 'POST',
					headers: { 'Content-Type': 'text/plain' },
					body: forImport(sample, (JSON.parse(schema) as { fields?: Field[] }).fields ?? [])
				});
				const lines = typeof raw === 'string' ? raw.split('\n').filter(Boolean) : [JSON.stringify(raw)];
				const failed = lines.filter((l) => !l.includes('"success":true')).length;
				if (failed) toast.warning(`${lines.length - failed} documents imported, ${failed} refused: see the import dialog of the collection to retry`);
				else toast.success(`${lines.length} documents imported`);
			} catch (e) {
				toast.error(`The documents were not imported: ${errorMessage(e)}. Import them from the collection.`);
			}
		}
		creating = false;
		createOpen = false;
		await goto(collectionHref(cluster, created.name));
	}

	async function load() {
		try {
			[collections, aliases] = await Promise.all([
				ts<Collection[]>(cluster, '/collections'),
				ts<{ aliases: Alias[] }>(cluster, '/aliases').then((r) => r.aliases)
			]);
			error = '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	// "Duplicate schema" on a collection page lands here with ?clone=<name>; it opens once the list and the rights are known.
	let pendingClone = $state(page.url.searchParams.get('clone') ?? '');
	$effect(() => {
		if (!pendingClone || !collections || !writable) return;
		const c = collections.find((x) => x.name === pendingClone);
		pendingClone = '';
		if (c) openClone(c);
	});

	const aliasesByCollection = $derived.by(() => {
		const map = new Map<string, string[]>();
		for (const a of aliases) map.set(a.collection_name, [...(map.get(a.collection_name) ?? []), a.name]);
		return map;
	});

	const scoped = $derived(
		(collections ?? []).filter((c) => scope === 'all' || (scope === 'aliased') === aliasesByCollection.has(c.name))
	);

	const rows = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const value = (c: Collection) => (sortKey === 'fields' ? c.fields.length : c[sortKey]);
		return scoped
			.filter((c) => !needle || c.name.toLowerCase().includes(needle) || aliasesByCollection.get(c.name)?.some((a) => a.includes(needle)))
			.sort((a, b) => {
				const [x, y] = [value(a), value(b)];
				const cmp = typeof x === 'string' ? x.localeCompare(y as string) : (x as number) - (y as number);
				return sortDesc ? -cmp : cmp;
			});
	});

	const counts = $derived({
		all: collections?.length ?? 0,
		aliased: (collections ?? []).filter((c) => aliasesByCollection.has(c.name)).length,
		unaliased: (collections ?? []).filter((c) => !aliasesByCollection.has(c.name)).length
	});

	function sortBy(key: SortKey) {
		sortDesc = sortKey === key ? !sortDesc : key !== 'name';
		sortKey = key;
	}

	async function copyText(name: string) {
		await navigator.clipboard.writeText(name);
		toast.success('Name copied');
	}

	async function remove(c: Collection) {
		if (await deleteCollection(cluster, c, aliasesByCollection.get(c.name) ?? [])) await load();
	}
</script>

{#snippet header(key: SortKey, label: string, right = false)}
	<button
		class={cn('inline-flex items-center gap-1 rounded-sm hover:text-foreground', right && 'ml-auto', sortKey === key && 'text-foreground')}
		onclick={() => sortBy(key)}
		aria-pressed={sortKey === key}
	>
		{label}
		{#if sortKey === key}
			{#if sortDesc}<ArrowDown class="size-3" />{:else}<ArrowUp class="size-3" />{/if}
		{/if}
	</button>
{/snippet}

<div class="page">
	<PageHeader title="Collections" description={collections ? `${count(collections.length)} collections, ${count(aliases.length)} aliases` : 'Loading…'}>
		{#snippet actions()}
			{#if writable}<Button onclick={openCreate}><Plus /> New collection</Button>{/if}
		{/snippet}
	</PageHeader>

	{#if error}
		<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
	{/if}

	<div class="grid gap-3">
		<div class="flex flex-wrap items-center gap-2">
			<div class="relative w-full sm:w-72">
				<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
				<Input bind:value={filter} placeholder="Filter by name or alias" class="pl-8" />
			</div>
			<div class="seg" role="radiogroup" aria-label="Show">
				{#each [['all', 'All'], ['aliased', 'With alias'], ['unaliased', 'Without alias']] as [value, label] (value)}
					<button role="radio" aria-checked={scope === value} class={scope === value ? 'is-on' : ''} onclick={() => (scope = value as Scope)}>
						{label} <span class="tabular-nums text-faint">{counts[value as Scope]}</span>
					</button>
				{/each}
			</div>
		</div>

		{#if collections && collections.length === 0}
			<EmptyState icon={Database} title="No collection" description="Create one from a JSON schema, then import documents">
				{#if writable}<Button onclick={openCreate}><Plus /> New collection</Button>{/if}
			</EmptyState>
		{:else}
			<div class="table-frame">
				<Table.Root>
					<Table.Header>
						<Table.Row class="hover:bg-transparent">
							<Table.Head>{@render header('name', 'Name')}</Table.Head>
							<Table.Head class="w-32 text-right">{@render header('num_documents', 'Documents', true)}</Table.Head>
							<Table.Head class="hidden w-24 text-right md:table-cell">{@render header('fields', 'Fields', true)}</Table.Head>
							<Table.Head class="hidden w-40 lg:table-cell">{@render header('created_at', 'Created')}</Table.Head>
							<Table.Head class="w-12"><span class="sr-only">Actions</span></Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#if !collections && !error}
							{#each Array(6) as _, i (i)}
								<Table.Row>
									<Table.Cell><Skeleton class="h-4 w-72" /></Table.Cell>
									<Table.Cell><Skeleton class="ml-auto h-4 w-16" /></Table.Cell>
									<Table.Cell class="hidden md:table-cell"><Skeleton class="ml-auto h-4 w-8" /></Table.Cell>
									<Table.Cell class="hidden lg:table-cell"><Skeleton class="h-4 w-24" /></Table.Cell>
									<Table.Cell></Table.Cell>
								</Table.Row>
							{/each}
						{/if}
						{#each rows as c (c.name)}
							{@const names = aliasesByCollection.get(c.name) ?? []}
							<Table.Row class="group">
								<Table.Cell class="max-w-0 w-full">
									<div class="flex min-w-0 items-center gap-2">
										<a href={collectionHref(cluster, c.name)} class="truncate font-mono text-xs text-foreground hover:text-primary">{c.name}</a>
										{#each names as alias (alias)}
											<span class="inline-flex shrink-0 items-center gap-1 rounded-sm border bg-muted px-1.5 text-2xs leading-5 text-muted-foreground">
												<Link2 class="size-3" />{alias}
											</span>
										{/each}
									</div>
								</Table.Cell>
								<Table.Cell class={cn('text-right tabular-nums', c.num_documents === 0 && 'text-faint')}>{count(c.num_documents)}</Table.Cell>
								<Table.Cell class="hidden text-right text-muted-foreground tabular-nums md:table-cell">{c.fields.length}</Table.Cell>
								<Table.Cell class="hidden text-muted-foreground lg:table-cell" title={date(c.created_at)}>{relative(c.created_at)}</Table.Cell>
								<Table.Cell class="pr-2 text-right">
									<DropdownMenu.Root>
										<DropdownMenu.Trigger>
											{#snippet child({ props })}
												<Button {...props} variant="ghost" size="icon-sm" class="opacity-60 group-hover:opacity-100 data-[state=open]:opacity-100" aria-label="Actions for {c.name}">
													<Ellipsis />
												</Button>
											{/snippet}
										</DropdownMenu.Trigger>
										<DropdownMenu.Content align="end" class="w-48">
											<DropdownMenu.Item onSelect={() => goto(collectionHref(cluster, c.name))}><Table2 /> Documents</DropdownMenu.Item>
											<DropdownMenu.Item onSelect={() => goto(`/c/${cluster}/search?collection=${encodeURIComponent(c.name)}`)}><SearchCode /> Search Lab</DropdownMenu.Item>
											<DropdownMenu.Item onSelect={() => goto(collectionHref(cluster, c.name, 'schema'))}><ListTree /> Schema</DropdownMenu.Item>
											<DropdownMenu.Separator />
											<DropdownMenu.Item onSelect={() => copyText(c.name)}><Copy /> Copy name</DropdownMenu.Item>
											{#if writable}<DropdownMenu.Item onSelect={() => openClone(c)}><CopyPlus /> Duplicate schema…</DropdownMenu.Item>{/if}
											{#if deletable}
												<DropdownMenu.Separator />
												<DropdownMenu.Item variant="destructive" onSelect={() => remove(c)}><Trash2 /> Delete…</DropdownMenu.Item>
											{/if}
										</DropdownMenu.Content>
									</DropdownMenu.Root>
								</Table.Cell>
							</Table.Row>
						{:else}
							{#if collections}
								<Table.Row class="hover:bg-transparent">
									<Table.Cell colspan={5} class="h-24 text-center text-muted-foreground">No collection matches</Table.Cell>
								</Table.Row>
							{/if}
						{/each}
					</Table.Body>
				</Table.Root>
			</div>
			{#if collections}
				<p class="text-xs text-faint">{count(rows.length)} of {count(collections.length)} shown</p>
			{/if}
		{/if}
	</div>
</div>

<Dialog.Root bind:open={createOpen}>
	<Dialog.Content class="sm:max-w-4xl">
		<Dialog.Header>
			<Dialog.Title>{cloneOf ? `Duplicate ${cloneOf}` : 'New collection'}</Dialog.Title>
			<Dialog.Description>
				{#if cloneOf}
					Same schema and options, no documents. Import them afterwards, then switch the alias.
				{:else}
					Fields can be added, changed or dropped later; token separators and symbols cannot.
				{/if}
			</Dialog.Description>
		</Dialog.Header>
		{#if createOpen && fromFile}
			<SchemaFromFile ondetect={detected} />
			{#if sample.length}
				<Label class="flex items-center gap-2 font-normal"><Checkbox bind:checked={importSample} /> Import the {sample.length} documents once the collection is created</Label>
			{/if}
		{/if}
		{#if createOpen}{#key formKey}<CollectionForm bind:value={schema} />{/key}{/if}
		{#if schemaError}<p class="text-xs text-destructive">{schemaError}</p>{/if}
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (createOpen = false)}>Cancel</Button>
			<Button disabled={creating || !!schemaError} onclick={create}>Create</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
