<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import ArrowUp from '@lucide/svelte/icons/arrow-up';
	import ArrowDown from '@lucide/svelte/icons/arrow-down';
	import FlaskConical from '@lucide/svelte/icons/flask-conical';
	import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
	import Plus from '@lucide/svelte/icons/plus';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { ts, errorMessage, type Collection, type Preset } from './api';
	import { clusters } from './clusters.svelte';
	import { cn } from '#lib/utils.js';

	let { cluster, collection, aliases }: { cluster: string; collection: Collection; aliases: string[] } = $props();

	type Params = Record<string, unknown>;

	/** Search parameters this form knows; any other key of the preset is kept as it is. */
	const KNOWN = [
		'query_by',
		'query_by_weights',
		'num_typos',
		'min_len_1typo',
		'min_len_2typo',
		'typo_tokens_threshold',
		'drop_tokens_threshold',
		'prefix',
		'infix',
		'prioritize_exact_match',
		'prioritize_token_position',
		'prioritize_num_matching_fields',
		'text_match_type',
		'sort_by',
		'facet_by',
		'max_facet_values',
		'per_page',
		'exclude_fields',
		'filter_by'
	];

	const writable = $derived(clusters.isWritable(cluster, 'presets:upsert'));
	const searchable = $derived(
		collection.fields.filter((f) => (f.type === 'string' || f.type === 'string[]') && f.index !== false && !f.name.includes('*')).map((f) => f.name)
	);

	let presets = $state<Preset[] | null>(null);
	let error = $state('');
	let presetName = $state('');
	/** Where the search parameters sit in the preset: '' for the value itself, or a key such as "params". */
	let path = $state('');
	let params = $state<Params>({});
	let saved = $state('');
	let saving = $state(false);

	const names = $derived([collection.name, ...aliases]);
	const preset = $derived(presets?.find((p) => p.name === presetName) ?? null);
	/** Presets made for this collection: they name it, or name it in their value. */
	const related = $derived(
		(presets ?? []).filter((p) => names.some((n) => p.name.includes(n) || p.value.collection === n)).map((p) => p.name)
	);
	const others = $derived((presets ?? []).map((p) => p.name).filter((n) => !related.includes(n)));
	/** Objects of the preset that hold search parameters. */
	const paths = $derived(preset ? candidatePaths(preset.value) : ['']);
	const dirty = $derived(JSON.stringify(params) !== saved);
	const native = $derived(path === '');

	function knownCount(o: unknown): number {
		return o && typeof o === 'object' && !Array.isArray(o) ? Object.keys(o).filter((k) => KNOWN.includes(k)).length : 0;
	}

	function candidatePaths(value: Params): string[] {
		const nested = Object.entries(value)
			.filter(([, v]) => knownCount(v) > 0)
			.sort(([, a], [, b]) => knownCount(b) - knownCount(a))
			.map(([k]) => k);
		return knownCount(value) >= (nested.length ? knownCount(value[nested[0]]) : 0) ? ['', ...nested] : [...nested, ''];
	}

	function paramsAt(value: Params, at: string): Params {
		const o = at ? value[at] : value;
		return o && typeof o === 'object' && !Array.isArray(o) ? structuredClone($state.snapshot(o) as Params) : {};
	}

	function choose(name: string, at?: string) {
		presetName = name;
		const p = presets?.find((x) => x.name === name);
		path = at ?? (p ? candidatePaths(p.value)[0] : '');
		params = p ? paramsAt(p.value, path) : {};
		saved = JSON.stringify(params);
	}

	async function load() {
		try {
			presets = (await ts<{ presets: Preset[] }>(cluster, '/presets')).presets.sort((a, b) => a.name.localeCompare(b.name));
			error = '';
			if (!presetName || !presets.some((p) => p.name === presetName)) {
				const first = presets.find((p) => names.some((n) => p.name.includes(n) || p.value.collection === n));
				if (first) choose(first.name);
			} else choose(presetName, path);
		} catch (e) {
			error = errorMessage(e);
		}
	}

	onMount(load);

	function createNew() {
		const base = aliases[0] ?? collection.name;
		presetName = base;
		path = '';
		params = { query_by: searchable.join(',') };
		saved = '';
	}

	// --- Fields searched: query_by with its weights, kept in the same order. ---
	type Weighted = { name: string; weight: string };
	const weighted = $derived.by((): Weighted[] => {
		const by = String(params.query_by ?? '')
			.split(',')
			.map((s) => s.trim())
			.filter(Boolean);
		const w = String(params.query_by_weights ?? '')
			.split(',')
			.map((s) => s.trim());
		return by.map((name, i) => ({ name, weight: w[i] ?? '' }));
	});

	function setWeighted(list: Weighted[]) {
		set('query_by', list.map((x) => x.name).join(','));
		set('query_by_weights', list.some((x) => x.weight) ? list.map((x) => x.weight || '1').join(',') : '');
	}

	function toggleField(name: string, on: boolean) {
		setWeighted(on ? [...weighted, { name, weight: '' }] : weighted.filter((x) => x.name !== name));
	}

	function move(i: number, by: number) {
		const list = [...weighted];
		const [x] = list.splice(i, 1);
		list.splice(i + by, 0, x);
		setWeighted(list);
	}

	function setWeight(i: number, weight: string) {
		setWeighted(weighted.map((x, j) => (j === i ? { ...x, weight: weight.replace(/\D/g, '') } : x)));
	}

	// --- Generic setters: an empty value removes the parameter, so the Typesense default applies. ---
	function set(key: string, v: unknown) {
		if (v === '' || v === undefined || v === null) delete params[key];
		else params[key] = v;
	}

	function num(key: string, raw: string) {
		set(key, raw === '' ? '' : Number(raw));
	}

	function str(key: string): string {
		return params[key] === undefined ? '' : String(params[key]);
	}

	function bool(key: string): string {
		return params[key] === undefined ? '' : String(params[key]);
	}

	function setBool(key: string, v: string) {
		set(key, v === '' ? '' : v === 'true');
	}

	async function save() {
		if (!presetName.trim()) return;
		saving = true;
		try {
			const current = preset ? structuredClone($state.snapshot(preset.value) as Params) : {};
			// params holds the whole object it was read from, unknown keys included.
			const value = path ? { ...current, [path]: $state.snapshot(params) } : $state.snapshot(params);
			await ts(cluster, `/presets/${encodeURIComponent(presetName.trim())}`, { method: 'PUT', body: JSON.stringify({ value }) });
			toast.success(`Preset ${presetName} saved`);
			await load();
			choose(presetName.trim(), path);
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	const labHref = $derived(`/c/${cluster}/search?collection=${encodeURIComponent(collection.name)}&preset=${encodeURIComponent(presetName)}`);
</script>

{#snippet triState(key: string, hint: string)}
	<div class="grid gap-1.5">
		<Label class="font-mono text-xs">{key}</Label>
		<Select.Root type="single" value={bool(key)} onValueChange={(v) => setBool(key, v)} disabled={!writable}>
			<Select.Trigger class="w-full text-xs">{bool(key) || 'default'}</Select.Trigger>
			<Select.Content>
				<Select.Item value="" label="default" class="text-xs" />
				<Select.Item value="true" label="true" class="text-xs" />
				<Select.Item value="false" label="false" class="text-xs" />
			</Select.Content>
		</Select.Root>
		<p class="text-xs text-faint">{hint}</p>
	</div>
{/snippet}

{#snippet number(key: string, placeholder: string, hint: string)}
	<div class="grid gap-1.5">
		<Label for="ss-{key}" class="font-mono text-xs">{key}</Label>
		<Input id="ss-{key}" type="number" value={str(key)} {placeholder} disabled={!writable} oninput={(e) => num(key, e.currentTarget.value)} />
		<p class="text-xs text-faint">{hint}</p>
	</div>
{/snippet}

{#snippet text(key: string, placeholder: string, hint: string)}
	<div class="grid gap-1.5">
		<Label for="ss-{key}" class="font-mono text-xs">{key}</Label>
		<Input id="ss-{key}" value={str(key)} {placeholder} disabled={!writable} oninput={(e) => set(key, e.currentTarget.value.trim())} class="font-mono text-xs" />
		<p class="text-xs text-faint">{hint}</p>
	</div>
{/snippet}

<section class="grid gap-4 rounded-lg border bg-card p-4">
	<header class="flex flex-wrap items-start justify-between gap-3">
		<div class="max-w-2xl">
			<h2 class="text-sm font-semibold">Search settings</h2>
			<p class="text-xs text-muted-foreground">
				Stored in a preset that searches name with <code class="font-mono">preset=</code>, since Typesense keeps no ranking settings on a collection. Empty means the Typesense default.
			</p>
		</div>
		<div class="flex flex-wrap items-center gap-2">
			{#if presets}
				<Select.Root type="single" value={presetName} onValueChange={(v) => choose(v)}>
					<Select.Trigger class="w-72 max-w-full" aria-label="Preset">
						<span class="truncate font-mono text-xs">{presetName || 'Choose a preset'}</span>
					</Select.Trigger>
					<Select.Content class="max-h-80">
						{#if related.length}
							<Select.Group>
								<Select.GroupHeading>For this collection</Select.GroupHeading>
								{#each related as n (n)}<Select.Item value={n} label={n} class="font-mono text-xs" />{/each}
							</Select.Group>
						{/if}
						{#if others.length}
							<Select.Group>
								<Select.GroupHeading>Other presets</Select.GroupHeading>
								{#each others as n (n)}<Select.Item value={n} label={n} class="font-mono text-xs" />{/each}
							</Select.Group>
						{/if}
					</Select.Content>
				</Select.Root>
				{#if writable}<Button variant="outline" size="sm" onclick={createNew}><Plus /> New preset</Button>{/if}
			{/if}
		</div>
	</header>

	{#if error}
		<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
	{:else if !presets}
		<Skeleton class="h-48" />
	{:else if !presetName}
		<p class="rounded-md border border-dashed p-6 text-center text-sm text-muted-foreground">
			No preset names this collection{related.length ? '' : ' yet'}. Choose one, or create one to store its search settings.
		</p>
	{:else}
		{#if !preset}
			<div class="grid max-w-sm gap-1.5">
				<Label for="ss-name">New preset name</Label>
				<Input id="ss-name" bind:value={presetName} class="font-mono text-xs" />
			</div>
		{/if}
		{#if paths.length > 1 || path}
			<div class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
				<span>Parameters read from</span>
				<span class="seg">
					{#each paths as p (p)}
						<button class={p === path ? 'is-on' : ''} onclick={() => choose(presetName, p)} aria-pressed={p === path}><code class="font-mono">{p ? `value.${p}` : 'value'}</code></button>
					{/each}
				</span>
				{#if path}<span class="text-warning">Read by your application, not applied by Typesense with preset=</span>{/if}
			</div>
		{/if}

		<div class="grid gap-6 xl:grid-cols-2">
			<div class="grid content-start gap-2">
				<h3 class="text-xs font-medium text-muted-foreground">Fields searched · <code class="font-mono">query_by</code>, <code class="font-mono">query_by_weights</code></h3>
				<p class="text-xs text-faint">Order matters: a match in an earlier field ranks higher. A weight (0 to 127) overrides the order.</p>
				<div class="table-frame">
					{#each weighted as w, i (w.name)}
						<div class="flex h-10 items-center gap-2 border-b px-3 last:border-0">
							<Checkbox checked onCheckedChange={() => toggleField(w.name, false)} disabled={!writable} aria-label="Search {w.name}" />
							<span class="flex-1 truncate font-mono text-xs">{w.name}</span>
							<Input value={w.weight} placeholder="weight" disabled={!writable} oninput={(e) => setWeight(i, e.currentTarget.value)} class="h-7 w-20 text-xs" aria-label="Weight of {w.name}" />
							<Button variant="ghost" size="icon-sm" disabled={!writable || i === 0} onclick={() => move(i, -1)} aria-label="Move up"><ArrowUp /></Button>
							<Button variant="ghost" size="icon-sm" disabled={!writable || i === weighted.length - 1} onclick={() => move(i, 1)} aria-label="Move down"><ArrowDown /></Button>
						</div>
					{/each}
					{#each searchable.filter((n) => !weighted.some((w) => w.name === n)) as n (n)}
						<label class="flex h-9 items-center gap-2 border-b px-3 text-muted-foreground last:border-0">
							<Checkbox checked={false} onCheckedChange={() => toggleField(n, true)} disabled={!writable} />
							<span class="truncate font-mono text-xs">{n}</span>
						</label>
					{/each}
				</div>
			</div>

			<div class="grid content-start gap-5">
				<div class="grid gap-3">
					<h3 class="text-xs font-medium text-muted-foreground">Typo tolerance</h3>
					<div class="grid gap-4 sm:grid-cols-2">
						{@render number('num_typos', '2', 'Typos allowed per word: 0, 1 or 2. A list per field also works in JSON.')}
						{@render number('typo_tokens_threshold', '1', 'Typos are tried only while fewer results than this are found')}
						{@render number('min_len_1typo', '4', 'Shortest word allowed 1 typo')}
						{@render number('min_len_2typo', '7', 'Shortest word allowed 2 typos')}
					</div>
				</div>
				<div class="grid gap-3">
					<h3 class="text-xs font-medium text-muted-foreground">Matching</h3>
					<div class="grid gap-4 sm:grid-cols-2">
						{@render text('prefix', 'true', 'Last word matched as a prefix (search as you type). true, false, or one per field.')}
						{@render text('infix', 'off', 'off, always or fallback, one per field. Fields need infix in the schema.')}
						{@render number('drop_tokens_threshold', '1', 'Words are dropped from the query while fewer results than this are found. 0 = never.')}
						<div class="grid gap-1.5">
							<Label class="font-mono text-xs">text_match_type</Label>
							<Select.Root type="single" value={str('text_match_type')} onValueChange={(v) => set('text_match_type', v)} disabled={!writable}>
								<Select.Trigger class="w-full font-mono text-xs">{str('text_match_type') || 'default (max_score)'}</Select.Trigger>
								<Select.Content>
									{#each ['', 'max_score', 'max_weight', 'sum_score'] as t (t)}<Select.Item value={t} label={t || 'default'} class="font-mono text-xs" />{/each}
								</Select.Content>
							</Select.Root>
							<p class="text-xs text-faint">How the scores of several fields are combined</p>
						</div>
					</div>
				</div>
			</div>
		</div>

		<div class="grid gap-3">
			<h3 class="text-xs font-medium text-muted-foreground">Ranking and results</h3>
			<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
				{@render triState('prioritize_exact_match', 'An exact match of the query ranks first. Default true.')}
				{@render triState('prioritize_token_position', 'Words found early in a field rank higher. Default false.')}
				{@render triState('prioritize_num_matching_fields', 'A match in several fields ranks higher. Default true.')}
				{@render text('sort_by', '_text_match:desc', 'Up to 3 criteria, e.g. _text_match:desc,popularity:desc.')}
				{@render text('facet_by', 'brand,category', 'Facets returned with the results')}
				{@render number('max_facet_values', '10', 'Values returned per facet')}
				{@render number('per_page', '10', 'Results per page, up to 250')}
				{@render text('filter_by', '', 'Filter applied to every search, e.g. is_draft:=0.')}
				{@render text('exclude_fields', '', 'Fields left out of the response')}
			</div>
		</div>

		{#if Object.keys(params).some((k) => !KNOWN.includes(k))}
			<p class="text-xs text-faint">
				Kept as they are: {Object.keys(params).filter((k) => !KNOWN.includes(k)).map((k) => k).join(', ')}. Edit them in Presets.
			</p>
		{/if}

		<footer class="flex flex-wrap items-center justify-end gap-2 border-t pt-4">
			{#if native && preset}
				<Button variant="ghost" href={labHref}><FlaskConical /> Test in Search Lab</Button>
			{/if}
			{#if writable}
				<Button variant="outline" disabled={!dirty || saving} onclick={() => choose(presetName, path)}><RotateCcw /> Reset</Button>
				<Button disabled={(!dirty && !!preset) || saving || !presetName.trim()} onclick={save} class={cn(saving && 'opacity-70')}>{saving ? 'Saving…' : 'Save preset'}</Button>
			{/if}
		</footer>
	{/if}
</section>
