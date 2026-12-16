<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { onDestroy, onMount } from 'svelte';
	import { setMode, userPrefersMode } from 'mode-watcher';
	import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
	import Check from '@lucide/svelte/icons/check';
	import Lock from '@lucide/svelte/icons/lock';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';
	import Monitor from '@lucide/svelte/icons/monitor';
	import LogOut from '@lucide/svelte/icons/log-out';
	import SearchIcon from '@lucide/svelte/icons/search';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import { api, ts } from '#lib/galley/api.js';
	import { clusters } from '#lib/galley/clusters.svelte.js';
	import { envStyles, galleyVersion } from '#lib/galley/format.js';
	import { ownerLabel } from '#lib/galley/access.js';
	import { navGroups, navHref, segmentLabel } from '#lib/galley/nav.js';
	import { palette } from '#lib/galley/palette.svelte.js';
	import Logo from '#lib/galley/Logo.svelte';
	import CommandPalette from '#lib/galley/CommandPalette.svelte';
	import SidebarAutoClose from '#lib/galley/SidebarAutoClose.svelte';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const clusterId = $derived(page.params.cluster ?? '');
	const current = $derived(clusters.get(clusterId));
	const base = $derived(`/c/${clusterId}`);
	const groups = $derived(navGroups(clusterId));
	const identity = $derived(clusters.session?.identity);
	const version = $derived(galleyVersion(clusters.session?.version));
	const role = $derived(current?.role ? (clusters.session?.roles.find((r) => r.id === current.role)?.label ?? current.role) : 'Custom');
	const initials = $derived(
		ownerLabel(identity)
			.split(/[\s@._-]+/)
			.filter(Boolean)
			.slice(0, 2)
			.map((w) => w[0]?.toUpperCase())
			.join('') || '?'
	);
	const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

	// Kept in the cookie the sidebar component writes, so it survives reloads.
	let sidebarOpen = $state(typeof document === 'undefined' || !document.cookie.includes('sidebar_state=false'));

	const crumbs = $derived.by(() => {
		const parts = page.url.pathname.slice(base.length).split('/').filter(Boolean);
		return parts.map((p, i) => {
			let raw = p;
			try {
				raw = decodeURIComponent(p);
			} catch {
				// A malformed escape stays as typed.
			}
			const label = i === 0 ? (segmentLabel(raw) ?? raw) : raw;
			return { label, href: `${base}/${parts.slice(0, i + 1).join('/')}`, mono: i > 0 };
		});
	});

	// Connection state, shown next to the cluster name.
	let healthy = $state<boolean | null>(null);
	let healthTimer: ReturnType<typeof setInterval> | undefined;

	async function checkHealth(id: string) {
		try {
			const h = await ts<{ ok: boolean }>(id, '/health');
			if (id === clusterId) healthy = h.ok;
		} catch {
			if (id === clusterId) healthy = false;
		}
	}

	$effect(() => {
		const id = clusterId;
		healthy = null;
		checkHealth(id);
		clearInterval(healthTimer);
		healthTimer = setInterval(() => checkHealth(id), 30_000);
	});

	onMount(() => {
		clusters.load().catch(() => {});
	});
	onDestroy(() => clearInterval(healthTimer));

	function isActive(segment: string): boolean {
		const href = segment ? `${base}/${segment}` : base;
		// The page or one below it: /search must not match /search-proxy.
		return segment ? page.url.pathname === href || page.url.pathname.startsWith(`${href}/`) : page.url.pathname === href;
	}

	async function logout() {
		await api('/api/logout', { method: 'POST' });
		clusters.reset();
		await goto('/login');
	}

	const healthLabel = $derived(healthy === null ? 'Checking connection' : healthy ? 'Connected' : 'Unreachable');
	const healthDot = $derived(healthy === null ? 'bg-faint' : healthy ? 'bg-success' : 'bg-destructive');
</script>

