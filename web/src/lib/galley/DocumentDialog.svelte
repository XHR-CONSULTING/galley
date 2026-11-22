<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { ts, errorMessage, type Collection } from './api.js';
	import { confirmDelete } from './confirm.svelte.js';
	import { clusters } from './clusters.svelte.js';
	import JsonEditor from './JsonEditor.svelte';
	import JsonView from './JsonView.svelte';

	let {
		open = $bindable(false),
		cluster,
		collection,
		document,
		startEditing = false,
		onchange
	}: {
		open?: boolean;
		cluster: string;
		collection: Collection;
		document: Record<string, unknown> | null;
		startEditing?: boolean;
		onchange: () => void;
	} = $props();

	let editing = $state(false);
	let text = $state('');
	let saving = $state(false);

	const isNew = $derived(document === null);
	// Each button needs the action of the request it sends.
	const canSave = $derived(clusters.isWritable(cluster, isNew ? 'documents:create' : 'documents:upsert'));
	const canDelete = $derived(!isNew && clusters.isWritable(cluster, 'documents:delete'));
	const parsed = $derived.by((): { doc?: Record<string, unknown>; error?: string } => {
		try {
			const doc = JSON.parse(text);
			return doc && typeof doc === 'object' && !Array.isArray(doc) ? { doc } : { error: 'A document is a JSON object' };
		} catch (e) {
			return { error: errorMessage(e) };
		}
	});

	$effect(() => {
		if (!open) return;
		editing = document === null || startEditing;
		text = JSON.stringify(document ?? blank(), null, 2);
	});

	function blank(): Record<string, unknown> {
		const examples: Record<string, unknown> = { string: '', 'string[]': [], int32: 0, int64: 0, float: 0, bool: false };
		return Object.fromEntries(
			collection.fields
				.filter((f) => !f.name.includes('.*') && !f.optional && f.type in examples)
				.map((f) => [f.name, examples[f.type]])
		);
	}

	async function save() {
		if (!parsed.doc) return;
		saving = true;
		try {
			const action = isNew ? 'create' : 'upsert';
			const saved = await ts<{ id: string }>(cluster, `/collections/${encodeURIComponent(collection.name)}/documents?action=${action}`, {
				method: 'POST',
				body: JSON.stringify(parsed.doc)
			});
			toast.success(`Document ${saved.id} ${isNew ? 'created' : 'saved'}`);
			open = false;
			onchange();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove() {
		const id = String(document?.id ?? '');
		if (!(await confirmDelete(cluster, `/collections/${encodeURIComponent(collection.name)}/documents/${encodeURIComponent(id)}`, { title: `Delete document ${id}?`, description: `It is removed from ${collection.name}.` }, `Document ${id} deleted`))) return;
		open = false;
		onchange();
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[90vh] sm:max-w-2xl">
		<Dialog.Header>
			<Dialog.Title>{#if isNew}New document{:else}Document <span class="font-mono text-sm text-muted-foreground">{document?.id}</span>{/if}</Dialog.Title>
			{#if editing && !isNew}
				<Dialog.Description>Saving replaces the whole document (upsert).</Dialog.Description>
			{:else if isNew}
				<Dialog.Description>Leave id out to let Typesense generate one.</Dialog.Description>
			{/if}
		</Dialog.Header>
		{#if editing}
			<JsonEditor bind:value={text} class="h-[55vh]" />
			{#if parsed.error}<p class="text-xs text-destructive">{parsed.error}</p>{/if}
		{:else if document}
			<JsonView value={document} class="max-h-[60vh]" />
		{/if}
		{#if canSave || canDelete}
			<Dialog.Footer class="sm:justify-between">
				<div>
					{#if canDelete}<Button variant="destructive" onclick={remove}><Trash2 /> Delete</Button>{/if}
				</div>
				<div class="flex gap-2">
					{#if canSave && editing}
						<Button variant="outline" onclick={() => (isNew ? (open = false) : (editing = false))}>Cancel</Button>
						<Button disabled={saving || !parsed.doc} onclick={save}>{isNew ? 'Create' : 'Save'}</Button>
					{:else if canSave}
						<Button variant="outline" onclick={() => (editing = true)}><Pencil /> Edit</Button>
					{/if}
				</div>
			</Dialog.Footer>
		{/if}
	</Dialog.Content>
</Dialog.Root>
