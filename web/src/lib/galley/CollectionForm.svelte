<script lang="ts">
	import Plus from '@lucide/svelte/icons/plus';
	import X from '@lucide/svelte/icons/x';
	import ListTree from '@lucide/svelte/icons/list-tree';
	import Braces from '@lucide/svelte/icons/braces';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { errorMessage, type Field } from './api';
	import { FIELD_TYPES } from './collections';
	import JsonEditor from './JsonEditor.svelte';

	/** The schema as JSON text: the form and the JSON editor both edit it. */
	let { value = $bindable('') }: { value?: string } = $props();

	type Draft = {
		name: string;
		fields: Field[];
		default_sorting_field?: string;
		enable_nested_fields?: boolean;
		token_separators?: string[];
		symbols_to_index?: string[];
		synonym_sets?: string[];
		[option: string]: unknown;
	};

	const FLAGS = ['facet', 'sort', 'index', 'optional', 'infix'] as const;
	const NUMERIC = new Set(['int32', 'int64', 'float']);

	let mode = $state<'form' | 'json'>('form');
	let draft = $state<Draft>(parse(value) ?? { name: '', fields: [] });
	let parseError = $state('');

	function parse(text: string): Draft | null {
		try {
			const v = JSON.parse(text);
			if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
			return { ...v, name: v.name ?? '', fields: Array.isArray(v.fields) ? v.fields : [] };
		} catch {
			return null;
		}
	}

	/** Leaves out the options left empty, so the JSON only holds what was set. */
	function clean(d: Draft): Record<string, unknown> {
		const out: Record<string, unknown> = {};
		for (const [k, v] of Object.entries(d)) {
			if (v === '' || v === undefined || (Array.isArray(v) && v.length === 0 && k !== 'fields')) continue;
			if (k === 'enable_nested_fields' && v === false) continue;
			out[k] = v;
		}
		return out;
	}

	// While the form is shown, it is the source: every change is written back as JSON.
	$effect(() => {
		if (mode === 'form') value = JSON.stringify(clean(draft), null, 2);
	});

	function switchTo(next: 'form' | 'json') {
		if (next === mode) return;
		if (next === 'form') {
			const d = parse(value);
			if (!d) {
				try {
					JSON.parse(value);
					parseError = 'The schema must be a JSON object';
				} catch (e) {
					parseError = errorMessage(e);
				}
				return;
			}
			draft = d;
		}
		parseError = '';
		mode = next;
	}

	function addField() {
		draft.fields.push({ name: '', type: 'string' });
	}

	const sortable = $derived(
		draft.fields.filter((f) => f.name && !f.name.includes('*') && NUMERIC.has(f.type) && !f.optional).map((f) => f.name)
	);

	function chars(list: string[] | undefined): string {
		return (list ?? []).join('');
	}

	function list(text: string): string[] {
		return text
			.split(',')
			.map((s) => s.trim())
			.filter(Boolean);
	}
</script>

