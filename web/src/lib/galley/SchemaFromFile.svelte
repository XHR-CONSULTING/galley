<script lang="ts">
	import Upload from '@lucide/svelte/icons/upload';
	import FileCheck from '@lucide/svelte/icons/file-check';
	import { errorMessage } from './api';
	import { bytes, count, plural } from './format';
	import { inferFields, nameFromFile, parseDocuments, type Doc } from './infer';

	let { ondetect }: { ondetect: (schema: Record<string, unknown>, docs: Doc[]) => void } = $props();

	const MAX = 20 * 1024 * 1024;
	let summary = $state('');
	let error = $state('');
	let dragging = $state(false);

	function read(text: string, fileName: string) {
		error = '';
		summary = '';
		try {
			const docs = parseDocuments(text, fileName);
			if (docs.length === 0) throw new Error('No document found');
			const { fields, nested } = inferFields(docs);
			if (fields.length === 0) throw new Error('The documents have no field Typesense can index');
			const schema: Record<string, unknown> = { name: nameFromFile(fileName || 'collection'), fields };
			if (nested) schema.enable_nested_fields = true;
			ondetect(schema, docs);
			summary = `${plural(docs.length, 'document')}, ${plural(fields.length, 'field')} detected${fileName ? ` in ${fileName}` : ''}. Check the types below.`;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function pick(file: File | undefined) {
		if (!file) return;
		if (file.size > MAX) {
			error = `${file.name} is ${bytes(file.size)}: up to ${bytes(MAX)} here. Create the collection from a sample, then import the file.`;
			return;
		}
		read(await file.text(), file.name);
	}

	function paste(event: ClipboardEvent) {
		const text = event.clipboardData?.getData('text') ?? '';
		if (!text.trim()) return;
		event.preventDefault();
		read(text, '');
	}
</script>

<label
	class="flex cursor-pointer items-center gap-3 rounded-lg border border-dashed p-3 text-sm transition-colors hover:bg-muted/50 {dragging ? 'border-primary bg-primary/5' : ''}"
	ondragover={(e) => { e.preventDefault(); dragging = true; }}
	ondragleave={() => (dragging = false)}
	ondrop={(e) => { e.preventDefault(); dragging = false; pick(e.dataTransfer?.files[0]); }}
	onpaste={paste}
>
	{#if summary}<FileCheck class="size-5 shrink-0 text-success" />{:else}<Upload class="size-5 shrink-0 text-muted-foreground" />{/if}
	<span class="grid">
		<span>{summary || 'Start from a file: drop or choose a JSONL, JSON or CSV file'}</span>
		{#if !summary}<span class="text-xs text-faint">The fields and their types are detected from up to {count(2000)} documents, up to {bytes(MAX)}.</span>{/if}
	</span>
	<input type="file" accept=".jsonl,.ndjson,.json,.csv,.txt" class="sr-only" onchange={(e) => pick(e.currentTarget.files?.[0])} />
</label>
{#if error}<p class="text-xs text-destructive">{error}</p>{/if}
