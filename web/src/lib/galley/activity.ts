import type { ActivityEntry } from './api';

export type ActivityKind = 'login' | 'create' | 'change' | 'delete';

export function kindOf(e: ActivityEntry): ActivityKind {
	if (e.method === 'LOGIN') return 'login';
	if (e.method === 'DELETE') return 'delete';
	if (e.method === 'POST' && !e.path.endsWith('/flush')) return 'create';
	return 'change';
}

function parseBody(e: ActivityEntry): Record<string, unknown> | null {
	if (!e.body || e.truncated) return null;
	try {
		const v = JSON.parse(e.body);
		return v && typeof v === 'object' && !Array.isArray(v) ? v : null;
	} catch {
		return null;
	}
}

function param(e: ActivityEntry, name: string): string {
	return new URLSearchParams(e.query ?? '').get(name) ?? '';
}

/** A sentence telling what a write did, from its method, path and body. Falls back to "METHOD path". */
export function describe(e: ActivityEntry): string {
	if (e.method === 'LOGIN') return 'Signed in';
	const seg = e.path.split('/').filter(Boolean).map(decodeURIComponent);
	const body = parseBody(e);
	const name = (v: unknown) => (typeof v === 'string' && v ? v : '');
	const [root, a, b, c] = seg;
	const del = e.method === 'DELETE';

	switch (root) {
		case 'collections':
			if (!a) return `Created collection ${name(body?.name)}`.trim();
			if (b === 'documents') {
				if (c === 'import') return `Imported documents into ${a}${param(e, 'action') ? ` (${param(e, 'action')})` : ''}`;
				if (!c && del) return `Deleted the documents of ${a} matching ${param(e, 'filter_by')}`;
				if (!c) return `Added a document to ${a}`;
				return del ? `Deleted document ${c} from ${a}` : `Edited document ${c} in ${a}`;
			}
			if (del) return `Deleted collection ${a}`;
			return `Changed collection ${a}`;
		case 'aliases':
			return del ? `Deleted alias ${a}` : `Pointed alias ${a} at ${name(body?.collection_name) || '…'}`;
		case 'synonym_sets':
		case 'curation_sets': {
			const what = root === 'synonym_sets' ? 'synonym' : 'curation';
			const item = what === 'synonym' ? 'synonym' : 'curation rule';
			if (b === 'items' && c) return del ? `Deleted ${item} ${c} from ${a}` : `Saved ${item} ${c} in ${a}`;
			return `${del ? 'Deleted' : 'Saved'} ${what} set ${a}`;
		}
		case 'presets':
			return `${del ? 'Deleted' : 'Saved'} preset ${a}`;
		case 'stopwords':
			return `${del ? 'Deleted' : 'Saved'} stopwords ${a}`;
		case 'analytics':
			if (a === 'flush') return 'Flushed the analytics events';
			if (a === 'rules') return del ? `Deleted analytics rule ${b}` : `${e.method === 'POST' ? 'Created' : 'Saved'} analytics rule ${b ?? name(body?.name)}`.trim();
			break;
		case 'stemming':
			if (b === 'import') return `Imported stemming dictionary ${param(e, 'id')}`;
			if (del) return `Deleted stemming dictionary ${b}`;
			break;
		case 'keys':
			if (del) return `Revoked key ${a}`;
			return `Created key ${name(body?.description)}`.trim();
	}
	return `${e.method} ${e.path}`;
}

/** The body as pretty JSON when it parses, else as sent. */
export function prettyBody(e: ActivityEntry): string {
	if (!e.body) return '';
	try {
		return JSON.stringify(JSON.parse(e.body), null, 2);
	} catch {
		return e.body;
	}
}
