<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import User from '@lucide/svelte/icons/user';
	import AppWindow from '@lucide/svelte/icons/app-window';
	import CircleHelp from '@lucide/svelte/icons/circle-help';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import Copy from '@lucide/svelte/icons/copy';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import * as Tabs from '#lib/components/ui/tabs/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { ts, errorMessage, type ApiKey, type CreatedKey, type Owner } from '#lib/galley/api.js';
	import { parseDescription } from '#lib/galley/access.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { confirm } from '#lib/galley/confirm.svelte.js';
	import { date, envStyles } from '#lib/galley/format.js';
	import { cn } from '#lib/utils.js';
	import PageHeader from '#lib/galley/PageHeader.svelte';
	import EmptyState from '#lib/galley/EmptyState.svelte';
	import NewKeyForm from '#lib/galley/NewKeyForm.svelte';
	import ScopedKeyDialog from '#lib/galley/ScopedKeyDialog.svelte';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import { page } from '$app/state';

	// Typesense's "never expires" timestamp.
	const NEVER = 64723363199;

	/** One key value, which may exist on several clusters with different actions. */
	type Entry = {
		id: string;
		owner: Owner;
		prefix: string;
		description: string;
		perCluster: { cluster: string; key: ApiKey; role: string }[];
		expiresAt?: number;
		mine: boolean;
	};

	const roles = $derived(clusters.session?.roles ?? []);
	const listable = $derived(clusters.list.filter((c) => clusters.can(c.id, 'keys:list')));
	const creatable = $derived(listable.filter((c) => !c.read_only && clusters.can(c.id, 'keys:create')));

	let entries = $state<Entry[] | null>(null);
	let errors = $state<string[]>([]);
	let tab = $state<'user' | 'app' | 'unknown'>('user');

	const shown = $derived((entries ?? []).filter((e) => e.owner.kind === tab));
	const counts = $derived({
		user: entries?.filter((e) => e.owner.kind === 'user').length ?? 0,
		app: entries?.filter((e) => e.owner.kind === 'app').length ?? 0,
		unknown: entries?.filter((e) => e.owner.kind === 'unknown').length ?? 0
	});

	function roleOf(kind: string, actions: string[]): string {
		const sorted = [...actions].sort().join(',');
		const same = (list: string[]) => [...list].sort().join(',') === sorted;
		const role = roles.find((r) => (kind === 'unknown' || r.for === kind) && (same(r.actions) || (r.legacy ?? []).some(same)));
		return role?.label ?? 'Custom';
	}

	async function load() {
		const byValue = new Map<string, Entry>();
		const failed: string[] = [];
		await Promise.all(
			listable.map(async (c) => {
				try {
					const { keys } = await ts<{ keys: ApiKey[] }>(c.id, '/keys');
					for (const key of keys) {
						// Keys Galley creates share their value, hence their prefix and description, across clusters.
						const id = `${key.value_prefix ?? key.id}|${key.description ?? ''}`;
						const owner = parseDescription(key.description);
						const entry = byValue.get(id) ?? {
							id,
							owner,
							prefix: key.value_prefix ?? '',
							description: key.description ?? '',
							perCluster: [],
							expiresAt: key.expires_at,
							mine: false
						};
						entry.perCluster.push({ cluster: c.id, key, role: roleOf(owner.kind, key.actions) });
						entry.mine ||= c.key_id === key.id;
						byValue.set(id, entry);
					}
				} catch (e) {
					failed.push(`${c.name}: ${errorMessage(e)}`);
				}
			})
		);
		const order = clusters.list.map((c) => c.id);
		for (const e of byValue.values()) e.perCluster.sort((a, b) => order.indexOf(a.cluster) - order.indexOf(b.cluster));
		entries = [...byValue.values()].sort((a, b) => a.owner.name.localeCompare(b.owner.name));
		errors = failed;
	}

	// The clusters, and what the key may do on each, load after the page mounts
	// on a direct visit: list the keys once they are known.
	$effect(() => {
		if (clusters.loaded) untrack(load);
	});

	// Creation
	let open = $state(false);
	let kind = $state<'user' | 'app'>('user');
	let created = $state<CreatedKey | null>(null);
	/** Remounts the form on each opening, so it starts empty. */
	let formKey = $state(0);

	function openCreate(k: 'user' | 'app' = tab === 'app' ? 'app' : 'user') {
		kind = k;
		created = null;
		formKey++;
		open = true;
	}

	async function onCreated(key: CreatedKey) {
		created = key;
		await load();
	}

	async function copy(value: string) {
		await navigator.clipboard.writeText(value);
		toast.success('Key copied');
	}

	async function revoke(entry: Entry) {
		const names = entry.perCluster.map((p) => clusters.get(p.cluster)?.name ?? p.cluster).join(', ');
		const ok = await confirm({
			title: `Revoke ${entry.owner.name || entry.prefix + '…'}?`,
			description: entry.mine
				? `This is the key you are signed in with. Revoking it on ${names} signs you out there.`
				: `The key ${entry.prefix}… stops working immediately on ${names}. Anyone using it gets errors.`,
			confirmLabel: 'Revoke',
			// The owner's name, as every other deletion asks for the name of what it deletes. Keys created outside Galley
			// have a free description in its place, possibly a whole sentence: their prefix instead.
			typeToConfirm: entry.owner.kind === 'unknown' ? entry.prefix : entry.owner.name,
			destructive: true
		});
		if (!ok) return;
		const failed: string[] = [];
		for (const p of entry.perCluster) {
			try {
				await ts(p.cluster, `/keys/${p.key.id}`, { method: 'DELETE' });
			} catch (e) {
				failed.push(`${clusters.get(p.cluster)?.name ?? p.cluster}: ${errorMessage(e)}`);
			}
		}
		if (failed.length) toast.error(`Not revoked on ${failed.join('; ')}`);
		else toast.success('Key revoked');
		await load();
	}

	function expiry(at?: number): string {
		if (!at || at >= NEVER) return 'Never';
		return at < Date.now() / 1000 ? 'Expired' : date(at);
	}

	/** Two letters for the avatar, from an email or a name. */
	function initials(name: string): string {
		const parts = (name.split('@')[0] ?? '').split(/[._\-\s]+/).filter(Boolean);
		return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toUpperCase();
	}
	let scopedOpen = $state(false);
