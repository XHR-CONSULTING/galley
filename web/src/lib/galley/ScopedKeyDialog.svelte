<script lang="ts" module>
	/**
	 * A Typesense scoped search key: the parent key's HMAC-SHA256 of the embedded parameters, the parent's first four
	 * characters and the parameters, base64-encoded. Typesense checks it against the parent key, so it never needs to be
	 * stored anywhere.
	 */
	export async function scopedKey(parentKey: string, params: Record<string, unknown>): Promise<string> {
		const json = JSON.stringify(params);
		const enc = new TextEncoder();
		const key = await crypto.subtle.importKey('raw', enc.encode(parentKey), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
		const mac = new Uint8Array(await crypto.subtle.sign('HMAC', key, enc.encode(json)));
		const digest = btoa(String.fromCharCode(...mac));
		return btoa(unescape(encodeURIComponent(digest + parentKey.slice(0, 4) + json)));
	}
</script>

<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Copy from '@lucide/svelte/icons/copy';
	import ShieldCheck from '@lucide/svelte/icons/shield-check';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { errorMessage } from './api';

	let { open = $bindable(false) }: { open: boolean } = $props();

	let parent = $state('');
	let filterBy = $state('');
	let expires = $state('');
	let limitHits = $state('');
	let limitMulti = $state('');
	let extra = $state('{}');
	let result = $state('');

	const extraParsed = $derived.by((): { value: Record<string, unknown> | null; error: string } => {
		if (!extra.trim()) return { value: {}, error: '' };
		try {
			const v = JSON.parse(extra);
			if (!v || typeof v !== 'object' || Array.isArray(v)) return { value: null, error: 'An object is expected, such as {"exclude_fields": "price"}' };
			return { value: v, error: '' };
		} catch (e) {
			return { value: null, error: errorMessage(e) };
		}
	});

	const params = $derived.by(() => {
		const p: Record<string, unknown> = { ...(extraParsed.value ?? {}) };
		if (filterBy.trim()) p.filter_by = filterBy.trim();
		if (expires) p.expires_at = Math.floor(new Date(expires).getTime() / 1000);
		if (limitHits) p.limit_hits = Number(limitHits);
		if (limitMulti) p.limit_multi_searches = Number(limitMulti);
		return p;
	});

	$effect(() => {
		if (!open) {
			// The parent key is never kept once the dialog closes.
			parent = '';
			result = '';
		}
	});

	async function generate(event: SubmitEvent) {
		event.preventDefault();
		result = await scopedKey(parent.trim(), params);
	}

	async function copy() {
		await navigator.clipboard.writeText(result);
		toast.success('Scoped key copied');
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="max-h-[92svh] overflow-y-auto sm:max-w-lg">
		<Dialog.Header>
			<Dialog.Title>Scoped search key</Dialog.Title>
			<Dialog.Description>
				A key derived from a search key, carrying search parameters applied to every search made with it: a filter per tenant, a cap on hits, an expiry. Deleting the parent key invalidates it.
			</Dialog.Description>
		</Dialog.Header>
		<Alert.Root>
			<ShieldCheck />
			<Alert.Description>Generated in your browser: the parent key is not sent to Galley or Typesense, and is forgotten when this dialog closes.</Alert.Description>
		</Alert.Root>
		<form class="grid gap-4" onsubmit={generate}>
			<div class="grid gap-2">
				<Label for="sk-parent">Parent search key</Label>
				<Input id="sk-parent" type="password" bind:value={parent} required autocomplete="off" class="font-mono text-xs" />
				<p class="text-xs text-faint">A key allowing only documents:search, on the collections the scoped key may search.</p>
			</div>
			<div class="grid gap-2">
				<Label for="sk-filter">Filter <span class="font-mono text-xs font-normal text-faint">filter_by</span></Label>
				<Input id="sk-filter" bind:value={filterBy} placeholder="tenant_id:=42" class="font-mono text-xs" />
				<p class="text-xs text-faint">Combined with AND with the filter the client sends: it cannot be removed.</p>
			</div>
			<div class="grid gap-4 sm:grid-cols-3">
				<div class="grid gap-2">
					<Label for="sk-expires">Expires</Label>
					<Input id="sk-expires" type="datetime-local" bind:value={expires} />
				</div>
				<div class="grid gap-2">
					<Label for="sk-hits">Max hits</Label>
					<Input id="sk-hits" type="number" min="1" bind:value={limitHits} placeholder="none" />
				</div>
				<div class="grid gap-2">
					<Label for="sk-multi">Max multi-searches</Label>
					<Input id="sk-multi" type="number" min="1" bind:value={limitMulti} placeholder="none" />
				</div>
			</div>
			<div class="grid gap-2">
				<Label for="sk-extra">Other search parameters <span class="font-normal text-faint">· JSON</span></Label>
				<Textarea id="sk-extra" bind:value={extra} rows={3} class="font-mono text-xs" />
				{#if extraParsed.error}<p class="text-xs text-destructive">{extraParsed.error}</p>{/if}
			</div>
			<pre class="overflow-x-auto rounded-md border bg-muted/40 p-2 font-mono text-xs">{JSON.stringify(params)}</pre>
			{#if result}
				<div class="flex items-center gap-2">
					<Input readonly value={result} class="font-mono text-xs" onfocus={(e) => e.currentTarget.select()} />
					<Button type="button" variant="outline" size="icon" aria-label="Copy" onclick={copy}><Copy /></Button>
				</div>
			{/if}
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>Close</Button>
				<Button type="submit" disabled={!parent.trim() || !!extraParsed.error}>Generate</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
