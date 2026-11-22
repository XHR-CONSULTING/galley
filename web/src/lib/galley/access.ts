import type { Owner } from './api';

/** Whether an action list grants an action such as "collections:list". Mirrors internal/access in Go. */
export function allows(actions: string[], want: string): boolean {
	const i = want.lastIndexOf(':');
	const resource = i >= 0 ? want.slice(0, i) : want;
	return actions.some((a) => a === '*' || a === want || a === `${resource}:*`);
}

/** Reads the owner from a key description: "galley:user:<email>" or "galley:app:<name>". Mirrors internal/access in Go. */
export function parseDescription(description = ''): Owner {
	const match = /^galley:(user|app):(.+)$/.exec(description);
	return match ? { kind: match[1] as 'user' | 'app', name: match[2] } : { kind: 'unknown', name: description };
}

export function ownerLabel(owner: Owner | undefined): string {
	if (!owner) return '';
	if (owner.kind === 'instance') return 'Instance key';
	return owner.name || 'Unnamed key';
}