</script>

<div class="page">
	<PageHeader
		title="Access"
		description="One key per person or application. A person signs in to Galley with their key, and Typesense enforces what it allows."
	>
		{#snippet actions()}
			{#if clusters.feature('scoped_keys')}<Button variant="outline" onclick={() => (scopedOpen = true)}><ShieldCheck /> Scoped search key</Button>{/if}
			{#if creatable.length > 0}<Button onclick={() => openCreate()}><Plus /> New key</Button>{/if}
		{/snippet}
	</PageHeader>

	{#each errors as error (error)}
		<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
	{/each}

	<Tabs.Root bind:value={tab}>
		<Tabs.List variant="line" class="-mt-2 max-w-full overflow-x-auto">
			<Tabs.Trigger value="user"><User /> People <span class="text-xs text-faint tabular-nums">{counts.user}</span></Tabs.Trigger>
			<Tabs.Trigger value="app"><AppWindow /> Applications <span class="text-xs text-faint tabular-nums">{counts.app}</span></Tabs.Trigger>
			<Tabs.Trigger value="unknown"><CircleHelp /> Unidentified <span class="text-xs text-faint tabular-nums">{counts.unknown}</span></Tabs.Trigger>
		</Tabs.List>
	</Tabs.Root>

	{#if tab === 'unknown' && shown.length > 0}
		<p class="-mt-2 max-w-3xl text-sm text-muted-foreground">
			Created outside Galley: their description does not say who they belong to. Galley cannot edit a key, so to give one an owner, create a
			new key for that person or application and revoke this one.
		</p>
	{/if}

	{#if entries && shown.length === 0}
		<EmptyState
			icon={KeyRound}
			title={tab === 'user' ? 'No personal key' : tab === 'app' ? 'No application key' : 'No unidentified key'}
			description={tab === 'user'
				? 'Create a key for each person who uses Galley. They sign in with it.'
				: tab === 'app'
					? 'Keys for your front ends, indexers and jobs, each with its own name.'
					: 'Every key has an owner.'}
		/>
	{:else if entries}
		<div class="table-frame">
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>{tab === 'user' ? 'Person' : tab === 'app' ? 'Application' : 'Description'}</Table.Head>
						<Table.Head>Access per cluster</Table.Head>
						<Table.Head class="hidden lg:table-cell">Collections</Table.Head>
						<Table.Head class="hidden md:table-cell">Expires</Table.Head>
						<Table.Head class="w-12"><span class="sr-only">Actions</span></Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each shown as entry (entry.id)}
						{@const expired = expiry(entry.expiresAt) === 'Expired'}
						<Table.Row class={cn('group', expired && 'text-muted-foreground')}>
							<Table.Cell>
								<div class="flex items-center gap-3">
									<span class="grid size-8 shrink-0 place-items-center rounded-md border bg-muted text-xs font-semibold text-muted-foreground uppercase">
										{#if tab === 'app'}<AppWindow class="size-4" />{:else if tab === 'unknown'}<KeyRound class="size-4" />{:else}{initials(entry.owner.name)}{/if}
									</span>
									<span class="grid min-w-0">
										<span class="flex items-center gap-2 font-medium text-foreground">
											<span class="truncate">{entry.owner.name || '—'}</span>
											{#if entry.mine}<Badge>you</Badge>{/if}
										</span>
										<span class="font-mono text-xs text-faint">{entry.prefix}…</span>
									</span>
								</div>
							</Table.Cell>
							<Table.Cell>
								<div class="flex flex-wrap gap-1">
									{#each entry.perCluster as p (p.cluster)}
										{@const c = clusters.get(p.cluster)}
										<span class="chip gap-1.5" title={p.key.actions.join(', ')}>
											<span class={cn('size-1.5 rounded-full', envStyles[c?.env ?? 'dev'].dot)}></span>
											<span class="text-muted-foreground">{c?.name ?? p.cluster}</span><span class="font-medium">{p.role}</span>
										</span>
									{/each}
								</div>
							</Table.Cell>
							<Table.Cell class="hidden lg:table-cell">
								<div class="flex max-w-xs flex-wrap gap-1">
									{#each entry.perCluster[0]?.key.collections ?? [] as col (col)}
										<span class="chip font-mono text-muted-foreground">{col}</span>
									{/each}
								</div>
							</Table.Cell>
							<Table.Cell class="hidden md:table-cell">
								{#if expired}<Badge variant="secondary">Expired</Badge>{:else}<span class="text-muted-foreground">{expiry(entry.expiresAt)}</span>{/if}
							</Table.Cell>
							<Table.Cell class="text-right">
								{#if entry.perCluster.some((p) => clusters.isWritable(p.cluster, 'keys:delete'))}
									<Button variant="ghost" size="icon-sm" class="opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100" aria-label="Revoke key of {entry.owner.name || entry.prefix}" title="Revoke" onclick={() => revoke(entry)}><Trash2 /></Button>
								{/if}
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		</div>
	{:else if errors.length === 0}
		<div class="table-frame grid gap-px">{#each Array(5) as _, i (i)}<Skeleton class="h-14 rounded-none" />{/each}</div>
	{/if}
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[92svh] overflow-y-auto sm:max-w-2xl">
		{#if created}
			<Dialog.Header>
				<Dialog.Title>Key created</Dialog.Title>
				<Dialog.Description>
					Give it to {created.description.replace(/^galley:(user|app):/, '')}. It is shown only once: neither Typesense nor Galley can show it again.
				</Dialog.Description>
			</Dialog.Header>
			<div class="flex items-center gap-2">
				<Input readonly value={created.value} class="font-mono text-xs" onfocus={(e) => e.currentTarget.select()} />
				<Button variant="outline" size="icon" aria-label="Copy" onclick={() => copy(created?.value ?? '')}><Copy /></Button>
			</div>
			<Alert.Root>
				<TriangleAlert />
				<Alert.Description>
					{kind === 'user' ? 'They sign in to Galley with it. Ask them to keep it in a password manager.' : 'Store it in your secret manager.'}
				</Alert.Description>
			</Alert.Root>
			<Dialog.Footer><Button onclick={() => (open = false)}>Done</Button></Dialog.Footer>
		{:else}
			<Dialog.Header>
				<Dialog.Title>New key</Dialog.Title>
				<Dialog.Description>Pick a role, or set each permission in Advanced</Dialog.Description>
			</Dialog.Header>
			{#key formKey}
				<NewKeyForm clusters={creatable} {roles} current={page.params.cluster ?? ''} bind:kind oncancel={() => (open = false)} oncreated={onCreated} />
			{/key}
		{/if}
	</Dialog.Content>
</Dialog.Root>

{#if clusters.feature('scoped_keys')}<ScopedKeyDialog bind:open={scopedOpen} />{/if}
