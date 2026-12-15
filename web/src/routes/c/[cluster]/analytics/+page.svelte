<script lang="ts">
	import { page } from '$app/state';
	import { onMount } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Pencil from '@lucide/svelte/icons/pencil';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import ChartLine from '@lucide/svelte/icons/chart-line';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { ts, errorMessage, type AnalyticsRule, type Collection, type SearchResult } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirmDelete } from '#lib/galley/confirm.svelte.js';
	import { count } from '#lib/galley/format.js';
	import { collectionHref } from '#lib/galley/collections.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import MasterDetail from '#lib/galley/MasterDetail.svelte';
	import DetailHeader from '#lib/galley/DetailHeader.svelte';
	import QueryFixDialog, { type FixMode } from '#lib/galley/QueryFixDialog.svelte';
	import Replace from '@lucide/svelte/icons/replace';
	import Pin from '@lucide/svelte/icons/pin';
	import type { Alias } from '#lib/galley/api.js';

	type RuleType = AnalyticsRule['type'];

	const TYPES: { value: RuleType; label: string; hint: string }[] = [
		{ value: 'popular_queries', label: 'Popular queries', hint: 'Counts the searches made, into a collection of queries: top searches, query suggestions.' },
		{ value: 'nohits_queries', label: 'Queries without results', hint: 'Counts the searches that found nothing: missing products, synonyms to add.' },
		{ value: 'counter', label: 'Counter', hint: 'Adds the clicks, conversions or visits your application sends to a numeric field of each document, e.g. popularity.' },
		{ value: 'log', label: 'Log', hint: 'Keeps the raw events your application sends, per user, on the Typesense disk.' }
	];
	const EVENT_TYPES: Record<RuleType, string[]> = {
		popular_queries: ['search'],
		nohits_queries: ['search'],
		counter: ['click', 'conversion', 'visit'],
		log: ['click', 'conversion', 'visit', 'search']
	};

	const cluster = $derived(page.params.cluster ?? '');
	const writable = $derived(clusters.isWritable(cluster, 'analytics/rules:upsert') || clusters.isWritable(cluster, 'analytics:*'));
	const canFlush = $derived(clusters.isWritable(cluster, 'analytics:*'));
	const canCreateCollection = $derived(clusters.isWritable(cluster, 'collections:create'));

	let rules = $state<AnalyticsRule[] | null>(null);
	let collections = $state<Collection[]>([]);
	let status = $state<Record<string, number> | null>(null);
	let statusError = $state('');
	let error = $state('');
	let selectedName = $state(page.url.searchParams.get('rule') ?? '');

	let top = $state<SearchResult | null>(null);
	let topError = $state('');

	let eventsUser = $state('');
	let events = $state<Record<string, unknown>[] | null>(null);
	let eventsError = $state('');

	let aliases = $state<Alias[]>([]);

	// Fixing a search without results from its row: add a synonym or pin results.
	const canFix = $derived(clusters.feature('analytics_fixes'));
	let fix = $state<{ open: boolean; query: string; mode: FixMode; collection: string }>({ open: false, query: '', mode: 'synonym', collection: '' });
	function openFix(query: string, mode: FixMode, collection: string) {
		fix = { open: true, query, mode, collection };
	}

	/**
	 * The collections people search that no rule watches: every alias, and the collections no alias points to, except
	 * the collections the rules write into.
	 */
	const unwatched = $derived.by(() => {
		if (!rules) return [];
		const target = new Map(aliases.map((a) => [a.name, a.collection_name]));
		const watched = new Set(rules.flatMap((r) => [r.collection, target.get(r.collection) ?? r.collection]));
		const destinations = new Set(rules.map((r) => r.params.destination_collection).filter(Boolean));
		const aliased = new Set(aliases.map((a) => a.collection_name));
		const names = [
			...aliases.map((a) => ({ name: a.name, of: a.collection_name })),
			...collections.filter((c) => !aliased.has(c.name) && !destinations.has(c.name) && !/_(no_hits|queries)$/.test(c.name)).map((c) => ({ name: c.name, of: '' }))
		];
		return names.filter((n) => !watched.has(n.name) && !(n.of && watched.has(n.of))).sort((a, b) => a.name.localeCompare(b.name));
	});

	function watch(name: string) {
		openNew();
		onType('nohits_queries');
		onCollection(name);
	}

	let open = $state(false);
	let editing = $state(false);
	let saving = $state(false);
	let draft = $state(emptyDraft());

	function emptyDraft() {
		return {
			name: '',
			type: 'popular_queries' as RuleType,
			collection: '',
			event_type: 'search',
			rule_tag: '',
			destination_collection: '',
			limit: 1000,
			capture_search_requests: true,
			expand_query: false,
			meta_fields: '',
			counter_field: 'popularity',
			weight: 1
		};
	}

	const selected = $derived(rules?.find((r) => r.name === selectedName) ?? null);
	const items = $derived(
		(rules ?? []).map((r) => ({ name: r.name, hint: `${typeLabel(r.type)} · ${r.collection}`, warn: !!r.params.destination_collection && !collectionNames.has(r.params.destination_collection) }))
	);
	const collectionNames = $derived(new Set(collections.map((c) => c.name)));
	const queryRule = $derived(draft.type === 'popular_queries' || draft.type === 'nohits_queries');
	const destinationMissing = $derived(
		(queryRule || draft.type === 'counter') && !!draft.destination_collection && !collectionNames.has(draft.destination_collection)
	);

	function typeLabel(t: RuleType): string {
		return TYPES.find((x) => x.value === t)?.label ?? t;
	}

	async function load() {
		try {
			const [r, c, a] = await Promise.all([
				ts<AnalyticsRule[] | { rules: AnalyticsRule[] }>(cluster, '/analytics/rules'),
				ts<Collection[]>(cluster, '/collections?exclude_fields=fields').catch(() => [] as Collection[]),
				ts<{ aliases: Alias[] }>(cluster, '/aliases').then((x) => x.aliases, () => [] as Alias[])
			]);
			aliases = a;
			rules = (Array.isArray(r) ? r : r.rules).sort((a, b) => a.name.localeCompare(b.name));
			collections = c.sort((a, b) => a.name.localeCompare(b.name));
			error = '';
			if (!rules.some((x) => x.name === selectedName)) selectedName = rules[0]?.name ?? '';
		} catch (e) {
			error = errorMessage(e);
		}
		try {
			status = await ts<Record<string, number>>(cluster, '/analytics/status');
			statusError = '';
		} catch (e) {
			status = null;
			statusError = errorMessage(e);
		}
	}

	onMount(load);

	// What the selected rule has gathered: top queries, or top documents for a counter.
	$effect(() => {
		const r = selected;
		top = null;
		topError = '';
		events = null;
		eventsError = '';
		if (!r || r.type === 'log' || !r.params.destination_collection) return;
		const dest = r.params.destination_collection;
		const p =
			r.type === 'counter'
				? new URLSearchParams({ q: '*', sort_by: `${r.params.counter_field}:desc`, per_page: '50', include_fields: `id,${r.params.counter_field}` })
				: new URLSearchParams({ q: '*', query_by: 'q', sort_by: 'count:desc', per_page: '100' });
		ts<SearchResult>(cluster, `/collections/${encodeURIComponent(dest)}/documents/search?${p}`)
			.then((res) => {
				if (selected === r) top = res;
			})
			.catch((e) => {
				if (selected === r) topError = errorMessage(e);
			});
	});

	async function flush() {
		try {
			await ts(cluster, '/analytics/flush', { method: 'POST' });
			toast.success('Events written to the destination collections');
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		}
	}

	function openNew() {
		editing = false;
		draft = emptyDraft();
		open = true;
	}

	function openEdit(r: AnalyticsRule) {
		editing = true;
		draft = {
			...emptyDraft(),
			name: r.name,
			type: r.type,
			collection: r.collection,
			event_type: r.event_type,
			rule_tag: r.rule_tag ?? '',
			destination_collection: r.params.destination_collection ?? '',
			limit: r.params.limit ?? 1000,
			capture_search_requests: r.params.capture_search_requests ?? true,
			expand_query: r.params.expand_query ?? false,
			meta_fields: (r.params.meta_fields ?? []).join(', '),
			counter_field: r.params.counter_field ?? 'popularity',
			weight: r.params.weight ?? 1
		};
		open = true;
	}

	function onType(t: RuleType) {
		draft.type = t;
		draft.event_type = EVENT_TYPES[t][0];
		if (t === 'counter') draft.destination_collection = draft.collection;
		else if (!editing && draft.collection) draft.destination_collection = suggestedDestination(t, draft.collection);
	}

	function onCollection(c: string) {
		draft.collection = c;
		if (!editing) {
			draft.destination_collection = draft.type === 'counter' ? c : suggestedDestination(draft.type, c);
			draft.name ||= `${c.replace(/_\d{14,}$/, '')}_${draft.type}`;
		}
	}

	function suggestedDestination(t: RuleType, c: string): string {
		const base = c.replace(/_\d{14,}$/, '');
		return t === 'nohits_queries' ? `${base}_no_hits` : t === 'popular_queries' ? `${base}_queries` : '';
	}

	function body(): AnalyticsRule {
		const params: AnalyticsRule['params'] = {};
		if (queryRule) {
			params.destination_collection = draft.destination_collection;
			params.limit = Number(draft.limit);
			params.capture_search_requests = draft.capture_search_requests;
			params.expand_query = draft.expand_query;
			const meta = draft.meta_fields.split(',').map((s) => s.trim()).filter(Boolean);
			if (meta.length) params.meta_fields = meta;
		} else if (draft.type === 'counter') {
			params.destination_collection = draft.destination_collection;
			params.counter_field = draft.counter_field;
			params.weight = Number(draft.weight);
		}
		const rule: AnalyticsRule = { name: draft.name.trim(), type: draft.type, collection: draft.collection, event_type: draft.event_type, params };
		if (draft.rule_tag.trim()) rule.rule_tag = draft.rule_tag.trim();
		return rule;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		saving = true;
		try {
			// Query rules write to a collection of their own: created here with the schema Typesense expects.
			if (queryRule && destinationMissing) {
				const fields: { name: string; type: string; sort?: boolean }[] = [
					{ name: 'q', type: 'string' },
					{ name: 'count', type: 'int32', sort: true }
				];
				await ts(cluster, '/collections', { method: 'POST', body: JSON.stringify({ name: draft.destination_collection, fields }) });
			}
			const rule = body();
			if (editing) await ts(cluster, `/analytics/rules/${encodeURIComponent(rule.name)}`, { method: 'PUT', body: JSON.stringify(rule) });
			else await ts(cluster, '/analytics/rules', { method: 'POST', body: JSON.stringify(rule) });
			toast.success(`Rule ${rule.name} saved`);
			selectedName = rule.name;
			open = false;
			await load();
		} catch (e) {
			toast.error(errorMessage(e));
		} finally {
			saving = false;
		}
	}

	async function remove(r: AnalyticsRule) {
		if (!(await confirmDelete(cluster, `/analytics/rules/${encodeURIComponent(r.name)}`, {
			title: `Delete rule ${r.name}?`,
			description: r.params.destination_collection
				? `Events stop being counted. The collection ${r.params.destination_collection} and what it holds are kept.`
				: 'Events stop being kept.',
			confirmLabel: 'Delete rule',
			typeToConfirm: r.name
		}, `Rule ${r.name} deleted`))) return;
		await load();
	}

	async function lookupEvents(event: SubmitEvent) {
		event.preventDefault();
		if (!selected || !eventsUser.trim()) return;
		try {
			const p = new URLSearchParams({ user_id: eventsUser.trim(), name: selected.name, n: '100' });
			const r = await ts<{ events: Record<string, unknown>[] }>(cluster, `/analytics/events?${p}`);
			events = r.events ?? [];
			eventsError = '';
		} catch (e) {
			eventsError = errorMessage(e);
		}
	}

	const STATUS_LABELS: Record<string, string> = {
		popular_prefix_queries: 'Popular queries waiting',
		nohits_prefix_queries: 'No-hit queries waiting',
		log_prefix_queries: 'Logged queries waiting',
		query_counter_events: 'Query events',
		doc_counter_events: 'Counter events waiting',
		doc_log_events: 'Log events waiting',
		query_log_events: 'Query log events'
	};
