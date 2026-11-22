<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right';
	import SearchIcon from '@lucide/svelte/icons/search';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import ArrowRight from '@lucide/svelte/icons/arrow-right';
	import Link2 from '@lucide/svelte/icons/link-2';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { collectionHref } from '#lib/galley/collections.js';
	import { ts, errorMessage, type Alias, type Collection } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirm, confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { count, plural, relative } from '#lib/galley/format.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'aliases:upsert'));
	const deletable = $derived(clusters.isWritable(cluster, 'aliases:delete'));

	let aliases = $state<Alias[] | null>(null);
	let collections = $state<Collection[]>([]);
	let error = $state('');

	let open = $state(false);
	let editing = $state<Alias | null>(null);
	let name = $state('');
	let target = $state('');
	let saving = $state(false);

	let filter = $state('');
	const shown = $derived.by(() => {
		const needle = filter.trim().toLowerCase();
		const all = aliases ?? [];
		return needle ? all.filter((a) => a.name.toLowerCase().includes(needle) || a.collection_name.toLowerCase().includes(needle)) : all;
	});
	const byName = $derived(new Map(collections.map((c) => [c.name, c])));

	async function load() {
		try {
			[aliases, collections] = await Promise.all([
				ts<{ aliases: Alias[] }>(cluster, '/aliases').then((r) => r.aliases.sort((a, b) => a.name.localeCompare(b.name))),
				ts<Collection[]>(cluster, '/collections')
			]);
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	function edit(alias: Alias | null) {
		editing = alias;
		name = alias?.name ?? '';
		target = alias?.collection_name ?? '';
		open = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		// "New alias" with a name already in use switches it too.
		const current = editing ?? aliases?.find((a) => a.name === name);
		if (current && current.collection_name !== target) {
			const from = byName.get(current.collection_name)?.num_documents ?? 0;
			const to = byName.get(target)?.num_documents ?? 0;
			const ok = await confirm({
				title: `Switch ${name}?`,
				description: `Every search on "${name}" will immediately read ${target} (${count(to)} documents) instead of ${current.collection_name} (${count(from)} documents).`,
				confirmLabel: 'Switch alias'
			});
			if (!ok) return;
		}
		saving = true;
		try {
			await ts(cluster, `/aliases/${encodeURIComponent(name)}`, { method: 'PUT', body: JSON.stringify({ collection_name: target }) });
			toast.success(`${name} → ${target}`);
			open = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove(alias: Alias) {
		if (!(await confirmDelete(cluster, `/aliases/${encodeURIComponent(alias.name)}`, {
			title: `Delete alias ${alias.name}?`,
			description: `Searches on "${alias.name}" will fail. The collection ${alias.collection_name} is kept.`,
			typeToConfirm: alias.name
		}, `Alias ${alias.name} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Aliases" description="Stable names pointing to a collection. Switch them to reindex without downtime.">
		{#snippet actions()}
			{#if writable}<Button onclick={() => edit(null)}><Plus /> New alias</Button>{/if}
		{/snippet}
	</PageHeader>

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if aliases && aliases.length === 0}
		<EmptyState icon={Link2} title="No alias" description="Point a stable name to a collection, then switch it to a new collection after a reindex" />
	{:else if aliases}
		<div class="flex flex-wrap items-center justify-between gap-3">
			<div class="relative w-full sm:w-72">
				<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
				<Input bind:value={filter} placeholder="Filter by alias or collection" class="pl-8" />
			</div>
			<span class="text-xs text-faint tabular-nums">{shown.length === aliases.length ? plural(aliases.length, 'alias', 'aliases') : `${shown.length} of ${aliases.length} shown`}</span>
		</div>
		<div class="table-frame">
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>Alias</Table.Head>
						<Table.Head>Collection</Table.Head>
						<Table.Head class="text-right">Documents</Table.Head>
						<Table.Head class="hidden md:table-cell">Collection created</Table.Head>
						<Table.Head class="w-28"><span class="sr-only">Actions</span></Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each shown as alias (alias.name)}
						{@const c = byName.get(alias.collection_name)}
						<Table.Row class="group">
							<Table.Cell>
								<span class="inline-flex items-center gap-2 font-mono text-xs font-medium"><Link2 class="size-3.5 text-faint" />{alias.name}</span>
							</Table.Cell>
							<Table.Cell>
								<span class="inline-flex min-w-0 items-center gap-2">
									<ArrowRight class="size-3.5 shrink-0 text-faint" />
									<a class="truncate font-mono text-xs text-muted-foreground hover:text-foreground hover:underline" href={collectionHref(cluster, alias.collection_name)}>{alias.collection_name}</a>
									{#if !c}<Badge variant="destructive">missing</Badge>{/if}
								</span>
							</Table.Cell>
							<Table.Cell class="text-right tabular-nums">{c ? count(c.num_documents) : '–'}</Table.Cell>
							<Table.Cell class="hidden text-muted-foreground md:table-cell">{c ? relative(c.created_at) : ''}</Table.Cell>
							<Table.Cell class="text-right">
								{#if writable || deletable}
									<span class="inline-flex items-center opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
										{#if writable}<Button variant="ghost" size="sm" onclick={() => edit(alias)}><ArrowLeftRight /> Switch</Button>{/if}
										{#if deletable}<Button variant="ghost" size="icon-sm" aria-label="Delete {alias.name}" onclick={() => remove(alias)}><Trash2 /></Button>{/if}
									</span>
								{/if}
							</Table.Cell>
						</Table.Row>
					{:else}
						<Table.Row class="hover:bg-transparent"><Table.Cell colspan={5} class="py-10 text-center text-sm text-muted-foreground">No alias matches this filter</Table.Cell></Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		</div>
	{:else if !error}
		<div class="table-frame grid gap-px">{#each Array(6) as _, i (i)}<Skeleton class="h-10 rounded-none" />{/each}</div>
	{/if}
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>{editing ? `Switch ${editing.name}` : 'New alias'}</Dialog.Title>
			<Dialog.Description>The alias resolves to the selected collection as soon as you save.</Dialog.Description>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={save}>
			<div class="grid gap-2">
				<Label for="alias-name">Alias</Label>
				<Input id="alias-name" bind:value={name} disabled={!!editing} required pattern={"[^\\/]+"} placeholder="products" />
			</div>
			<div class="grid gap-2">
				<Label>Collection</Label>
				<Select.Root type="single" bind:value={target}>
					<Select.Trigger class="w-full">{target || 'Choose a collection'}</Select.Trigger>
					<Select.Content>
						{#each [...collections].sort((a, b) => b.created_at - a.created_at) as c (c.name)}
							<Select.Item value={c.name} label={c.name}>
								<span class="flex-1 truncate">{c.name}</span>
								<span class="text-xs text-muted-foreground tabular-nums">{count(c.num_documents)}</span>
							</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !name || !target}>Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
