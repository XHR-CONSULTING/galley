<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { ModeWatcher } from 'mode-watcher';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import ConfirmHost from '#lib/galley/ConfirmHost.svelte';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>Galley</title>
</svelte:head>

<ModeWatcher defaultMode="dark" />
<Toaster position="bottom-right" />
<ConfirmHost />
<Tooltip.Provider delayDuration={200}>
	{@render children()}
</Tooltip.Provider>
