<script lang="ts">
	import { page } from '$app/state';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import History from '@lucide/svelte/icons/history';
	import SearchIcon from '@lucide/svelte/icons/search';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import DateRangePicker, { presetRange, type Range } from '#lib/galley/DateRangePicker.svelte';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { activity, errorMessage, type ActivityEntry } from '#lib/galley/api.js';
	import { describe, kindOf, prettyBody, type ActivityKind } from '#lib/galley/activity.js';
	import { date, relative } from '#lib/galley/format.js';
	import { cn } from '#lib/utils.js';

	const cluster = $derived(page.params.cluster ?? '');

	const METHODS = [
		{ value: '', label: 'Every action' },
		{ value: 'LOGIN', label: 'Sign-ins' },
		{ value: 'POST', label: 'Creations (POST)' },
		{ value: 'PUT', label: 'Saves (PUT)' },
		{ value: 'PATCH', label: 'Changes (PATCH)' },
		{ value: 'DELETE', label: 'Deletions' }
	];
	const KIND_CLASS: Record<ActivityKind, string> = {
		login: 'bg-muted text-muted-foreground',
		create: 'bg-success/12 text-success',
		change: 'bg-primary/12 text-primary',
		delete: 'bg-destructive/12 text-destructive'
	};
	const PAGE = 100;

	let range = $state<Range>(presetRange('7d'));
	let who = $state('');
	let method = $state('');
	let text = $state('');
	let failed = $state(false);

	let entries = $state<ActivityEntry[] | null>(null);
	let more = $state(false);
	let since = $state(0);
	let retention = $state(0);
	let error = $state('');
	let loading = $state(false);
	/** Index of the expanded row. */
	let open = $state<number | null>(null);

	// Only the latest request is shown: a slow answer must not replace a newer one.
	let requestId = 0;

	async function load(older = false) {
		const id = ++requestId;
		loading = true;
		const r = range.preset === 'custom' ? range : presetRange(range.preset);
		const last = entries?.at(-1);
		try {
			const res = await activity(cluster, {
				from: r.from * 1000,
				// Up to the last entry shown included: other entries of that millisecond may not be shown yet.
				to: older && last ? last.t + 1 : r.to * 1000,
				who: who.trim(),
				method,
				q: text.trim(),
				failed,
				limit: PAGE
			});
			if (id !== requestId) return;
			if (older && entries && last) {
				// The entries of the last millisecond come in the same order each time: skip the ones already shown.
				let shownAtLast = entries.filter((e) => e.t === last.t).length;
				entries = [...entries, ...res.entries.filter((e) => e.t !== last.t || shownAtLast-- <= 0)];
			} else {
				entries = res.entries;
			}
			if (!older) open = null;
			more = res.more;
			since = res.since;
			retention = res.retention_days;
			error = '';
		} catch (e) {
			if (id === requestId) error = errorMessage(e);
		} finally {
			if (id === requestId) loading = false;
		}
	}

	$effect(() => {
		void [cluster, range, method, failed, who, text];
		const timer = setTimeout(() => load(), 250);
		return () => clearTimeout(timer);
	});

	// "user:alice@example.com" -> alice@example.com; applications and the instance key keep their kind beside.
	const whoKind = (who: string) => ({ app: 'application', instance: 'admin key', unknown: 'unidentified key' })[who.split(':')[0]] ?? '';
	const whoName = (who: string) => (who.startsWith('instance:') ? 'Instance key' : who.slice(who.indexOf(':') + 1));

	const statusClass = (s: number) => (s >= 500 ? 'text-destructive' : s >= 400 ? 'text-warning' : 'text-muted-foreground');
	const filtered = $derived(!!(who.trim() || method || text.trim() || failed));
</script>

