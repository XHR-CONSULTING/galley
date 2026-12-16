import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Collection } from './api';
import { FIELD_TYPES, baseName, cleanField, collectionHref, copyName, deleteCollection, schemaOf } from './collections';

// deleteCollection asks for confirmation through the confirm dialog store; only its arguments are checked here.
const confirmDelete = vi.hoisted(() => vi.fn((..._args: unknown[]) => Promise.resolve(true)));
vi.mock('./confirm.svelte', () => ({ confirmDelete }));

const collection = (extra: Partial<Collection> = {}): Collection => ({
	name: 'products',
	num_documents: 12345,
	created_at: 0,
	fields: [],
	...extra
});

describe('collectionHref', () => {
	it('links to a collection of a cluster', () => {
		expect(collectionHref('prod', 'products')).toBe('/c/prod/collections/products');
	});

	it('encodes the collection name', () => {
		expect(collectionHref('prod', 'a b/c')).toBe('/c/prod/collections/a%20b%2Fc');
	});

	it('opens a tab', () => {
		expect(collectionHref('prod', 'products', 'schema')).toBe('/c/prod/collections/products?tab=schema');
	});
});

describe('FIELD_TYPES', () => {
	it('offers each scalar type with its array form', () => {
		for (const t of ['string', 'int32', 'int64', 'float', 'bool', 'geopoint', 'object']) {
			expect(FIELD_TYPES).toContain(t);
			expect(FIELD_TYPES).toContain(`${t}[]`);
		}
	});
});

describe('cleanField', () => {
	it('drops the options Typesense sets to their default on every field', () => {
		const f = {
			name: 'title',
			type: 'string',
			facet: false,
			index: true,
			infix: false,
			optional: false,
			locale: '',
			stem: false,
			stem_dictionary: '',
			store: true,
			truncate_len: 100,
			sort: false
		};
		expect(cleanField(f)).toEqual({ name: 'title', type: 'string', sort: false });
	});

	it('keeps options that differ from the default', () => {
		const f = { name: 'title', type: 'string', facet: true, index: false, locale: 'fr', truncate_len: 50 };
		expect(cleanField(f)).toEqual(f);
	});
});

describe('schemaOf', () => {
	it('copies the fields under a new name', () => {
		const c = collection({ fields: [{ name: 'title', type: 'string', facet: false, optional: true }] });
		expect(schemaOf(c, 'products_copy')).toEqual({ name: 'products_copy', fields: [{ name: 'title', type: 'string', optional: true }] });
	});

	it('copies the collection options that are set', () => {
		const c = collection({
			default_sorting_field: 'rank',
			enable_nested_fields: true,
			token_separators: ['-'],
			symbols_to_index: ['+'],
			synonym_sets: ['brands'],
			curation_sets: ['promos'],
			metadata: { owner: 'search' }
		});
		expect(schemaOf(c, 'x')).toEqual({
			name: 'x',
			fields: [],
			default_sorting_field: 'rank',
			enable_nested_fields: true,
			token_separators: ['-'],
			symbols_to_index: ['+'],
			synonym_sets: ['brands'],
			curation_sets: ['promos'],
			metadata: { owner: 'search' }
		});
	});

	it('leaves out empty or false options, and the document count', () => {
		const c = collection({
			default_sorting_field: '',
			enable_nested_fields: false,
			token_separators: [],
			symbols_to_index: [],
			synonym_sets: [],
			curation_sets: [],
			metadata: {}
		});
		expect(schemaOf(c, 'x')).toEqual({ name: 'x', fields: [] });
	});
});

describe('baseName', () => {
	it('drops a timestamp suffix of 10 digits or more', () => {
		expect(baseName('products_fr_20261121221528680')).toBe('products_fr');
		expect(baseName('products_1700000000')).toBe('products');
	});

	it('keeps shorter numbers, which are part of the name', () => {
		expect(baseName('products_2026')).toBe('products_2026');
		expect(baseName('products')).toBe('products');
	});
});

describe('copyName', () => {
	afterEach(() => {
		vi.useRealTimers();
	});

	const at = (iso: string, base: string) => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(iso));
		return copyName(base);
	};

	it('appends a UTC timestamp to the second', () => {
		expect(at('2026-11-21T12:00:05.123Z', 'products')).toBe('products_20261121120005');
	});

	it('replaces the timestamp of a name that already has one', () => {
		expect(at('2026-11-21T12:00:05Z', 'products_20250101000000')).toBe('products_20261121120005');
		expect(at('2026-11-21T12:00:05Z', 'products_fr_20261121221528680')).toBe('products_fr_20261121120005');
	});

	it('keeps shorter numbers in the name', () => {
		expect(at('2026-11-21T12:00:05Z', 'products_2026')).toBe('products_2026_20261121120005');
	});
});

describe('deleteCollection', () => {
	afterEach(() => {
		confirmDelete.mockClear();
	});

	it('asks to type the name, then deletes the collection by its encoded path', async () => {
		expect(await deleteCollection('prod', collection({ name: 'a b' }), [])).toBe(true);
		expect(confirmDelete).toHaveBeenCalledWith(
			'prod',
			'/collections/a%20b',
			{
				title: 'Delete collection a b?',
				description: '12,345 documents are deleted for good.',
				confirmLabel: 'Delete collection',
				typeToConfirm: 'a b'
			},
			'Collection a b deleted'
		);
	});

	it('warns that searches on its aliases will fail', async () => {
		await deleteCollection('prod', collection(), ['shop', 'shop_fr']);
		const options = confirmDelete.mock.calls[0][2] as { description: string };
		expect(options.description).toBe('Alias shop, shop_fr points to it: every search on it will fail. 12,345 documents are deleted for good.');
	});
});
