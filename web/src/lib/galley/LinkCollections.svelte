<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { ts, errorMessage, type Collection } from './api.js';
	import { count } from './format.js';

	let {
		open = $bindable(false),
		cluster,
		kind,
		setName,
		collections,
		onsaved
	}: {
		open?: boolean;
		cluster: string;
		kind: 'synonym_sets' | 'curation_sets';
		setName: string;
		collections: Collection[];
		onsaved: () => void;
	} = $props();

	let checked = $state<Record<string, boolean>>({});
	let saving = $state(false);

	$effect(() => {
		if (open) checked = Object.fromEntries(collections.map((c) => [c.name, (c[kind] ?? []).includes(setName)]));
	});

	async function save() {
		saving = true;
		const changes = collections.filter((c) => checked[c.name] !== (c[kind] ?? []).includes(setName));
		try {
			for (const c of changes) {
				const sets = (c[kind] ?? []).filter((s) => s !== setName);
				if (checked[c.name]) sets.push(setName);
				await ts(cluster, `/collections/${encodeURIComponent(c.name)}`, { method: 'PATCH', body: JSON.stringify({ [kind]: sets }) });
			}
			toast.success(changes.length ? `Links updated on ${changes.length} collection(s)` : 'Nothing changed');
			open = false;
			onsaved();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>Collections using {setName}</Dialog.Title>
			<Dialog.Description>The set applies to every search on the checked collections.</Dialog.Description>
		</Dialog.Header>
		<div class="grid max-h-80 gap-1 overflow-auto">
			{#each collections as c (c.name)}
				<label class="flex cursor-pointer items-center gap-3 rounded-md px-2 py-1.5 hover:bg-muted">
					<Checkbox checked={checked[c.name] ?? false} onCheckedChange={(v) => (checked[c.name] = v)} />
					<span class="flex-1 truncate text-sm">{c.name}</span>
					<span class="text-xs tabular-nums text-muted-foreground">{count(c.num_documents)}</span>
				</label>
			{/each}
		</div>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (open = false)}>Cancel</Button>
			<Button disabled={saving} onclick={save}>Save</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
