<script lang="ts">
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { confirmer } from './confirm.svelte.js';

	let typed = $state('');

	const pending = $derived(confirmer.pending);
	const blocked = $derived(!!pending?.typeToConfirm && typed.trim() !== pending.typeToConfirm);

	$effect(() => {
		if (pending) typed = '';
	});
</script>

<AlertDialog.Root open={pending !== null} onOpenChange={(open) => !open && confirmer.close(false)}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{pending?.title}</AlertDialog.Title>
			{#if pending?.description}
				<AlertDialog.Description>{pending.description}</AlertDialog.Description>
			{/if}
		</AlertDialog.Header>
		{#if pending?.typeToConfirm}
			<div class="grid gap-2 text-sm">
				<p>Type <code class="rounded bg-muted px-1 py-0.5 font-mono text-xs">{pending.typeToConfirm}</code> to confirm.</p>
				<Input bind:value={typed} autocomplete="off" spellcheck={false} class="font-mono" />
			</div>
		{/if}
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class={buttonVariants({ variant: pending?.destructive ? 'destructive' : 'default' })}
				disabled={blocked}
				onclick={() => confirmer.close(true)}
			>
				{pending?.confirmLabel ?? 'Confirm'}
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
