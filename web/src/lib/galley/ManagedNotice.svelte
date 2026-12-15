<script lang="ts">
	import Workflow from '@lucide/svelte/icons/workflow';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import type { ManagedResource } from './api';
	import { clusters } from './clusters.svelte';

	let { cluster, resource }: { cluster: string; resource: ManagedResource } = $props();

	const warning = $derived(clusters.managedWarning(cluster, resource));
</script>

{#if warning}
	<Alert.Root variant="warning">
		<Workflow />
		<Alert.Title>Managed outside Galley</Alert.Title>
		<Alert.Description>{warning}</Alert.Description>
	</Alert.Root>
{/if}
