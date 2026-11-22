<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { EditorView, basicSetup } from 'codemirror';
	import { json, jsonParseLinter } from '@codemirror/lang-json';
	import { linter, lintGutter } from '@codemirror/lint';
	import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
	import { tags } from '@lezer/highlight';
	import { cn } from '#lib/utils.js';

	let {
		value = $bindable(''),
		class: className = '',
		readonly = false
	}: { value?: string; class?: string; readonly?: boolean } = $props();

	let host: HTMLDivElement;
	let view: EditorView | undefined;

	const theme = EditorView.theme({
		'&': { fontSize: '12.5px', backgroundColor: 'transparent', color: 'var(--foreground)', height: '100%' },
		'.cm-content': { fontFamily: 'var(--font-mono)', caretColor: 'var(--primary)', padding: '8px 0' },
		'.cm-gutters': { backgroundColor: 'transparent', border: 'none', color: 'var(--faint)', fontFamily: 'var(--font-mono)' },
		'.cm-activeLine': { backgroundColor: 'color-mix(in oklab, var(--hover) 45%, transparent)' },
		'.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--muted-foreground)' },
		'.cm-foldPlaceholder': { backgroundColor: 'var(--muted)', border: '1px solid var(--border)', color: 'var(--muted-foreground)' },
		'.cm-matchingBracket, &.cm-focused .cm-matchingBracket': { backgroundColor: 'var(--highlight)', outline: 'none' },
		'.cm-searchMatch': { backgroundColor: 'var(--highlight)' },
		'.cm-panels': { backgroundColor: 'var(--card)', color: 'var(--foreground)', borderColor: 'var(--border)' },
		'&.cm-focused': { outline: 'none' },
		'.cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection': {
			backgroundColor: 'var(--highlight) !important'
		},
		'.cm-cursor': { borderLeftColor: 'var(--primary)' },
		'.cm-tooltip': { backgroundColor: 'var(--popover)', color: 'var(--popover-foreground)', border: '1px solid var(--border)', borderRadius: '6px', boxShadow: 'var(--elevation-md)' },
		'.cm-scroller': { overflow: 'auto' }
	});

	// Same palette as JsonView, from the syntax tokens.
	const highlight = HighlightStyle.define([
		{ tag: tags.propertyName, color: 'var(--syntax-key)' },
		{ tag: tags.string, color: 'var(--syntax-string)' },
		{ tag: tags.number, color: 'var(--syntax-number)' },
		{ tag: [tags.bool, tags.null], color: 'var(--syntax-keyword)' },
		{ tag: [tags.separator, tags.squareBracket, tags.brace], color: 'var(--muted-foreground)' }
	]);

	onMount(() => {
		view = new EditorView({
			parent: host,
			doc: value,
			extensions: [
				basicSetup,
				json(),
				linter(jsonParseLinter()),
				lintGutter(),
				theme,
				syntaxHighlighting(highlight),
				EditorView.editable.of(!readonly),
				EditorView.lineWrapping,
				EditorView.updateListener.of((u) => {
					if (u.docChanged) value = u.state.doc.toString();
				})
			]
		});
	});

	$effect(() => {
		if (view && value !== view.state.doc.toString()) {
			view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } });
		}
	});

	onDestroy(() => view?.destroy());
</script>

<div bind:this={host} class={cn('overflow-hidden rounded-md border bg-background', className)}></div>
