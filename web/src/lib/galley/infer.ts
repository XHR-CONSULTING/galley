import type { Field } from './api';
import { slug } from './format';

export type Doc = Record<string, unknown>;

/** Reads documents from a JSON array, JSON lines or CSV with a header row. Throws with a readable message. */
export function parseDocuments(text: string, fileName = ''): Doc[] {
	const trimmed = text.trim();
	if (!trimmed) return [];
	if (trimmed.startsWith('[')) {
		const v = JSON.parse(trimmed);
		if (!Array.isArray(v)) throw new Error('Expected an array of documents');
		return v.filter(isDoc);
	}
	if (trimmed.startsWith('{')) {
		// One document, possibly indented over several lines.
		try {
			const v = JSON.parse(trimmed);
			if (isDoc(v)) return [v];
		} catch {
			// JSON lines.
		}
		const docs: Doc[] = [];
		trimmed.split('\n').forEach((line, i) => {
			if (!line.trim()) return;
			try {
				const d = JSON.parse(line);
				if (isDoc(d)) docs.push(d);
			} catch {
				throw new Error(`Line ${i + 1} is not a JSON object`);
			}
		});
		return docs;
	}
	if (/\.(json|jsonl|ndjson)$/i.test(fileName)) throw new Error('Expected JSON objects');
	return parseCsv(trimmed);
}

function isDoc(v: unknown): v is Doc {
	return !!v && typeof v === 'object' && !Array.isArray(v);
}

/** CSV with a header row, comma or semicolon separated, double quotes escaping. Numbers and booleans are typed. */
function parseCsv(text: string): Doc[] {
	const firstLine = text.slice(0, text.indexOf('\n') >>> 0);
	const sep = (firstLine.match(/;/g)?.length ?? 0) > (firstLine.match(/,/g)?.length ?? 0) ? ';' : ',';
	const rows: string[][] = [];
	let row: string[] = [];
	let cell = '';
	let quoted = false;
	for (let i = 0; i < text.length; i++) {
		const c = text[i];
		if (quoted) {
			if (c === '"' && text[i + 1] === '"') {
				cell += '"';
				i++;
			} else if (c === '"') quoted = false;
			else cell += c;
		} else if (c === '"') quoted = true;
		else if (c === sep) {
			row.push(cell);
			cell = '';
		} else if (c === '\n' || c === '\r') {
			if (c === '\r' && text[i + 1] === '\n') i++;
			row.push(cell);
			rows.push(row);
			row = [];
			cell = '';
		} else cell += c;
	}
	row.push(cell);
	rows.push(row);
	const [header, ...data] = rows.filter((r) => r.some((x) => x.trim()));
	if (!header) return [];
	return data.map((r) => {
		const d: Doc = {};
		header.forEach((h, i) => {
			const v = (r[i] ?? '').trim();
			if (v !== '') d[h.trim()] = typed(v);
		});
		return d;
	});
}

function typed(v: string): unknown {
	if (v === 'true' || v === 'false') return v === 'true';
	// Leading zeros (zip codes, references) stay strings.
	if (/^-?(0|[1-9]\d*)(\.\d+)?$/.test(v) && v.length < 16) return Number(v);
	return v;
}

const INT32 = 2 ** 31;

function scalarType(v: unknown): string | null {
	if (typeof v === 'string') return 'string';
	if (typeof v === 'boolean') return 'bool';
	if (typeof v === 'number') return Number.isInteger(v) ? (Math.abs(v) >= INT32 ? 'int64' : 'int32') : 'float';
	if (isDoc(v)) return 'object';
	return null;
}

/** The type covering both: int32 + int64 = int64, any number + float = float, anything else mixed = string. */
function merge(a: string, b: string): string {
	if (a === b) return a;
	const nums = ['int32', 'int64', 'float'];
	if (nums.includes(a) && nums.includes(b)) return a === 'float' || b === 'float' ? 'float' : 'int64';
	return 'string';
}

/**
 * Fields guessed from sample documents: the type of each top-level key, optional when some documents lack it, and
 * facet for short strings repeated often, booleans and string arrays. Typesense's own id is left out.
 */
export function inferFields(docs: Doc[], sample = 2000): { fields: Field[]; nested: boolean } {
	const seen = new Map<string, { type: string; present: number; values: Set<string>; length: number; strings: number }>();
	const sampleDocs = docs.slice(0, sample);
	for (const d of sampleDocs) {
		for (const [k, v] of Object.entries(d)) {
			if (k === 'id' || v === null || v === undefined) continue;
			let t: string | null;
			if (Array.isArray(v)) {
				const inner = v.map(scalarType).filter((x): x is string => !!x);
				t = inner.length ? `${inner.reduce(merge)}[]` : null;
			} else t = scalarType(v);
			if (!t) continue;
			const s = seen.get(k) ?? { type: t, present: 0, values: new Set<string>(), length: 0, strings: 0 };
			s.type = s.present ? (s.type.endsWith('[]') === t.endsWith('[]') ? merge(s.type.replace('[]', ''), t.replace('[]', '')) + (t.endsWith('[]') ? '[]' : '') : 'string') : t;
			s.present++;
			if (typeof v === 'string') {
				if (s.values.size <= 500) s.values.add(v);
				s.length += v.length;
				s.strings++;
			}
			seen.set(k, s);
		}
	}
	let nested = false;
	const fields: Field[] = [];
	for (const [name, s] of seen) {
		if (s.type === 'object' || s.type === 'object[]') nested = true;
		const field: Field = { name, type: s.type };
		if (s.present < sampleDocs.length) field.optional = true;
		const repeated = s.strings > 0 && s.values.size <= 200 && s.values.size <= s.strings / 2 && s.length / s.strings < 40;
		if (s.type === 'bool' || s.type === 'string[]' || (s.type === 'string' && repeated)) field.facet = true;
		fields.push(field);
	}
	return { fields, nested };
}

/**
 * Documents ready to import into the schema the fields describe: Typesense wants id as a string, and refuses a number in
 * a string field (a CSV column mixing "01234" and 75001), so each value is converted to its field's type.
 */
export function forImport(docs: Doc[], fields: Field[] = []): string {
	const types = new Map(fields.map((f) => [f.name, f.type]));
	const convert = (v: unknown, type: string | undefined): unknown => {
		if (type === undefined || v === null) return v;
		if (type.endsWith('[]')) return Array.isArray(v) ? v.map((x) => convert(x, type.slice(0, -2))) : v;
		if (type === 'string' && (typeof v === 'number' || typeof v === 'boolean')) return String(v);
		if ((type === 'float' || type.startsWith('int')) && typeof v === 'string' && v.trim() !== '' && !isNaN(Number(v))) return Number(v);
		return v;
	};
	return docs
		.map((d) => {
			const out: Doc = {};
			for (const [k, v] of Object.entries(d)) out[k] = k === 'id' ? (v == null ? undefined : String(v)) : convert(v, types.get(k));
			return JSON.stringify(out);
		})
		.join('\n');
}

/** A collection name from a file name: "Products 2026.csv" -> "products_2026". */
export function nameFromFile(fileName: string): string {
	return slug(fileName.replace(/\.[^.]+$/, ''), '_', 'collection');
}