</script>

<div class="page">
	<PageHeader title="Analytics" description="What people search, what finds nothing and what they click, counted by Typesense">
		{#snippet actions()}
			{#if canFlush && status}<Button variant="outline" onclick={flush} title="Write pending events now instead of at the next flush interval"><RefreshCw /> Flush now</Button>{/if}
			{#if writable}<Button onclick={openNew}><Plus /> New rule</Button>{/if}
		{/snippet}
	</PageHeader>

	{#if statusError}
		<Alert.Root>
			<Alert.Title>Analytics look disabled on this server</Alert.Title>
			<Alert.Description>
				<p>Typesense answered <code class="font-mono text-xs">{statusError}</code>. Rules only gather data when the server runs with:</p>
				<pre class="mt-2 rounded-md border bg-background p-2 font-mono text-xs">--enable-search-analytics=true --analytics-dir=/data/analytics --analytics-flush-interval=300</pre>
			</Alert.Description>
		</Alert.Root>
	{:else if status}
		{@const waiting = Object.entries(status).filter(([, v]) => v > 0)}
		<p class="-mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
			<span class="inline-flex items-center gap-1.5"><span class="size-1.5 rounded-full bg-success"></span>Analytics on</span>
			{#if waiting.length}
				{#each waiting as [k, v] (k)}
					<span title={k}><span class="text-foreground tabular-nums">{count(v)}</span> {(STATUS_LABELS[k] ?? k).toLowerCase()}</span>
				{/each}
			{:else}
				<span class="text-faint">No event waiting for the next flush</span>
			{/if}
		</p>
	{/if}

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if rules && rules.length === 0}
		<EmptyState icon={ChartLine} title="No analytics rule" description="Start with Queries without results on your main collection, to see what people look for and do not find">
			{#if writable}<Button onclick={openNew}><Plus /> New rule</Button>{/if}
		</EmptyState>
	{:else if rules}
		<MasterDetail {items} bind:selected={selectedName} label="Rules" param="rule">
			{#snippet detail()}
				{#if selected}
					{@const dest = selected.params.destination_collection}
					<DetailHeader title={selected.name}>
						{#snippet meta()}
							<span>{typeLabel(selected.type)}</span>
							<span class="text-faint">·</span>
							<span>on <a href={collectionHref(cluster, selected.collection)} class="font-mono text-xs text-foreground hover:text-primary">{selected.collection}</a></span>
							<span class="text-faint">·</span>
							<span>event <code class="font-mono text-xs text-foreground">{selected.event_type}</code></span>
							{#if selected.rule_tag}<span class="text-faint">·</span><span>tag <code class="font-mono text-xs text-foreground">{selected.rule_tag}</code></span>{/if}
						{/snippet}
						{#snippet actions()}
							{#if writable}
								<Button variant="ghost" size="icon" aria-label="Delete rule" title="Delete rule" onclick={() => remove(selected)}><Trash2 /></Button>
								<Button variant="outline" onclick={() => openEdit(selected)}><Pencil /> Edit</Button>
							{/if}
						{/snippet}
					</DetailHeader>

					<p class="text-sm text-muted-foreground">{TYPES.find((t) => t.value === selected.type)?.hint}</p>

					<div class="table-frame">
						<Table.Root>
							<Table.Body>
								{#each Object.entries(selected.params) as [k, v] (k)}
									<Table.Row>
										<Table.Cell class="w-[40%] font-mono text-xs text-muted-foreground">{k}</Table.Cell>
										<Table.Cell class="font-mono text-xs break-all whitespace-normal">
											{#if k === 'destination_collection' && collectionNames.has(String(v))}
												<a href={collectionHref(cluster, String(v))} class="inline-flex items-center gap-1 hover:text-primary">{v} <ArrowUpRight class="size-3" /></a>
											{:else}
												{typeof v === 'string' ? v : JSON.stringify(v)}
											{/if}
										</Table.Cell>
									</Table.Row>
								{/each}
							</Table.Body>
						</Table.Root>
					</div>

					{#if selected.type === 'popular_queries' || selected.type === 'nohits_queries'}
						<div class="grid gap-2">
							<h3 class="text-sm font-semibold">{selected.type === 'nohits_queries' ? 'Top searches without results' : 'Top searches'}</h3>
							{#if topError}
								<Alert.Root variant="destructive"><Alert.Description>{dest}: {topError}</Alert.Description></Alert.Root>
							{:else if !top}
								<Skeleton class="h-40" />
							{:else if top.hits.length === 0}
								<p class="rounded-md border border-dashed p-6 text-center text-sm text-muted-foreground">
									Nothing counted yet. Searches on {selected.collection} appear after the next flush{selected.params.capture_search_requests === false ? ', and only those your application sends as events' : ''}.
								</p>
							{:else}
								<div class="table-frame">
									<Table.Root>
										<Table.Header>
											<Table.Row>
												<Table.Head class="w-10 text-right">#</Table.Head>
												<Table.Head>Query</Table.Head>
												<Table.Head class="w-28 text-right">Searches</Table.Head>
												<Table.Head class={canFix && selected.type === 'nohits_queries' ? 'w-56' : 'w-10'}></Table.Head>
											</Table.Row>
										</Table.Header>
										<Table.Body>
											{#each top.hits as hit, i (hit.document.id)}
												<Table.Row class="group">
													<Table.Cell class="text-right text-xs text-faint tabular-nums">{i + 1}</Table.Cell>
													<Table.Cell class="font-medium">{hit.document.q}</Table.Cell>
													<Table.Cell class="text-right tabular-nums">{count(Number(hit.document.count))}</Table.Cell>
													<Table.Cell class="whitespace-nowrap">
														<span class="flex items-center justify-end gap-1">
														{#if canFix && selected.type === 'nohits_queries'}
															<Button variant="ghost" size="sm" class="h-7 px-2 text-xs" onclick={() => openFix(String(hit.document.q), 'synonym', selected.collection)}><Replace class="size-3.5" /> Add synonym</Button>
															<Button variant="ghost" size="sm" class="h-7 px-2 text-xs" onclick={() => openFix(String(hit.document.q), 'pin', selected.collection)}><Pin class="size-3.5" /> Pin results</Button>
														{/if}
														<a
															href="/c/{cluster}/search?collection={encodeURIComponent(selected.collection)}"
															class="text-faint opacity-0 group-hover:opacity-100 hover:text-foreground"
															title="Open {selected.collection} in Search Lab"><ArrowUpRight class="size-3.5" /></a
														>
														</span>
													</Table.Cell>
												</Table.Row>
											{/each}
										</Table.Body>
									</Table.Root>
								</div>
								<p class="text-xs text-faint">{count(top.found)} distinct queries kept (limit {count(selected.params.limit)}).</p>
							{/if}
						</div>
					{:else if selected.type === 'counter'}
						<div class="grid gap-2">
							<h3 class="text-sm font-semibold">Documents with the highest <code class="font-mono">{selected.params.counter_field}</code></h3>
							{#if topError}
								<Alert.Root variant="destructive"><Alert.Description>{topError}</Alert.Description></Alert.Root>
							{:else if !top}
								<Skeleton class="h-40" />
							{:else}
								<div class="table-frame">
									<Table.Root>
										<Table.Body>
											{#each top.hits.slice(0, 20) as hit (hit.document.id)}
												<Table.Row>
													<Table.Cell class="font-mono text-xs">{hit.document.id}</Table.Cell>
													<Table.Cell class="text-right tabular-nums">{count(Number(hit.document[selected.params.counter_field ?? '']))}</Table.Cell>
												</Table.Row>
											{/each}
										</Table.Body>
									</Table.Root>
								</div>
								<p class="text-xs text-faint">Sort a search by <code class="font-mono">{selected.params.counter_field}:desc</code> to rank by it.</p>
							{/if}
						</div>
					{/if}

					{#if selected.type === 'log' || selected.type === 'counter'}
						<form class="grid gap-2" onsubmit={lookupEvents}>
							<h3 class="text-sm font-semibold">Events of a user</h3>
							<div class="flex gap-2">
								<Input bind:value={eventsUser} placeholder="user_id" class="max-w-xs font-mono text-xs" />
								<Button type="submit" variant="outline" disabled={!eventsUser.trim()}>Show</Button>
							</div>
							{#if eventsError}<p class="text-xs text-destructive">{eventsError}</p>{/if}
							{#if events}
								{#if events.length === 0}
									<p class="text-sm text-muted-foreground">No event for this user</p>
								{:else}
									<div class="table-frame">
										<Table.Root>
											<Table.Body>
												{#each events as ev, i (i)}
													<Table.Row><Table.Cell class="font-mono text-xs break-all whitespace-normal">{JSON.stringify(ev)}</Table.Cell></Table.Row>
												{/each}
											</Table.Body>
										</Table.Root>
									</div>
								{/if}
							{/if}
						</form>
					{/if}
				{/if}
			{/snippet}
		</MasterDetail>

		{#if unwatched.length}
			<section class="rounded-lg border bg-card">
				<header class="border-b px-4 py-3">
					<h2 class="text-sm font-semibold">Collections no rule watches</h2>
					<p class="text-xs text-muted-foreground">Their searches without results go unnoticed.</p>
				</header>
				<ul class="divide-y">
					{#each unwatched as u (u.name)}
						<li class="flex items-center justify-between gap-3 px-4 py-2">
							<span class="min-w-0 truncate">
								<span class="font-mono text-xs">{u.name}</span>
								{#if u.of}<span class="text-2xs text-faint"> → {u.of}</span>{/if}
							</span>
							{#if writable}<Button variant="ghost" size="sm" onclick={() => watch(u.name)}>Track searches without results</Button>{/if}
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	{:else if !error}
		<div class="grid gap-6 lg:grid-cols-[17rem_1fr]"><Skeleton class="h-72" /><Skeleton class="h-72" /></div>
	{/if}
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-xl">
		<Dialog.Header>
			<Dialog.Title>{editing ? `Edit ${draft.name}` : 'New analytics rule'}</Dialog.Title>
			<Dialog.Description>{TYPES.find((t) => t.value === draft.type)?.hint}</Dialog.Description>
		</Dialog.Header>
		<form class="grid gap-4" onsubmit={save}>
			<div class="grid gap-3 sm:grid-cols-2">
				<div class="grid gap-1.5">
					<Label>Type</Label>
					<Select.Root type="single" value={draft.type} onValueChange={(v) => onType(v as RuleType)} disabled={editing}>
						<Select.Trigger class="w-full">{typeLabel(draft.type)}</Select.Trigger>
						<Select.Content>
							{#each TYPES as t (t.value)}<Select.Item value={t.value} label={t.label} />{/each}
						</Select.Content>
					</Select.Root>
				</div>
				<div class="grid gap-1.5">
					<Label>Collection searched</Label>
					<Select.Root type="single" value={draft.collection} onValueChange={onCollection}>
						<Select.Trigger class="w-full font-mono text-xs"><span class="truncate">{draft.collection || 'Choose'}</span></Select.Trigger>
						<Select.Content class="max-h-72">
							{#each collections as c (c.name)}<Select.Item value={c.name} label={c.name} class="font-mono text-xs" />{/each}
						</Select.Content>
					</Select.Root>
				</div>
				<div class="grid gap-1.5">
					<Label for="rule-name">Name</Label>
					<Input id="rule-name" bind:value={draft.name} required disabled={editing} class="font-mono text-xs" />
				</div>
				<div class="grid gap-1.5">
					<Label>Event</Label>
					<Select.Root type="single" bind:value={draft.event_type} disabled={EVENT_TYPES[draft.type].length === 1}>
						<Select.Trigger class="w-full font-mono text-xs">{draft.event_type}</Select.Trigger>
						<Select.Content>
							{#each EVENT_TYPES[draft.type] as e (e)}<Select.Item value={e} label={e} class="font-mono text-xs" />{/each}
						</Select.Content>
					</Select.Root>
				</div>
			</div>

			{#if draft.type !== 'log'}
				<div class="grid gap-1.5">
					<Label for="rule-dest">Destination collection</Label>
					<Input id="rule-dest" bind:value={draft.destination_collection} required class="font-mono text-xs" />
					{#if destinationMissing && queryRule}
						<p class="text-xs {canCreateCollection ? 'text-muted-foreground' : 'text-destructive'}">
							{canCreateCollection ? 'Does not exist yet: created on save, with the fields q and count.' : 'Does not exist, and this key cannot create collections.'}
						</p>
					{:else if destinationMissing}
						<p class="text-xs text-destructive">No such collection</p>
					{/if}
				</div>
			{/if}

			{#if queryRule}
				<div class="grid gap-3 sm:grid-cols-2">
					<div class="grid gap-1.5">
						<Label for="rule-limit">Queries kept</Label>
						<Input id="rule-limit" type="number" min="1" bind:value={draft.limit} />
					</div>
					<div class="grid gap-1.5">
						<Label for="rule-meta">meta_fields <span class="font-normal text-muted-foreground">· optional</span></Label>
						<Input id="rule-meta" bind:value={draft.meta_fields} placeholder="filter_by, analytics_tag" class="font-mono text-xs" />
					</div>
				</div>
				<label class="flex items-center justify-between gap-4 rounded-md border px-3 py-2.5">
					<span class="grid">
						<span class="text-sm">Count searches automatically</span>
						<span class="text-xs text-faint">capture_search_requests. Off: only the search events your application sends.</span>
					</span>
					<Switch bind:checked={draft.capture_search_requests} />
				</label>
				<label class="flex items-center justify-between gap-4 rounded-md border px-3 py-2.5">
					<span class="grid">
						<span class="text-sm">Keep the expanded query</span>
						<span class="text-xs text-faint">expand_query. Counts "iphone 15 pro" rather than the prefix typed, "iph".</span>
					</span>
					<Switch bind:checked={draft.expand_query} />
				</label>
			{:else if draft.type === 'counter'}
				<div class="grid gap-3 sm:grid-cols-2">
					<div class="grid gap-1.5">
						<Label for="rule-field">Counter field</Label>
						<Input id="rule-field" bind:value={draft.counter_field} required class="font-mono text-xs" />
						<p class="text-xs text-faint">A numeric field of the destination collection</p>
					</div>
					<div class="grid gap-1.5">
						<Label for="rule-weight">Weight</Label>
						<Input id="rule-weight" type="number" min="1" bind:value={draft.weight} />
						<p class="text-xs text-faint">Added per event: e.g. 1 per click, 5 per purchase.</p>
					</div>
				</div>
			{/if}

			<div class="grid gap-1.5">
				<Label for="rule-tag">rule_tag <span class="font-normal text-muted-foreground">· optional</span></Label>
				<Input id="rule-tag" bind:value={draft.rule_tag} placeholder="homepage" class="font-mono text-xs" />
				<p class="text-xs text-faint">Groups rules, e.g. the click and purchase counters of one field.</p>
			</div>

			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={saving || !draft.name || !draft.collection || (destinationMissing && (!queryRule || !canCreateCollection))}>
					{saving ? 'Saving…' : 'Save rule'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

{#if canFix}
	<QueryFixDialog bind:open={fix.open} {cluster} collection={fix.collection} query={fix.query} mode={fix.mode} />
{/if}