{#snippet clusterLabel()}
	<span class="relative flex size-4 shrink-0 items-center justify-center" aria-label={healthLabel}>
		<span class={cn('size-2 rounded-full', healthDot)}></span>
	</span>
	<span class="min-w-0 flex-1 truncate group-data-[collapsible=icon]:hidden">{current?.name ?? clusterId}</span>
	{#if current?.read_only}<Lock class="size-3! text-faint group-data-[collapsible=icon]:hidden" />{/if}
{/snippet}

<Sidebar.Provider bind:open={sidebarOpen}>
	<Sidebar.Root collapsible="icon">
		<Sidebar.Header class="gap-3">
			<div class="flex h-7 items-center gap-2.5 px-1 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:px-0">
				<Logo class="size-6 shrink-0" />
				<span class="truncate text-sm font-semibold tracking-tight group-data-[collapsible=icon]:hidden">Galley</span>
				<span class="ml-auto text-2xs text-faint group-data-[collapsible=icon]:hidden">Typesense</span>
			</div>

			<Sidebar.Menu>
				<Sidebar.MenuItem>
					{#if clusters.list.length > 1}
						<DropdownMenu.Root>
							<DropdownMenu.Trigger>
								{#snippet child({ props })}
									<Sidebar.MenuButton
										{...props}
										tooltipContent="{current?.name ?? clusterId} · {healthLabel}"
										class="h-9 border bg-field text-foreground hover:bg-hover data-open:bg-hover"
									>
										{@render clusterLabel()}
										<ChevronsUpDown class="size-3.5! text-faint group-data-[collapsible=icon]:hidden" />
									</Sidebar.MenuButton>
								{/snippet}
							</DropdownMenu.Trigger>
							<DropdownMenu.Content class="w-(--bits-dropdown-menu-anchor-width) min-w-60" align="start">
								<DropdownMenu.Label class="text-xs font-medium text-faint">Clusters</DropdownMenu.Label>
								{#each clusters.list as c (c.id)}
									<DropdownMenu.Item onSelect={() => goto(`/c/${c.id}`)}>
										<span class={cn('size-1.5 rounded-full', envStyles[c.env]?.dot)} title={c.env} aria-hidden="true"></span>
										<span class="flex-1 truncate">{c.name}<span class="sr-only"> ({c.env})</span></span>
										{#if c.read_only}<Lock class="size-3 text-faint" />{/if}
										<Check class={cn('size-3.5', c.id === clusterId ? 'text-primary' : 'invisible')} />
									</DropdownMenu.Item>
								{/each}
							</DropdownMenu.Content>
						</DropdownMenu.Root>
					{:else}
						<!-- A single cluster: nothing to switch to, so its name and health without a menu. A div, not a
						     button, so there is nothing to press; it still receives the hover for the collapsed tooltip. -->
						<Sidebar.MenuButton
							tooltipContent="{current?.name ?? clusterId} · {healthLabel}"
							class="h-9 cursor-default border bg-field text-foreground hover:bg-field"
						>
							{#snippet child({ props })}
								<div {...props}>{@render clusterLabel()}</div>
							{/snippet}
						</Sidebar.MenuButton>
					{/if}
				</Sidebar.MenuItem>
				<Sidebar.MenuItem>
					<Sidebar.MenuButton onclick={() => (palette.open = true)} tooltipContent="Search ({isMac ? '⌘' : 'Ctrl+'}K)">
						<SearchIcon />
						<span class="group-data-[collapsible=icon]:hidden">Search</span>
						<span class="ml-auto flex gap-0.5 group-data-[collapsible=icon]:hidden">
							<span class="kbd">{isMac ? '⌘' : 'Ctrl'}</span><span class="kbd">K</span>
						</span>
					</Sidebar.MenuButton>
				</Sidebar.MenuItem>
			</Sidebar.Menu>
		</Sidebar.Header>

		<Sidebar.Content class="gap-1 pt-1">
			{#each groups as group (group.label)}
				<Sidebar.Group>
					<Sidebar.GroupLabel>{group.label}</Sidebar.GroupLabel>
					<Sidebar.Menu>
						{#each group.items as item (item.segment)}
							<Sidebar.MenuItem>
								<Sidebar.MenuButton isActive={isActive(item.segment)} tooltipContent={item.label}>
									{#snippet child({ props })}
										<a href={navHref(clusterId, item)} aria-current={isActive(item.segment) ? 'page' : undefined} {...props}>
											<item.icon />
											<span>{item.label}</span>
										</a>
									{/snippet}
								</Sidebar.MenuButton>
							</Sidebar.MenuItem>
						{/each}
					</Sidebar.Menu>
				</Sidebar.Group>
			{/each}
		</Sidebar.Content>

		<Sidebar.Footer class="border-t border-sidebar-border">
			<Sidebar.Menu>
				<Sidebar.MenuItem>
					<DropdownMenu.Root>
						<DropdownMenu.Trigger>
							{#snippet child({ props })}
								<Sidebar.MenuButton {...props} size="lg" tooltipContent={ownerLabel(identity)} class="h-11 px-1.5 group-data-[collapsible=icon]:p-1.5!">
									<span class="flex size-6 shrink-0 items-center justify-center rounded-md bg-primary-soft text-2xs font-semibold text-primary">{initials}</span>
									<span class="grid min-w-0 flex-1 leading-tight group-data-[collapsible=icon]:hidden">
										<span class="truncate text-sm text-foreground">{ownerLabel(identity)}</span>
										<span class="truncate text-xs font-normal text-faint">{role}</span>
									</span>
									<ChevronsUpDown class="size-3.5! text-faint group-data-[collapsible=icon]:hidden" />
								</Sidebar.MenuButton>
							{/snippet}
						</DropdownMenu.Trigger>
						<DropdownMenu.Content side="top" align="start" class="w-(--bits-dropdown-menu-anchor-width) min-w-56">
							<DropdownMenu.Label class="grid gap-0.5 font-normal">
								<span class="truncate text-sm font-medium">{ownerLabel(identity)}</span>
								<span class="truncate text-xs text-faint">{role} on {current?.name ?? clusterId}</span>
							</DropdownMenu.Label>
							<DropdownMenu.Separator />
							<DropdownMenu.Label class="text-xs font-medium text-faint">Theme</DropdownMenu.Label>
							<DropdownMenu.RadioGroup value={userPrefersMode.current} onValueChange={(v) => setMode(v as 'dark' | 'light' | 'system')}>
								<DropdownMenu.RadioItem value="dark"><Moon /> Dark</DropdownMenu.RadioItem>
								<DropdownMenu.RadioItem value="light"><Sun /> Light</DropdownMenu.RadioItem>
								<DropdownMenu.RadioItem value="system"><Monitor /> System</DropdownMenu.RadioItem>
							</DropdownMenu.RadioGroup>
							<DropdownMenu.Separator />
							<DropdownMenu.Item onSelect={logout}><LogOut /> Sign out</DropdownMenu.Item>
						</DropdownMenu.Content>
					</DropdownMenu.Root>
				</Sidebar.MenuItem>
			</Sidebar.Menu>
			{#if version}
				<div class="truncate px-2 text-2xs text-faint group-data-[collapsible=icon]:hidden">{version}</div>
			{/if}
		</Sidebar.Footer>
		<Sidebar.Rail />
	</Sidebar.Root>

	<!-- Outside Sidebar.Root: on mobile its content only exists while the drawer is open. -->
	<SidebarAutoClose />
	<Sidebar.Inset class="min-w-0">
		<header class="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-background px-4">
			<Tooltip.Root>
				<Tooltip.Trigger>
					{#snippet child({ props })}
						<Sidebar.Trigger {...props} class="-ml-1 size-7 text-muted-foreground" />
					{/snippet}
				</Tooltip.Trigger>
				<Tooltip.Content side="bottom">Toggle sidebar <span class="kbd">{isMac ? '⌘' : 'Ctrl'}</span><span class="kbd">B</span></Tooltip.Content>
			</Tooltip.Root>
			<div class="mx-1 h-4 w-px bg-border"></div>
			<nav aria-label="Breadcrumb" class="flex min-w-0 items-center gap-1 text-sm">
				<a href={base} class={cn('shrink-0 rounded px-1 py-0.5 hover:text-foreground', crumbs.length ? 'text-muted-foreground' : 'font-medium text-foreground')}>
					{current?.name ?? clusterId}
				</a>
				{#each crumbs as crumb, i (crumb.href)}
					<ChevronRight class="size-3.5 shrink-0 text-faint" />
					<a
						href={crumb.href}
						aria-current={i === crumbs.length - 1 ? 'page' : undefined}
						class={cn(
							'truncate rounded px-1 py-0.5',
							crumb.mono && 'font-mono text-xs',
							i === crumbs.length - 1 ? 'font-medium text-foreground' : 'text-muted-foreground hover:text-foreground'
						)}
					>
						{crumb.label}
					</a>
				{/each}
			</nav>
			<div class="ml-auto flex items-center gap-2">
				{#if current?.read_only}
					<span class="inline-flex h-5 items-center gap-1 rounded-sm border px-1.5 text-2xs font-medium text-muted-foreground">
						<Lock class="size-3" /> Read-only
					</span>
				{/if}
			</div>
		</header>
		<!-- Sidebar.Inset is already the page's <main>: a second one inside would be a second main landmark. -->
		<div class="flex-1 px-4 py-6 md:px-6">
			{#key clusterId}
				{@render children()}
			{/key}
		</div>
	</Sidebar.Inset>
</Sidebar.Provider>

<CommandPalette cluster={clusterId} onlogout={logout} />
