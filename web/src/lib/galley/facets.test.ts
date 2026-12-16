import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Collection, FacetCount, SearchResult } from './api';
import { disjunctiveCounts, facetClause, facetFields, searchableFields, withOwnCounts } from './facets';

// The only network call goes through ts(); the rest of api.ts is types.
const ts = vi.hoisted(() => vi.fn());
vi.mock('./api', () => ({ ts }));

const collection = (fields: Collection['fields']): Collection => ({ name: 'products', num_documents: 0, created_at: 0, fields });
const facet = (field_name: string, ...values: [string, number][]): FacetCount => ({
	field_name,
	counts: values.map(([value, count]) => ({ value, count }))
});
const result = (facet_counts?: FacetCount[]): SearchResult => ({ found: 0, out_of: 0, page: 1, search_time_ms: 0, hits: [], facet_counts });

describe('facetFields', () => {
	it('lists the facet fields, wildcard patterns left out', () => {
		const c = collection([
			{ name: 'brand', type: 'string', facet: true },
			{ name: 'title', type: 'string' },
			{ name: 'in_stock', type: 'bool', facet: true },
			{ name: '.*_facet', type: 'string', facet: true }
		]);
		expect(facetFields(c)).toEqual(['brand', 'in_stock']);
	});
});

describe('searchableFields', () => {
	it('lists indexed string and string[] fields', () => {
		const c = collection([
			{ name: 'title', type: 'string' },
			{ name: 'tags', type: 'string[]' },
			{ name: 'price', type: 'float' },
			{ name: 'secret', type: 'string', index: false },
			{ name: '.*', type: 'string' },
			{ name: 'auto', type: 'string*' }
		]);
		expect(searchableFields(c)).toEqual(['title', 'tags']);
	});
});

describe('facetClause', () => {
	it('is empty without a selection', () => {
		expect(facetClause({})).toBe('');
		expect(facetClause({ brand: [] })).toBe('');
	});

	it('matches any of the selected values of a field, quoted with backticks', () => {
		expect(facetClause({ brand: ['Acme', 'Globex'] })).toBe('brand:=[`Acme`,`Globex`]');
	});

	it('combines fields with &&', () => {
		expect(facetClause({ brand: ['Acme'], color: ['red'] })).toBe('brand:=[`Acme`] && color:=[`red`]');
	});

	it('leaves out the field given as except, for its own counts', () => {
		expect(facetClause({ brand: ['Acme'], color: ['red'] }, 'brand')).toBe('color:=[`red`]');
	});

	it('removes backticks from values so they cannot break out of the quotes', () => {
		expect(facetClause({ name: ['a`] || x:=[`b'] })).toBe('name:=[`a] || x:=[b`]');
	});

	it('keeps commas, spaces and brackets inside the quotes', () => {
		expect(facetClause({ size: ['10, 12 [EU]'] })).toBe('size:=[`10, 12 [EU]`]');
	});
});

describe('disjunctiveCounts', () => {
	beforeEach(() => {
		ts.mockReset();
	});

	const params = (except: string) => new URLSearchParams({ q: 'shoe', filter_by: `except ${except}` });

	it('makes no request when nothing is selected', async () => {
		const out = await disjunctiveCounts('prod', 'products', { brand: [] }, params);
		expect(out.size).toBe(0);
		expect(ts).not.toHaveBeenCalled();
	});

	it('sends one search per selected field, each without its own selection and without hits', async () => {
		ts.mockResolvedValue({ results: [result([facet('brand', ['Acme', 3])]), result([facet('color', ['red', 2])])] });
		await disjunctiveCounts('prod', 'products', { brand: ['Acme'], size: [], color: ['red'] }, params);

		expect(ts).toHaveBeenCalledOnce();
		const [cluster, path, init] = ts.mock.calls[0];
		expect(cluster).toBe('prod');
		expect(path).toBe('/multi_search');
		expect(init.method).toBe('POST');
		expect(JSON.parse(init.body)).toEqual({
			searches: [
				{ q: 'shoe', filter_by: 'except brand', collection: 'products', facet_by: 'brand', per_page: 0, page: 1 },
				{ q: 'shoe', filter_by: 'except color', collection: 'products', facet_by: 'color', per_page: 0, page: 1 }
			]
		});
	});

	it('maps each field to the counts of its own search', async () => {
		const brand = facet('brand', ['Acme', 3], ['Globex', 5]);
		const color = facet('color', ['red', 2]);
		ts.mockResolvedValue({ results: [result([brand]), result([color])] });
		const out = await disjunctiveCounts('prod', 'products', { brand: ['Acme'], color: ['red'] }, params);
		expect(out).toEqual(
			new Map([
				['brand', brand],
				['color', color]
			])
		);
	});

	it('skips a field whose search returned no counts for it', async () => {
		ts.mockResolvedValue({ results: [result(), result([facet('other')])] });
		const out = await disjunctiveCounts('prod', 'products', { brand: ['Acme'], color: ['red'] }, params);
		expect(out.size).toBe(0);
	});

	it('lets a request error through', async () => {
		ts.mockRejectedValue(new Error('boom'));
		await expect(disjunctiveCounts('prod', 'products', { brand: ['Acme'] }, params)).rejects.toThrow('boom');
	});
});

describe('withOwnCounts', () => {
	it('replaces the counts of the selected facets and keeps the others', () => {
		const r = result([facet('brand', ['Acme', 3]), facet('color', ['red', 1])]);
		const own = new Map([['brand', facet('brand', ['Acme', 3], ['Globex', 5])]]);
		expect(withOwnCounts(r, own).facet_counts).toEqual([facet('brand', ['Acme', 3], ['Globex', 5]), facet('color', ['red', 1])]);
	});

	it('changes the result in place and returns it', () => {
		const r = result([facet('brand')]);
		expect(withOwnCounts(r, new Map())).toBe(r);
	});

	it('leaves a result without facet counts alone', () => {
		const r = result();
		expect(withOwnCounts(r, new Map([['brand', facet('brand')]])).facet_counts).toBeUndefined();
	});
});
