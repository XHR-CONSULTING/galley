<script lang="ts">
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import Link2 from '@lucide/svelte/icons/link-2';
	import SearchIcon from '@lucide/svelte/icons/search';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { api, ts, errorMessage, type Alias, type Cluster, type Collection, type CreatedKey, type Role } from './api';
	import { confirm } from './confirm.svelte';
	import { envStyles } from './format';
	import { KNOWN_ACTIONS, LEVELS, RESOURCES, actionsOf, canSignIn, levelOf, type Level, type Resource } from './permissions';
	import { cn } from '#lib/utils.js';

	let {
		clusters,
		roles,
		current,
		kind = $bindable<'user' | 'app'>('user'),
		oncancel,
		oncreated
	}: {
		/** Clusters where the signed-in key may create keys. */
		clusters: Cluster[];
		roles: Role[];
		/** Cluster of the page, ticked to start with. */
		current: string;
		kind?: 'user' | 'app';
		oncancel: () => void;
		oncreated: (key: CreatedKey) => void;
	} = $props();

	let mode = $state<'simple' | 'advanced'>('simple');
	let name = $state('');
	// svelte-ignore state_referenced_locally
	let included = $state<Record<string, boolean>>(Object.fromEntries(clusters.map((c) => [c.id, c.id === current || clusters.length === 1])));
	let perCluster = $state<Record<string, string>>({});
	let saving = $state(false);

	// Advanced mode: one action set, applied to every ticked cluster.
	let actions = $state<Set<string>>(new Set());
	let openResources = $state<Record<string, boolean>>({});
	let extra = $state('');

	// Collections the key works on.
	let scope = $state<'all' | 'some'>('all');
	let picked = $state<Set<string>>(new Set());
	let pattern = $state('');
	let names = $state<{ aliases: Alias[]; collections: string[] } | null>(null);
	let namesError = $state('');
	let needle = $state('');

	// Expiry.
	let expiry = $state<'never' | '30' | '90' | '365' | 'date'>('never');
	let expiryDate = $state('');

	const kindRoles = $derived(roles.filter((r) => r.for === kind));
	const chosen = $derived(clusters.filter((c) => included[c.id]));
	const extraActions = $derived(extra.split(',').map((a) => a.trim()).filter(Boolean));
	const advancedActions = $derived([...new Set([...actions, ...extraActions])]);
	const everything = $derived(actions.has('*'));

	function roleActions(id: string | undefined): string[] {
		return roles.find((r) => r.id === id)?.actions ?? [];
	}

	function actionsFor(clusterId: string): string[] {
		return mode === 'advanced' ? advancedActions : roleActions(perCluster[clusterId]);
	}

	const collections = $derived(
		scope === 'all' ? ['*'] : [...picked, ...pattern.split(',').map((p) => p.trim()).filter(Boolean)]
	);

	const expiresAt = $derived.by(() => {
		if (expiry === 'never') return 0;
		if (expiry === 'date') return expiryDate ? Math.floor(new Date(`${expiryDate}T23:59:59`).getTime() / 1000) : 0;
		return Math.floor(Date.now() / 1000) + Number(expiry) * 86400;
	});

	const warnings = $derived.by(() => {
		const out: string[] = [];
		const sample = chosen[0] ? actionsFor(chosen[0].id) : [];
		if (kind === 'user' && sample.length && !canSignIn(sample)) out.push('Without collections:list (Collections: Read), this person cannot sign in to Galley');
		if (mode === 'advanced') {
			const set = new Set(advancedActions);
			for (const r of RESOURCES) {
				const l = levelOf(r, set);
				if (r.danger && (l === 'write' || l === 'all')) out.push(`${r.label}: ${r.danger.toLowerCase()}`);
			}
			const unknown = extraActions.filter((a) => !KNOWN_ACTIONS.has(a));
			if (unknown.length) out.push(`Not in the Typesense action list, check the spelling: ${unknown.join(', ')}`);
		}
		if (scope === 'some' && collections.length === 0) out.push('Pick at least one collection, or choose all collections');
		return out;
	});

	const ready = $derived(
		!!name.trim() &&
			chosen.length > 0 &&
			chosen.every((c) => actionsFor(c.id).length > 0) &&
			collections.length > 0 &&
			!(expiry === 'date' && !expiryDate)
	);

	onMount(loadNames);

	/** Collections and aliases of the first ticked cluster, to pick from. */
	async function loadNames() {
		const c = chosen[0] ?? clusters[0];
		if (!c) return;
		try {
			const [cols, al] = await Promise.all([
				ts<Collection[]>(c.id, '/collections?exclude_fields=fields'),
				ts<{ aliases: Alias[] }>(c.id, '/aliases')
			]);
			names = { aliases: al.aliases.sort((a, b) => a.name.localeCompare(b.name)), collections: cols.map((x) => x.name).sort() };
		} catch (e) {
			namesError = errorMessage(e);
		}
	}

	function setKind(k: string) {
		kind = k as 'user' | 'app';
		perCluster = {};
		actions = new Set();
	}

	function startFrom(roleId: string) {
		actions = new Set(roleActions(roleId));
		extra = '';
	}

	function setLevel(r: Resource, level: Level) {
		const next = new Set(actions);
		next.delete('*');
		for (const a of [...r.read, ...r.write, ...r.all]) next.delete(a);
		for (const a of actionsOf(r, level)) next.add(a);
		actions = next;
	}

	function toggleAction(a: string, on: boolean) {
		const next = new Set(actions);
		if (on) next.add(a);
		else next.delete(a);
		actions = next;
	}

	function toggleEverything(on: boolean) {
		actions = on ? new Set(['*']) : new Set();
	}

	function togglePicked(n: string, on: boolean) {
		const next = new Set(picked);
		if (on) next.add(n);
		else next.delete(n);
		picked = next;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		const admin = chosen.filter((c) => actionsFor(c.id).includes('*'));
		if (admin.length) {
			const ok = await confirm({
				title: 'Create an admin key?',
				description: `This key can do anything on ${admin.map((c) => c.name).join(', ')}, including deleting every collection and creating other keys.`,
				confirmLabel: 'Create admin key',
				destructive: true
			});
			if (!ok) return;
		}
		saving = true;
		try {
			const body = {
				kind,
				name,
				collections,
				expires_at: expiresAt,
				clusters: chosen.map((c) => (mode === 'simple' ? { id: c.id, role: perCluster[c.id] } : { id: c.id, actions: advancedActions }))
			};
			oncreated(await api<CreatedKey>('/api/access/keys', { method: 'POST', body: JSON.stringify(body) }));
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	const shownNames = $derived.by(() => {
		const n = needle.trim().toLowerCase();
		const match = (s: string) => !n || s.toLowerCase().includes(n);
		return {
			aliases: (names?.aliases ?? []).filter((a) => match(a.name) || match(a.collection_name)),
			collections: (names?.collections ?? []).filter(match)
		};
	});
</script>

<form class="grid gap-5" onsubmit={submit}>
	<RadioGroup.Root value={kind} onValueChange={setKind} class="grid grid-cols-2 gap-2">
		{#each [{ id: 'user', label: 'Person', hint: 'Signs in to Galley' }, { id: 'app', label: 'Application', hint: 'Front end, indexer, job' }] as k (k.id)}
			<label class="flex cursor-pointer items-start gap-3 rounded-md border p-2.5 transition-colors hover:bg-hover/40 has-data-[state=checked]:border-primary/60 has-data-[state=checked]:bg-primary-soft/50">
				<RadioGroup.Item value={k.id} class="mt-0.5" />
				<span class="grid gap-0.5">
					<span class="text-sm font-medium">{k.label}</span>
					<span class="text-xs text-muted-foreground">{k.hint}</span>
				</span>
			</label>
		{/each}
	</RadioGroup.Root>

	<div class="grid gap-2">
		<Label for="key-name">{kind === 'user' ? 'Email' : 'Application name'}</Label>
		<Input id="key-name" type={kind === 'user' ? 'email' : 'text'} bind:value={name} placeholder={kind === 'user' ? 'alice@example.com' : 'front-search'} required />
	</div>

	<div class="grid gap-2">
		<div class="flex items-center justify-between gap-2">
			<Label>Permissions</Label>
			<span class="seg">
				<button type="button" class={mode === 'simple' ? 'is-on' : ''} aria-pressed={mode === 'simple'} onclick={() => (mode = 'simple')}>Role</button>
				<button type="button" class={mode === 'advanced' ? 'is-on' : ''} aria-pressed={mode === 'advanced'} onclick={() => (mode = 'advanced')}>Advanced</button>
			</span>
		</div>

		<div class="table-frame">
			{#each clusters as c (c.id)}
				<div class="flex min-h-11 items-center gap-3 border-b px-3 py-1.5 last:border-0">
					<label class="flex flex-1 cursor-pointer items-center gap-2.5 text-sm">
						<Checkbox bind:checked={included[c.id]} />
						<span class={cn('size-2 rounded-full', envStyles[c.env].dot)}></span>
						{c.name}
					</label>
					{#if included[c.id] && mode === 'simple'}
						<Select.Root type="single" bind:value={perCluster[c.id]}>
							<Select.Trigger class="w-44">{kindRoles.find((r) => r.id === perCluster[c.id])?.label ?? 'Choose a role'}</Select.Trigger>
							<Select.Content>
								{#each kindRoles as r (r.id)}
									<Select.Item value={r.id} label={r.label}>
										<span class="grid">
											<span>{r.label}</span>
											<span class="text-xs text-muted-foreground">{r.hint}</span>
										</span>
									</Select.Item>
								{/each}
							</Select.Content>
						</Select.Root>
					{:else if !included[c.id]}
						<span class="text-xs text-faint">Key not created here</span>
					{/if}
				</div>
			{/each}
		</div>
		{#if mode === 'advanced' && chosen.length > 1}
			<p class="text-xs text-muted-foreground">The same permissions apply to the {chosen.length} clusters ticked</p>
		{/if}
	</div>

	{#if mode === 'advanced'}
		<div class="grid gap-3">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<Select.Root type="single" value="" onValueChange={startFrom}>
					<Select.Trigger size="sm" class="w-52 text-xs">Start from a role…</Select.Trigger>
					<Select.Content>
						{#each kindRoles as r (r.id)}<Select.Item value={r.id} label={r.label} />{/each}
					</Select.Content>
				</Select.Root>
				<label class="flex items-center gap-2 text-sm">
					<Switch checked={everything} onCheckedChange={toggleEverything} />
					Every action <code class="font-mono text-xs text-muted-foreground">*</code>
				</label>
			</div>

			<div class={cn('table-frame', everything && 'pointer-events-none opacity-50')}>
				{#each RESOURCES as r (r.id)}
					{@const level = levelOf(r, actions)}
					{@const expanded = openResources[r.id]}
					<div class="border-b last:border-0">
						<div class="flex min-h-12 items-center gap-3 px-3 py-1.5">
							<button type="button" class="flex min-w-0 flex-1 items-center gap-2 text-left" onclick={() => (openResources[r.id] = !expanded)} aria-expanded={!!expanded}>
								<ChevronRight class={cn('size-4 shrink-0 text-faint transition-transform', expanded && 'rotate-90')} />
								<span class="grid min-w-0">
									<span class="text-sm font-medium">{r.label}</span>
									<span class="truncate text-xs text-muted-foreground">{r.hint}</span>
								</span>
							</button>
							<span class="seg shrink-0">
								{#each LEVELS.filter((l) => l.id !== 'write' || r.write.length) as l (l.id)}
									<button type="button" class={level === l.id ? 'is-on' : ''} aria-pressed={level === l.id} onclick={() => setLevel(r, l.id)}>{l.label}</button>
								{/each}
								{#if level === 'custom'}<span class="px-2 text-xs text-warning">Custom</span>{/if}
							</span>
						</div>
						{#if expanded}
							<div class="grid gap-1 border-t bg-muted/40 px-9 py-2 sm:grid-cols-2">
								{#each [...r.read, ...r.write, ...r.all] as a (a)}
									<label class="flex items-center gap-2 font-mono text-xs">
										<Checkbox checked={actions.has(a)} onCheckedChange={(v) => toggleAction(a, v)} />
										{a}
									</label>
								{/each}
							</div>
						{/if}
					</div>
				{/each}
			</div>

			<div class="grid gap-1.5">
				<Label for="key-extra">Other actions <span class="font-normal text-muted-foreground">· optional</span></Label>
				<Input id="key-extra" bind:value={extra} placeholder="nl_search_models:list, conversations:*" class="font-mono text-xs" />
			</div>

			<details class="text-xs text-muted-foreground">
				<summary class="cursor-pointer select-none">{advancedActions.length} actions sent to Typesense</summary>
				<p class="mt-2 font-mono leading-5 break-words">{advancedActions.join(', ') || 'none'}</p>
			</details>
		</div>
	{/if}

	<div class="grid gap-2">
		<div class="flex items-center justify-between gap-2">
			<Label>Collections</Label>
			<span class="seg">
				<button type="button" class={scope === 'all' ? 'is-on' : ''} aria-pressed={scope === 'all'} onclick={() => (scope = 'all')}>All</button>
				<button type="button" class={scope === 'some' ? 'is-on' : ''} aria-pressed={scope === 'some'} onclick={() => (scope = 'some')}>Some</button>
			</span>
		</div>
		{#if scope === 'some'}
			{#if namesError}
				<p class="text-xs text-destructive">{namesError}</p>
			{/if}
			<div class="table-frame">
				<div class="relative border-b">
					<SearchIcon class="absolute top-1/2 left-3 size-3.5 -translate-y-1/2 text-faint" />
					<input bind:value={needle} placeholder="Filter" aria-label="Filter collections" class="h-9 w-full bg-transparent pr-3 pl-8 text-sm outline-none placeholder:text-faint" />
				</div>
				<div class="grid max-h-56 content-start overflow-y-auto p-1.5">
					{#if shownNames.aliases.length}
						<p class="px-2 pt-1 pb-0.5 text-2xs text-faint">Aliases · stay valid after a reindex</p>
						{#each shownNames.aliases as a (a.name)}
							<label class="flex h-8 items-center gap-2 rounded-md px-2 hover:bg-hover/50">
								<Checkbox checked={picked.has(a.name)} onCheckedChange={(v) => togglePicked(a.name, v)} />
								<Link2 class="size-3.5 text-faint" />
								<span class="truncate font-mono text-xs">{a.name}</span>
								<span class="ml-auto truncate font-mono text-2xs text-faint">{a.collection_name}</span>
							</label>
						{/each}
					{/if}
					{#if shownNames.collections.length}
						<p class="px-2 pt-2 pb-0.5 text-2xs text-faint">Collections</p>
						{#each shownNames.collections as n (n)}
							<label class="flex h-8 items-center gap-2 rounded-md px-2 hover:bg-hover/50">
								<Checkbox checked={picked.has(n)} onCheckedChange={(v) => togglePicked(n, v)} />
								<span class="truncate font-mono text-xs">{n}</span>
							</label>
						{/each}
					{/if}
					{#if names && !shownNames.aliases.length && !shownNames.collections.length}
						<p class="px-2 py-3 text-center text-xs text-faint">Nothing matches</p>
					{/if}
				</div>
			</div>
			<div class="grid gap-1.5">
				<Label for="key-pattern">Also matching <span class="font-normal text-muted-foreground">· optional</span></Label>
				<Input id="key-pattern" bind:value={pattern} placeholder="products_.*" class="font-mono text-xs" />
				<p class="text-xs text-faint">Regular expressions, comma separated: covers collections created later, after each reindex</p>
			</div>
		{/if}
	</div>

	<div class="grid gap-2">
		<Label>Expires</Label>
		<div class="flex flex-wrap items-center gap-2">
			<span class="seg">
				{#each [['never', 'Never'], ['30', '30 days'], ['90', '90 days'], ['365', '1 year'], ['date', 'Date']] as [v, l] (v)}
					<button type="button" class={expiry === v ? 'is-on' : ''} aria-pressed={expiry === v} onclick={() => (expiry = v as typeof expiry)}>{l}</button>
				{/each}
			</span>
			{#if expiry === 'date'}<Input type="date" bind:value={expiryDate} class="w-40" aria-label="Expiry date" />{/if}
		</div>
	</div>

	{#if warnings.length}
		<ul class="grid gap-1 rounded-md border border-warning/30 bg-warning/5 px-3 py-2 text-xs text-warning">
			{#each warnings as w (w)}
				<li class="flex items-start gap-2"><TriangleAlert class="mt-0.5 size-3.5 shrink-0" />{w}</li>
			{/each}
		</ul>
	{/if}

	<div class="flex justify-end gap-2">
		<Button variant="outline" type="button" onclick={oncancel}>Cancel</Button>
		<Button type="submit" disabled={saving || !ready}>{saving ? 'Creating…' : 'Create key'}</Button>
	</div>
</form>
