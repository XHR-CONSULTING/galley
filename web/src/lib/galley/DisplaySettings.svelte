<script lang="ts">
	import SearchIcon from '@lucide/svelte/icons/search';
	import ImageOff from '@lucide/svelte/icons/image-off';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import type { Collection } from './api';
	import { display, displayKey, type DisplayPrefs } from './display.svelte';
	import { fillTemplate } from './record';

	const MAX_ATTRIBUTES = 8;

	let {
		open = $bindable(false),
		collection,
		sample
	}: { open?: boolean; collection: Collection; sample: Record<string, unknown> | null } = $props();

	let title = $state('');
	let image = $state('');
	let attributes = $state<string[]>([]);
	let filter = $state('');
	let previewFailed = $state(false);

	// Attributes come from the schema and from a real record: stored-only
	// attributes are often what people want to see.
	const names = $derived(
		[...new Set([...collection.fields.map((f) => f.name).filter((n) => !n.includes('*')), ...Object.keys(sample ?? {})])]
			.filter((n) => n !== 'id')
			.sort()
	);
	const titleOptions = $derived(names.filter((n) => typeof sample?.[n] === 'string' || collection.fields.some((f) => f.name === n && f.type === 'string')));
	const shownNames = $derived(names.filter((n) => n.toLowerCase().includes(filter.trim().toLowerCase())));
	const preview = $derived(sample ? fillTemplate(image, sample) : '');

	$effect(() => {
		if (!open) return;
		const prefs = display.get(collection);
		title = prefs.title;
		image = prefs.image;
		attributes = [...prefs.attributes];
		filter = '';
	});

	$effect(() => {
		void preview;
		previewFailed = false;
	});

	function toggle(name: string, checked: boolean) {
		attributes = checked ? [...attributes, name].slice(0, MAX_ATTRIBUTES) : attributes.filter((a) => a !== name);
	}

	function save() {
		const prefs: Partial<DisplayPrefs> = { title, image: image.trim(), attributes };
		display.set(collection, prefs);
		open = false;
	}

	function reset() {
		display.reset(collection);
		open = false;
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-xl">
		<Dialog.Header>
			<Dialog.Title>Display preferences</Dialog.Title>
			<Dialog.Description>
				How records of <span class="font-mono">{displayKey(collection.name)}*</span> look in this browser. They follow the collection across rebuilds and languages.
			</Dialog.Description>
		</Dialog.Header>

		<div class="grid gap-5">
			<div class="grid gap-2">
				<Label>Title attribute</Label>
				<Select.Root type="single" bind:value={title}>
					<Select.Trigger class="w-full font-mono text-xs">{title || 'Choose an attribute'}</Select.Trigger>
					<Select.Content class="max-h-72">
						<Select.Item value="id" label="id" class="font-mono text-xs" />
						{#each titleOptions as n (n)}<Select.Item value={n} label={n} class="font-mono text-xs" />{/each}
					</Select.Content>
				</Select.Root>
			</div>

			<div class="grid gap-2">
				<Label for="image-template">Image URL</Label>
				<div class="flex gap-3">
					<div class="grid flex-1 gap-1.5">
						<Input id="image-template" bind:value={image} placeholder="https://cdn.example.com/{'{'}id{'}'}.jpg or {'{'}image_url{'}'}" class="font-mono text-xs" />
						<p class="text-xs text-muted-foreground">An attribute in braces, or a URL with {'{'}attribute{'}'} placeholders. Empty: no image.</p>
					</div>
					<div class="flex aspect-video w-28 shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted">
						{#if preview && !previewFailed}
							<img src={preview} alt="Preview" class="size-full object-cover" onerror={() => (previewFailed = true)} />
						{:else}
							<ImageOff class="size-4 text-muted-foreground/60" />
						{/if}
					</div>
				</div>
			</div>

			<div class="grid gap-2">
				<div class="flex items-baseline justify-between">
					<Label>Attributes on result cards</Label>
					<span class="text-xs text-muted-foreground tabular-nums">{attributes.length} / {MAX_ATTRIBUTES}</span>
				</div>
				{#if attributes.length}
					<div class="flex flex-wrap gap-1">
						{#each attributes as a (a)}
							<button class="chip is-match font-mono" onclick={() => toggle(a, false)} title="Remove">{a} ×</button>
						{/each}
					</div>
				{/if}
				<div class="relative">
					<SearchIcon class="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
					<Input bind:value={filter} placeholder="Find an attribute" class="h-8 pl-8 text-sm" />
				</div>
				<div class="grid max-h-48 grid-cols-2 gap-x-3 overflow-y-auto rounded-md border p-2">
					{#each shownNames as n (n)}
						{@const checked = attributes.includes(n)}
						<label class="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 text-xs hover:bg-muted">
							<Checkbox {checked} disabled={!checked && attributes.length >= MAX_ATTRIBUTES} onCheckedChange={(v) => toggle(n, v === true)} />
							<span class="truncate font-mono">{n}</span>
						</label>
					{/each}
				</div>
			</div>
		</div>

		<Dialog.Footer class="sm:justify-between">
			<Button variant="ghost" onclick={reset}>Reset to defaults</Button>
			<div class="flex gap-2">
				<Button variant="outline" onclick={() => (open = false)}>Cancel</Button>
				<Button onclick={save}>Save</Button>
			</div>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
