<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Bookmark from '@lucide/svelte/icons/bookmark';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { ts, errorMessage, type Preset } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirmDelete } from '#lib/galley/confirm.svelte.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import ManagedNotice from '#lib/galley/ManagedNotice.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import JsonEditor from '#lib/galley/JsonEditor.svelte';
	import JsonView from '#lib/galley/JsonView.svelte';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';
	import { plural } from '#lib/galley/format.js';

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'presets:upsert'));
	const template = JSON.stringify({ query_by: 'name', sort_by: '_text_match:desc', per_page: 20 }, null, 2);

	let presets = $state<Preset[] | null>(null);
	let error = $state('');
	let open = $state(false);
	let editing = $state(false);
	let name = $state('');
	let value = $state(template);
	let saving = $state(false);
	let selectedName = $state(page.url.searchParams.get('preset') ?? '');

	const masterItems = $derived(
		(presets ?? []).map((p) => {
			const searches = multiSearch(p);
			return { name: p.name, count: searches ? searches.length : flatten(p.value).length, hint: searches ? 'multi-search' : undefined };
		})
	);
	const selected = $derived(presets?.find((p) => p.name === selectedName) ?? null);

	/** Parameters as dotted paths, so nested objects (params, multi_word…) read as rows too. */
	function flatten(value: Record<string, unknown>, prefix = ''): [string, unknown][] {
		return Object.entries(value).flatMap(([k, v]) =>
			v && typeof v === 'object' && !Array.isArray(v) ? flatten(v as Record<string, unknown>, `${prefix}${k}.`) : [[`${prefix}${k}`, v] as [string, unknown]]
		);
	}

	/** The searches of a multi-search preset, null for a single-search one. */
	function multiSearch(p: Preset): unknown[] | null {
		return Array.isArray(p.value.searches) ? p.value.searches : null;
	}

	const parseError = $derived.by(() => {
		try {
			const v = JSON.parse(value);
			return v && typeof v === 'object' ? '' : 'The value must be a JSON object';
		} catch (e) {
			return errorMessage(e);
		}
	});

	async function load() {
		try {
			presets = (await ts<{ presets: Preset[] }>(cluster, '/presets')).presets.sort((a, b) => a.name.localeCompare(b.name));
			if (!presets.some((p) => p.name === selectedName)) selectedName = presets[0]?.name ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	function edit(preset: Preset | null) {
		editing = !!preset;
		name = preset?.name ?? '';
		value = preset ? JSON.stringify(preset.value, null, 2) : template;
		open = true;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (!editing && presets?.some((p) => p.name === name)) return toast.error(`A preset named ${name} already exists`);
		saving = true;
		try {
			await ts(cluster, `/presets/${encodeURIComponent(name)}`, { method: 'PUT', body: JSON.stringify({ value: JSON.parse(value) }) });
			toast.success(`Preset ${name} saved`);
			selectedName = name;
			open = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove(preset: Preset) {
		if (!(await confirmDelete(cluster, `/presets/${encodeURIComponent(preset.name)}`, {
			title: `Delete preset ${preset.name}?`,
			description: 'Searches using preset=' + preset.name + ' will lose these parameters.',
			typeToConfirm: preset.name
		}, `Preset ${preset.name} deleted`))) return;
		await load();
	}
</script>

<div class="page">
	<PageHeader title="Presets" description="Named search parameters, applied with preset=<name>. Parameters sent with the search override them.">
		{#snippet actions()}
			{#if writable}<Button onclick={() => edit(null)}><Plus /> New preset</Button>{/if}
		{/snippet}
	</PageHeader>

	<ManagedNotice {cluster} resource="presets" />

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if presets && presets.length === 0}
		<EmptyState icon={Bookmark} title="No preset" description="Store search parameters server side so that clients only send the query" />
	{:else if presets}
		<MasterDetail items={masterItems} bind:selected={selectedName} label="Presets" param="preset">
			{#snippet detail()}
				{#if selected}
					{@const searches = multiSearch(selected)}
					<DetailHeader title={selected.name}>
						{#snippet meta()}
							{#if searches}
								<span>multi-search · {plural(searches.length, 'search', 'searches')}</span>
							{:else}
								<span class="tabular-nums">{plural(flatten(selected.value).length, 'parameter')}</span>
							{/if}
							<span class="text-faint">·</span>
							<span>used with <code class="font-mono text-xs text-foreground">preset={selected.name}</code></span>
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete preset" title="Delete preset" onclick={() => remove(selected)}><Trash2 /></Button>
								<Button variant="outline" onclick={() => edit(selected)}><Pencil /> Edit</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					{#if !searches}
						<div class="table-frame">
							<Table.Root>
								<Table.Header>
									<Table.Row>
										<Table.Head class="w-[40%]">Parameter</Table.Head>
										<Table.Head>Value</Table.Head>
									</Table.Row>
								</Table.Header>
								<Table.Body>
									{#each flatten(selected.value) as [key, v] (key)}
										<Table.Row>
											<Table.Cell class="align-top font-mono text-xs break-all whitespace-normal text-muted-foreground">{key}</Table.Cell>
											<Table.Cell class="font-mono text-xs break-all whitespace-normal">{typeof v === 'string' ? v : JSON.stringify(v)}</Table.Cell>
										</Table.Row>
									{:else}
										<Table.Row class="hover:bg-transparent"><Table.Cell colspan={2} class="py-10 text-center text-sm text-muted-foreground">No parameter</Table.Cell></Table.Row>
									{/each}
								</Table.Body>
							</Table.Root>
						</div>
					{/if}
					<div class="grid gap-2">
						<h3 class="text-xs font-medium text-muted-foreground">Value as stored</h3>
						<JsonView value={selected.value} class="max-h-[32rem] text-xs" />
					</div>
				{/if}
			{/snippet}
		</MasterDetail>
	{:else if !error}
		<div class="grid gap-6 lg:grid-cols-[17rem_1fr]"><Skeleton class="h-72" /><Skeleton class="h-72" /></div>
	{/if}
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-2xl">
		<Dialog.Header>
			<Dialog.Title>{editing ? `Edit ${name}` : 'New preset'}</Dialog.Title>
			<Dialog.Description>Any search parameter, or {'{"searches": [...]}'} for a multi-search preset.</Dialog.Description>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={save}>
			<div class="grid gap-2">
				<Label for="preset-name">Name</Label>
				<Input id="preset-name" bind:value={name} disabled={editing} required pattern={"[^\\/]+"} />
			</div>
			<div class="grid gap-2">
				<Label>Value</Label>
				<JsonEditor bind:value class="h-72" />
				{#if parseError}<p class="text-xs text-destructive">{parseError}</p>{/if}
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !name || !!parseError}>Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
