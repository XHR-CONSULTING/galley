<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Upload from '@lucide/svelte/icons/upload';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { ts, errorMessage } from './api.js';
	import { bytes, count } from './format.js';

	let {
		open = $bindable(false),
		cluster,
		collection,
		ondone
	}: { open?: boolean; cluster: string; collection: string; ondone: () => void } = $props();

	const actions = [
		{ id: 'upsert', hint: 'Create, or replace the whole document' },
		{ id: 'create', hint: 'Fail if the id exists' },
		{ id: 'update', hint: 'Partial update, fail if missing' },
		{ id: 'emplace', hint: 'Partial update, or create' }
	];

	let text = $state('');
	let fileName = $state('');
	let action = $state('upsert');
	let running = $state(false);
	let report = $state<{ ok: number; failed: { error: string; document?: string }[] } | null>(null);

	const lines = $derived(toJsonl(text));

	$effect(() => {
		if (open) {
			text = '';
			fileName = '';
			report = null;
		}
	});

	function toJsonl(input: string): string[] {
		const trimmed = input.trim();
		if (!trimmed) return [];
		if (trimmed.startsWith('[')) {
			try {
				return (JSON.parse(trimmed) as unknown[]).map((d) => JSON.stringify(d));
			} catch {
				return [];
			}
		}
		return trimmed.split('\n').filter((l) => l.trim());
	}

	async function pick(event: Event) {
		const file = (event.currentTarget as HTMLInputElement).files?.[0];
		if (!file) return;
		fileName = `${file.name} · ${bytes(file.size)}`;
		text = await file.text();
	}

	async function run() {
		running = true;
		report = null;
		try {
			const body = lines.join('\n');
			const raw = await ts<unknown>(cluster, `/collections/${encodeURIComponent(collection)}/documents/import?action=${action}`, {
				method: 'POST',
				headers: { 'Content-Type': 'text/plain' },
				body
			});
			const results = (typeof raw === 'string' ? raw.split('\n').filter(Boolean).map((l) => JSON.parse(l)) : [raw]) as {
				success: boolean;
				error?: string;
				document?: string;
			}[];
			const failed = results.filter((r) => !r.success).map((r) => ({ error: r.error ?? 'unknown error', document: r.document }));
			report = { ok: results.length - failed.length, failed };
			if (failed.length === 0) toast.success(`${count(report.ok)} documents imported`);
			ondone();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			running = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[90vh] overflow-auto sm:max-w-2xl">
		<Dialog.Header>
			<Dialog.Title>Import into {collection}</Dialog.Title>
			<Dialog.Description>JSONL (one document per line) or a JSON array. Up to 64 MB per import.</Dialog.Description>
		</Dialog.Header>
		<div class="grid gap-4">
			<label class="flex cursor-pointer items-center gap-3 rounded-lg border border-dashed p-4 hover:bg-muted/50">
				<Upload class="size-5 text-muted-foreground" />
				<span class="text-sm">{fileName || 'Choose a .jsonl or .json file, or paste below'}</span>
				<input type="file" accept=".jsonl,.ndjson,.json,.txt" class="sr-only" onchange={pick} />
			</label>
			<Textarea bind:value={text} rows={6} class="max-h-48 font-mono text-xs" placeholder={'{"id": "1", "name": "…"}\n{"id": "2", "name": "…"}'} />
			<div class="grid gap-2">
				<Label>Action</Label>
				<RadioGroup.Root bind:value={action} class="grid grid-cols-2 gap-2">
					{#each actions as a (a.id)}
						<label class="flex cursor-pointer items-start gap-2 rounded-md border p-2 has-data-[state=checked]:border-primary has-data-[state=checked]:bg-primary/5">
							<RadioGroup.Item value={a.id} class="mt-0.5" />
							<span class="grid"><span class="font-mono text-xs font-medium">{a.id}</span><span class="text-xs text-muted-foreground">{a.hint}</span></span>
						</label>
					{/each}
				</RadioGroup.Root>
			</div>
			{#if report}
				<div class="grid gap-2 rounded-lg border p-3 text-sm">
					<p>
						<span class="font-medium text-success">{count(report.ok)} imported</span>
						{#if report.failed.length}· <span class="font-medium text-destructive">{count(report.failed.length)} failed</span>{/if}
					</p>
					{#each report.failed.slice(0, 20) as f, i (i)}
						<div class="rounded bg-destructive/5 p-2 text-xs">
							<p class="text-destructive">{f.error}</p>
							{#if f.document}<p class="truncate font-mono text-muted-foreground">{f.document}</p>{/if}
						</div>
					{/each}
				</div>
			{/if}
		</div>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (open = false)}>Close</Button>
			<Button disabled={running || lines.length === 0} onclick={run}>
				{running ? 'Importing…' : `Import ${count(lines.length)} documents`}
			</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
