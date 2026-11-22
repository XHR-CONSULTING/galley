import type { Collection, Field, SearchHit } from './api';

/** How a record value is displayed. */
export type ValueKind = 'null' | 'bool' | 'flag' | 'number' | 'date' | 'string' | 'url' | 'image' | 'array' | 'object';

const IMAGE_URL = /^https?:\/\/\S+\.(?:png|jpe?g|webp|gif|avif|svg)(?:\?\S*)?$/i;
const URL = /^https?:\/\/\S+$/i;
const FLAG_NAME = /^(?:is|has|can|show|enable|enabled|allow)_|_(?:enabled|flag)$/i;
const DATE_NAME = /(?:^|_)(?:date|at|ts|time|timestamp)$|_date_|^date/i;
// Unix seconds between 2000 and 2100: wide enough for real dates, narrow enough to leave prices alone.
const MIN_TS = 946684800;
const MAX_TS = 4102444800;

export function classify(key: string, value: unknown): ValueKind {
	if (value === null || value === undefined) return 'null';
	if (typeof value === 'boolean') return 'bool';
	if (typeof value === 'number') {
		if (FLAG_NAME.test(key) && (value === 0 || value === 1)) return 'flag';
		if (DATE_NAME.test(key) && Number.isInteger(value)) {
			const seconds = value > MAX_TS ? value / 1000 : value;
			if (seconds >= MIN_TS && seconds <= MAX_TS) return 'date';
		}
		return 'number';
	}
	if (typeof value === 'string') {
		if (IMAGE_URL.test(value)) return 'image';
		if (URL.test(value)) return 'url';
		return 'string';
	}
	if (Array.isArray(value)) return 'array';
	return 'object';
}

/** Unix seconds or milliseconds to a Date. */
export function toDate(value: number): Date {
	return new Date(value > MAX_TS ? value : value * 1000);
}

export function isEmpty(value: unknown): boolean {
	return (
		value === null ||
		value === undefined ||
		value === '' ||
		(Array.isArray(value) && value.length === 0) ||
		(typeof value === 'object' && !Array.isArray(value) && Object.keys(value as object).length === 0)
	);
}

/** Schema fields by name, including the flattened names of nested fields ("currency_prices.EUR"). */
export function fieldMap(collection: Collection | null): Map<string, Field> {
	return new Map((collection?.fields ?? []).filter((f) => !f.name.includes('*')).map((f) => [f.name, f]));
}

/** Whether a key, or any field nested under it, is in the schema. */
export function inSchema(fields: Map<string, Field>, key: string): Field | 'nested' | undefined {
	const field = fields.get(key);
	if (field) return field;
	for (const name of fields.keys()) if (name.startsWith(`${key}.`)) return 'nested';
	return undefined;
}

const escape = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

/** Escapes a Typesense snippet and turns its <mark> tags back into styled marks. */
export function markHtml(snippet: string): string {
	return escape(snippet)
		.replace(/&lt;mark&gt;/g, '<mark class="hl">')
		.replace(/&lt;\/mark&gt;/g, '</mark>');
}

type Highlight = { snippet?: string; matched_tokens?: unknown[] };

/**
 * The highlighted snippets Typesense returned for a field: one string for a
 * string field, one entry per element for a string[] field (undefined where
 * the element did not match). Undefined when nothing matched.
 */
export function highlightOf(hit: SearchHit | null | undefined, key: string): string | (string | undefined)[] | undefined {
	const h = hit?.highlight?.[key] as unknown;
	if (!h) return undefined;
	if (Array.isArray(h)) {
		const parts = (h as Highlight[]).map((x) => (x?.matched_tokens?.length ? x.snippet : undefined));
		return parts.some(Boolean) ? parts : undefined;
	}
	const one = h as Highlight;
	return one.matched_tokens?.length ? one.snippet : undefined;
}

function valueAt(doc: Record<string, unknown>, path: string): unknown {
	return path.split('.').reduce<unknown>((o, k) => (o && typeof o === 'object' ? (o as Record<string, unknown>)[k] : undefined), doc);
}

/**
 * Fills {field} placeholders in a URL template from a record. A template that
 * is a single placeholder, such as {image_url}, takes the field as a full http(s)
 * URL; inside a longer template values are URL-encoded. Empty when a value is missing.
 */
export function fillTemplate(template: string, doc: Record<string, unknown>): string {
	if (!template) return '';
	const whole = template.trim().match(/^\{([^}]+)\}$/);
	if (whole) {
		const value = String(valueAt(doc, whole[1]) ?? '');
		return /^https?:\/\//i.test(value) ? value : '';
	}
	let missing = false;
	const url = template.replace(/\{([^}]+)\}/g, (_, key: string) => {
		const value = valueAt(doc, key);
		if (value === undefined || value === null || value === '') missing = true;
		return encodeURIComponent(String(value ?? ''));
	});
	return missing ? '' : url;
}

/** Display text of a primitive value, for cards and copy. */
export function plain(value: unknown): string {
	if (value === null || value === undefined) return 'null';
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
}

const grouped = new Intl.NumberFormat('en', { maximumFractionDigits: 6 });
const ungrouped = new Intl.NumberFormat('en', { maximumFractionDigits: 6, useGrouping: false });

/** Groups thousands only from 10,000 up, so years and small codes read as written (2022, not 2,022). */
export function formatNumber(n: number): string {
	return (Math.abs(n) >= 10000 ? grouped : ungrouped).format(n);
}

/** One-line text of a value, for result cards. */
export function compact(key: string, value: unknown): string {
	switch (classify(key, value)) {
		case 'null':
			return '—';
		case 'flag':
			return value === 1 ? 'yes' : 'no';
		case 'date':
			return toDate(value as number).toLocaleDateString('en', { dateStyle: 'medium' });
		case 'number':
			return formatNumber(value as number);
		case 'array': {
			const items = value as unknown[];
			if (items.length === 0) return '—';
			const head = items.slice(0, 3).map((v) => (v !== null && typeof v === 'object' ? '{…}' : String(v)));
			return items.length > 3 ? `${head.join(', ')} +${items.length - 3}` : head.join(', ');
		}
		case 'object':
			return `{ ${Object.keys(value as object).length} keys }`;
		default:
			return String(value);
	}
}