<div class="page">
	<PageHeader title="Activity" description="Every change made through Galley and every sign-in, with who made it. Searches and reads are not recorded.">
		{#snippet actions()}
			<DateRangePicker bind:value={range} />
			<Button variant="outline" size="icon" onclick={() => load()} disabled={loading} aria-label="Refresh" title="Refresh">
				<RefreshCw class={loading ? 'animate-spin' : ''} />
			</Button>
		{/snippet}
	</PageHeader>

	<div class="flex flex-wrap items-center gap-2">
		<Input bind:value={who} placeholder="Person or application" class="w-full sm:w-56" aria-label="Filter by person or application" />
		<Select.Root type="single" bind:value={method}>
			<Select.Trigger class="w-full sm:w-44" aria-label="Action">{METHODS.find((m) => m.value === method)?.label}</Select.Trigger>
			<Select.Content>
				{#each METHODS as m (m.value)}<Select.Item value={m.value} label={m.label}>{m.label}</Select.Item>{/each}
			</Select.Content>
		</Select.Root>
		<div class="relative w-full sm:w-64">
			<SearchIcon class="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-faint" />
			<Input bind:value={text} placeholder="Collection, alias, word in the change" class="pl-8" aria-label="Search the changes" />
		</div>
		<label class="flex items-center gap-2 text-sm text-muted-foreground">
			<Switch bind:checked={failed} />
			Refused only
		</label>
	</div>

	{#if error}<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>{/if}

	{#if entries && entries.length === 0}
		<EmptyState
			icon={History}
			title={filtered ? 'Nothing matches these filters' : 'Nothing recorded in this range'}
			description={since ? `Galley has kept the activity since ${date(since / 1000)}.` : 'Changes appear here as soon as someone makes one through Galley.'}
		/>
	{:else if entries}
		<div class="table-frame">
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head class="w-8"></Table.Head>
						<Table.Head class="w-40">When</Table.Head>
						<Table.Head class="w-56">Who</Table.Head>
						<Table.Head>What</Table.Head>
						<Table.Head class="w-20 text-right">Status</Table.Head>
						<Table.Head class="hidden w-20 text-right md:table-cell">Time</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each entries as e, i (i)}
						{@const kind = kindOf(e)}
						<Table.Row class="cursor-pointer" onclick={() => (open = open === i ? null : i)} aria-expanded={open === i}>
							<Table.Cell><ChevronRight class={cn('size-3.5 text-faint transition-transform', open === i && 'rotate-90')} /></Table.Cell>
							<Table.Cell class="text-xs whitespace-nowrap text-muted-foreground" title={date(e.t / 1000)}>{relative(e.t / 1000)}</Table.Cell>
							<Table.Cell class="max-w-56 truncate text-xs" title={e.who}>
								{whoName(e.who)}{#if !e.who.startsWith('user:')}<span class="ml-1.5 text-2xs text-faint">{whoKind(e.who)}</span>{/if}
							</Table.Cell>
							<Table.Cell>
								<span class="flex min-w-0 items-center gap-2">
									<span class={cn('shrink-0 rounded px-1.5 py-0.5 font-mono text-2xs', KIND_CLASS[kind])}>{e.method}</span>
									<span class="truncate text-sm">{describe(e)}</span>
								</span>
							</Table.Cell>
							<Table.Cell class={cn('text-right text-xs tabular-nums', statusClass(e.status))}>{e.method === 'LOGIN' ? '' : e.status}</Table.Cell>
							<Table.Cell class="hidden text-right text-xs text-faint tabular-nums md:table-cell">{e.method === 'LOGIN' ? '' : `${e.duration_ms} ms`}</Table.Cell>
						</Table.Row>
						{#if open === i}
							<Table.Row class="hover:bg-transparent">
								<Table.Cell></Table.Cell>
								<Table.Cell colspan={5} class="whitespace-normal">
									<dl class="grid gap-x-6 gap-y-1 py-1 text-xs sm:grid-cols-[8rem_1fr]">
										<dt class="text-muted-foreground">At</dt>
										<dd>{new Date(e.t).toLocaleString()}</dd>
										{#if e.method !== 'LOGIN'}
											<dt class="text-muted-foreground">Request</dt>
											<dd class="font-mono break-all">{e.method} {e.path}{e.query ? `?${e.query}` : ''}</dd>
										{/if}
										{#if e.key_prefix}<dt class="text-muted-foreground">Key prefix</dt><dd class="font-mono">{e.key_prefix}</dd>{/if}
										{#if e.remote}<dt class="text-muted-foreground">From</dt><dd class="font-mono">{e.remote}</dd>{/if}
									</dl>
									{#if e.body}
										<pre class="mt-2 max-h-72 overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs">{prettyBody(e)}</pre>
										{#if e.truncated}<p class="mt-1 text-2xs text-faint">Only the start of the body is kept.</p>{/if}
									{/if}
								</Table.Cell>
							</Table.Row>
						{/if}
					{/each}
				</Table.Body>
			</Table.Root>
		</div>
		<div class="flex flex-wrap items-center justify-between gap-2 text-xs text-faint">
			<span>Kept {retention} days{since ? `, since ${date(since / 1000)}` : ''}.</span>
			{#if more}<Button variant="outline" size="sm" onclick={() => load(true)} disabled={loading}>Load older</Button>{/if}
		</div>
	{:else if !error}
		<Skeleton class="h-96" />
	{/if}
</div>