<div class="grid min-w-0 gap-3">
	<div class="flex items-center justify-between gap-2">
		<span class="seg">
			<button type="button" class={mode === 'form' ? 'is-on' : ''} onclick={() => switchTo('form')} aria-pressed={mode === 'form'}><ListTree class="size-3.5" /> Form</button>
			<button type="button" class={mode === 'json' ? 'is-on' : ''} onclick={() => switchTo('json')} aria-pressed={mode === 'json'}><Braces class="size-3.5" /> JSON</button>
		</span>
		{#if parseError}<p class="text-xs text-destructive">{parseError}</p>{/if}
	</div>

	{#if mode === 'json'}
		<JsonEditor bind:value class="h-[28rem]" />
	{:else}
		<div class="grid max-h-[60svh] min-w-0 gap-5 overflow-y-auto pr-1">
			<div class="grid gap-2">
				<Label for="schema-name">Name</Label>
				<Input id="schema-name" bind:value={draft.name} required class="font-mono" />
			</div>

			<div class="grid gap-2">
				<div class="flex items-center justify-between">
					<Label>Fields</Label>
					<span class="text-xs text-faint">A name with <code class="font-mono">.*</code> is a pattern, e.g. <code class="font-mono">.*_facet</code> with type auto</span>
				</div>
				<div class="table-frame overflow-x-auto">
					<table class="w-full text-sm">
						<thead>
							<tr class="border-b text-xs text-muted-foreground">
								<th class="h-8 px-2 text-left font-medium">name</th>
								<th class="h-8 w-36 px-2 text-left font-medium">type</th>
								{#each FLAGS as flag (flag)}<th class="h-8 w-14 px-1 text-center font-mono font-medium">{flag}</th>{/each}
								<th class="h-8 w-20 px-2 text-left font-medium">locale</th>
								<th class="h-8 w-8"></th>
							</tr>
						</thead>
						<tbody>
							{#each draft.fields as f, i (i)}
								<tr class="border-b last:border-0">
									<td class="px-1.5 py-1"><Input bind:value={f.name} placeholder="field" class="h-8 font-mono text-xs" aria-label="Field name" /></td>
									<td class="px-1.5 py-1">
										<Select.Root type="single" bind:value={f.type}>
											<Select.Trigger size="sm" class="h-8 w-full font-mono text-xs">{f.type}</Select.Trigger>
											<Select.Content>
												{#each FIELD_TYPES as t (t)}<Select.Item value={t} label={t} class="font-mono text-xs" />{/each}
											</Select.Content>
										</Select.Root>
									</td>
									{#each FLAGS as flag (flag)}
										<td class="px-1 py-1 text-center">
											<Checkbox
												checked={flag === 'index' ? f.index !== false : !!f[flag]}
												onCheckedChange={(v) => (f[flag] = v)}
												aria-label="{flag} {f.name}"
											/>
										</td>
									{/each}
									<td class="px-1.5 py-1"><Input bind:value={f.locale} placeholder="—" class="h-8 text-xs" aria-label="Locale" /></td>
									<td class="px-1 py-1">
										<Button type="button" variant="ghost" size="icon-sm" aria-label="Remove {f.name}" onclick={() => draft.fields.splice(i, 1)}><X /></Button>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<Button type="button" variant="outline" size="sm" class="justify-self-start" onclick={addField}><Plus /> Add field</Button>
			</div>

			<div class="grid gap-4 sm:grid-cols-2">
				<div class="grid gap-2">
					<Label>default_sorting_field <span class="font-normal text-muted-foreground">· optional</span></Label>
					<Select.Root type="single" value={draft.default_sorting_field ?? ''} onValueChange={(v) => (draft.default_sorting_field = v)}>
						<Select.Trigger class="w-full font-mono text-xs">{draft.default_sorting_field || 'none'}</Select.Trigger>
						<Select.Content>
							<Select.Item value="" label="none" class="text-xs" />
							{#each sortable as n (n)}<Select.Item value={n} label={n} class="font-mono text-xs" />{/each}
						</Select.Content>
					</Select.Root>
					<p class="text-xs text-faint">Tie-breaker when relevance is equal. A required numeric field.</p>
				</div>
				<div class="grid gap-2">
					<Label for="schema-synonyms">synonym_sets <span class="font-normal text-muted-foreground">· optional</span></Label>
					<Input id="schema-synonyms" value={(draft.synonym_sets ?? []).join(', ')} onchange={(e) => (draft.synonym_sets = list(e.currentTarget.value))} placeholder="products-synonyms" class="font-mono text-xs" />
					<p class="text-xs text-faint">Comma separated. Can be linked later from Synonyms.</p>
				</div>
				<div class="grid gap-2">
					<Label for="schema-separators">token_separators</Label>
					<Input id="schema-separators" value={chars(draft.token_separators)} oninput={(e) => (draft.token_separators = [...new Set(e.currentTarget.value)])} placeholder="-/'" class="font-mono" />
					<p class="text-xs text-faint">Characters that split words, e.g. <code class="font-mono">-</code> so that "t-shirt" matches "shirt". Cannot change later.</p>
				</div>
				<div class="grid gap-2">
					<Label for="schema-symbols">symbols_to_index</Label>
					<Input id="schema-symbols" value={chars(draft.symbols_to_index)} oninput={(e) => (draft.symbols_to_index = [...new Set(e.currentTarget.value)])} placeholder="+#" class="font-mono" />
					<p class="text-xs text-faint">Characters kept as searchable, e.g. <code class="font-mono">+</code> for "c++". Cannot change later.</p>
				</div>
			</div>

			<label class="flex items-center justify-between gap-4 rounded-md border px-3 py-2.5">
				<span class="grid">
					<span class="font-mono text-xs">enable_nested_fields</span>
					<span class="text-xs text-faint">Index fields inside objects, as in <code class="font-mono">author.name</code>.</span>
				</span>
				<Switch checked={!!draft.enable_nested_fields} onCheckedChange={(v) => (draft.enable_nested_fields = v)} />
			</label>
			<p class="text-xs text-faint">Other options (metadata, embeddings, stemming…) are kept as they are: edit them in JSON</p>
		</div>
	{/if}
</div>
