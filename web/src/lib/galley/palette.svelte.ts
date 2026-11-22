/** Open state of the command palette, shared by its triggers (sidebar, ⌘K). */
export const palette = $state({ open: false });

/** Whether a key event comes from a field where typing must not trigger shortcuts. */
export function isTyping(event: KeyboardEvent): boolean {
	const t = event.target as HTMLElement | null;
	return !!t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName) || !!t.closest('.cm-editor'));
}
