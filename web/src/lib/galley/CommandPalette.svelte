<script lang="ts">
	import { goto } from '$app/navigation';
	import { setMode } from 'mode-watcher';
	import Database from '@lucide/svelte/icons/database';
	import Link2 from '@lucide/svelte/icons/link-2';
	import Server from '@lucide/svelte/icons/server';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';
	import Monitor from '@lucide/svelte/icons/monitor';
	import LogOut from '@lucide/svelte/icons/log-out';
	import * as Command from '#lib/components/ui/command/index.js';
	import { ts, type Alias, type Collection } from './api';
	import { clusters } from './clusters.svelte';
	import { navGroups, navHref, type NavItem } from './nav';
	import { isTyping, palette } from './palette.svelte';
	import { envStyles } from './format';
	import { cn } from '#lib/utils.js';

	let { cluster, onlogout }: { cluster: string; onlogout: () => void } = $props();

	let collections = $state<Collection[]>([]);
	let aliases = $state<Alias[]>([]);
	let loadedFor = '';

	const groups = $derived(navGroups(clusters.can(cluster, 'keys:list'), clusters.can(cluster, 'stats.json:list'), clusters.get(cluster)?.search_proxy));
	const items = $derived(groups.flatMap((g) => g.items));
	const aliasOf = $derived(new Map(aliases.map((a) => [a.collection_name, a.name])));

	// Collections are fetched when the palette opens, once per cluster.
	$effect(() => {
		if (!palette.open || loadedFor === cluster) return;
		loadedFor = cluster;
		Promise.all([ts<Collection[]>(cluster, '/collections'), ts<{ aliases: Alias[] }>(cluster, '/aliases')])
			.then(([c, a]) => {
				collections = c.sort((x, y) => x.name.localeCompare(y.name));
				aliases = a.aliases;
			})
			.catch(() => (loadedFor = ''));
	});

	function run(action: () => unknown) {
		palette.open = false;
		action();
	}

	// "g" then a key jumps to a page, as listed in the palette.
	let pendingG = 0;

	function onkeydown(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
			e.preventDefault();
			palette.open = !palette.open;
			return;
		}
		if (palette.open || e.metaKey || e.ctrlKey || e.altKey || isTyping(e)) return;
		if (e.key === 'g') {
			pendingG = Date.now();
			return;
		}
		if (Date.now() - pendingG < 1000) {
			const item = items.find((i) => i.key === e.key);
			pendingG = 0;
			if (item) {
				e.preventDefault();
				goto(navHref(cluster, item));
			}
		}
	}
</script>

<svelte:window {onkeydown} />

{#snippet navItem(item: NavItem)}
	<Command.Item value="go {item.label}" keywords={['go', 'page']} onSelect={() => run(() => goto(navHref(cluster, item)))}>
		<item.icon />
		<span>{item.label}</span>
		<Command.Shortcut><span class="kbd">G</span> <span class="kbd">{item.key.toUpperCase()}</span></Command.Shortcut>
	</Command.Item>
{/snippet}

<Command.Dialog bind:open={palette.open} title="Command palette" description="Jump to a page or a collection, or run an action" class="sm:max-w-xl">
	<Command.Input placeholder="Search pages, collections, actions…" />
	<Command.List class="max-h-[min(60vh,26rem)] p-1">
		<Command.Empty class="text-muted-foreground">Nothing matches.</Command.Empty>

		<Command.Group heading="Pages">
			{#each items as item (item.segment)}
				{@render navItem(item)}
			{/each}
		</Command.Group>

		{#if collections.length}
			<Command.Group heading="Collections">
				{#each collections as c (c.name)}
					{@const alias = aliasOf.get(c.name)}
					<Command.Item
						value="collection {c.name}"
						keywords={alias ? [alias] : []}
						onSelect={() => run(() => goto(`/c/${cluster}/collections/${encodeURIComponent(c.name)}`))}
					>
						<Database />
						<span class="truncate font-mono text-xs">{c.name}</span>
						{#if alias}<span class="inline-flex items-center gap-1 text-xs text-faint"><Link2 class="size-3" />{alias}</span>{/if}
						<Command.Shortcut class="tracking-normal text-faint tabular-nums">{c.num_documents.toLocaleString('en')}</Command.Shortcut>
					</Command.Item>
				{/each}
			</Command.Group>
		{/if}

		{#if clusters.list.length > 1}
			<Command.Group heading="Clusters">
				{#each clusters.list as c (c.id)}
					<Command.Item value="cluster {c.name}" keywords={[c.env, 'switch']} onSelect={() => run(() => goto(`/c/${c.id}`))}>
						<Server />
						<span>{c.name}</span>
						<Command.Shortcut class="inline-flex items-center gap-1.5 tracking-normal text-faint">
							<span class={cn('size-1.5 rounded-full', envStyles[c.env]?.dot)}></span>{c.env}
						</Command.Shortcut>
					</Command.Item>
				{/each}
			</Command.Group>
		{/if}

		<Command.Group heading="Preferences">
			<Command.Item value="theme dark" keywords={['appearance', 'mode']} onSelect={() => run(() => setMode('dark'))}><Moon /> Dark theme</Command.Item>
			<Command.Item value="theme light" keywords={['appearance', 'mode']} onSelect={() => run(() => setMode('light'))}><Sun /> Light theme</Command.Item>
			<Command.Item value="theme system" keywords={['appearance', 'mode']} onSelect={() => run(() => setMode('system'))}><Monitor /> System theme</Command.Item>
			<Command.Item value="sign out" keywords={['logout']} onSelect={() => run(onlogout)}><LogOut /> Sign out</Command.Item>
		</Command.Group>
	</Command.List>
	<div class="flex items-center gap-4 border-t px-3 py-2 text-xs text-faint">
		<span class="inline-flex items-center gap-1.5"><span class="kbd">↑</span><span class="kbd">↓</span> navigate</span>
		<span class="inline-flex items-center gap-1.5"><span class="kbd">↵</span> open</span>
		<span class="inline-flex items-center gap-1.5"><span class="kbd">esc</span> close</span>
	</div>
</Command.Dialog>
