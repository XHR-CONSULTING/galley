<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Check from '@lucide/svelte/icons/check';
	import Minus from '@lucide/svelte/icons/minus';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { ts, errorMessage, type Collection, type Field } from './api.js';
	import { FIELD_TYPES, cleanField } from './collections.js';
	import { confirm } from './confirm.svelte.js';
	import { count } from './format.js';

	let {
		cluster,
		collection,
		writable,
		onchange
	}: { cluster: string; collection: Collection; writable: boolean; onchange: () => void } = $props();

	const types = FIELD_TYPES;
	const flags = ['facet', 'sort', 'index', 'optional', 'infix'] as const;
	const NUMERIC = new Set(['int32', 'int64', 'float', 'int32[]', 'int64[]', 'float[]']);

	let open = $state(false);
	let saving = $state(false);
	/** Field being changed, null when adding one. */
	let editing = $state<Field | null>(null);
	let field = $state({ name: '', type: 'string', facet: false, sort: false, index: true, optional: true, infix: false, locale: '' });

	const base = $derived(`/collections/${encodeURIComponent(collection.name)}`);

	function openAdd() {
		editing = null;
		field = { name: '', type: 'string', facet: false, sort: false, index: true, optional: true, infix: false, locale: '' };
		open = true;
	}

	function openEdit(f: Field) {
		editing = f;
		field = {
			name: f.name,
			type: f.type,
			facet: !!f.facet,
			sort: f.sort ?? NUMERIC.has(f.type),
			index: f.index !== false,
			optional: !!f.optional,
			infix: !!f.infix,
			locale: f.locale ?? ''
		};
		open = true;
	}

	async function patch(fields: Record<string, unknown>[]) {
		await ts(cluster, base, { method: 'PATCH', body: JSON.stringify({ fields }) });
	}

	async function add(event: SubmitEvent) {
		event.preventDefault();
		saving = true;
		try {
			const { locale, ...rest } = field;
			const next = locale.trim() ? { ...rest, locale: locale.trim() } : rest;
			if (editing) {
				// Typesense changes a field by dropping it and adding it again in the same update; the stored values stay.
				const { name: _n, type: _t, facet: _f, sort: _s, index: _i, optional: _o, infix: _x, locale: _l, ...extra } = cleanField(editing);
				await patch([{ name: editing.name, drop: true }, { ...extra, ...next }]);
				toast.success(`Field ${field.name} updated`);
			} else {
				await patch([next]);
				toast.success(`Field ${field.name} added`);
			}
			open = false;
			onchange();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function drop(name: string) {
		const ok = await confirm({
			title: `Drop field ${name}?`,
			description: `Its index is removed from ${count(collection.num_documents)} documents. Searches, filters or sorts using it will fail. The values stay in the stored documents.`,
			confirmLabel: 'Drop field',
			destructive: true,
			typeToConfirm: name
		});
		if (!ok) return;
		try {
			await patch([{ name, drop: true }]);
			toast.success(`Field ${name} dropped`);
			onchange();
		} catch (e) {
			toast.error(errorMessage(e));
		}
	}
</script>

<div class="grid gap-3">
	<div class="flex items-center justify-between gap-2">
		<p class="text-sm text-muted-foreground">
			{collection.fields.length} fields{#if collection.default_sorting_field} · default sort <span class="font-mono text-xs text-foreground">{collection.default_sorting_field}</span>{/if}
		</p>
		{#if writable}<Button size="sm" variant="outline" onclick={openAdd}><Plus /> Add field</Button>{/if}
	</div>
	<div class="table-frame">
		<Table.Root>
			<Table.Header>
				<Table.Row class="hover:bg-transparent">
					<Table.Head>Field</Table.Head>
					<Table.Head>Type</Table.Head>
					{#each flags as flag (flag)}<Table.Head class="w-20 text-center font-mono">{flag}</Table.Head>{/each}
					{#if writable}<Table.Head class="w-20"><span class="sr-only">Actions</span></Table.Head>{/if}
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each collection.fields as f (f.name)}
					<Table.Row class="group">
						<Table.Cell class="font-mono text-xs">
							{f.name}
							{#if f.name === collection.default_sorting_field}<Badge variant="default" class="ml-1.5 font-sans">default sort</Badge>{/if}
						</Table.Cell>
						<Table.Cell>
							<span class="font-mono text-xs text-muted-foreground">{f.type}</span>
							{#if f.locale}<span class="ml-1.5 text-xs text-faint">{f.locale}</span>{/if}
						</Table.Cell>
						{#each [f.facet, f.sort, f.index !== false, f.optional, f.infix] as on, i (i)}
							<Table.Cell class="text-center">
								{#if on}<Check class="mx-auto size-3.5 text-success" />{:else}<Minus class="mx-auto size-3.5 text-faint/50" />{/if}
							</Table.Cell>
						{/each}
						{#if writable}
							<Table.Cell class="pr-2 text-right">
								<span class="inline-flex opacity-0 group-hover:opacity-100 focus-within:opacity-100">
									<Button variant="ghost" size="icon-sm" aria-label="Edit {f.name}" title="Edit" onclick={() => openEdit(f)}><Pencil /></Button>
									<Button variant="ghost" size="icon-sm" aria-label="Drop {f.name}" title="Drop" onclick={() => drop(f.name)}><Trash2 /></Button>
								</span>
							</Table.Cell>
						{/if}
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	</div>
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>{editing ? `Edit ${editing.name}` : 'Add a field'}</Dialog.Title>
			<Dialog.Description>
				{editing
					? `The ${count(collection.num_documents)} documents are indexed again for this field. Writes wait meanwhile; searches go on.`
					: 'Existing documents are indexed for it now: this can take a while on a large collection.'}
			</Dialog.Description>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={add}>
			<div class="grid grid-cols-[1fr_9rem] gap-3">
				<div class="grid gap-2">
					<Label for="field-name">Name</Label>
					<Input id="field-name" bind:value={field.name} required disabled={!!editing} class="font-mono" />
				</div>
				<div class="grid gap-2">
					<Label>Type</Label>
					<Select.Root type="single" bind:value={field.type}>
						<Select.Trigger class="w-full font-mono">{field.type}</Select.Trigger>
						<Select.Content>
							{#each types as t (t)}<Select.Item value={t} label={t} class="font-mono" />{/each}
						</Select.Content>
					</Select.Root>
				</div>
			</div>
			<div class="grid grid-cols-3 gap-2">
				{#each flags as flag (flag)}
					<label class="flex cursor-pointer items-center gap-2 text-sm">
						<Checkbox bind:checked={field[flag]} />
						{flag}
					</label>
				{/each}
			</div>
			{#if !field.optional}
				<p class="text-xs text-warning">A required field fails if any existing document lacks it</p>
			{/if}
			<div class="grid gap-2">
				<Label for="field-locale">Locale <span class="font-normal text-muted-foreground">· optional</span></Label>
				<Input id="field-locale" bind:value={field.locale} placeholder="fr, de, ja…" />
			</div>
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !field.name}>{saving ? 'Saving…' : editing ? 'Save field' : 'Add field'}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
