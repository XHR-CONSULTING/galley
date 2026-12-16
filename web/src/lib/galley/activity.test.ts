import { describe, expect, it } from 'vitest';
import type { ActivityEntry } from './api';
import { describe as describeEntry, kindOf, prettyBody } from './activity';

const entry = (method: ActivityEntry['method'], path: string, extra: Partial<ActivityEntry> = {}): ActivityEntry => ({
	t: 0,
	who: 'ada@example.com',
	method,
	path,
	status: 200,
	duration_ms: 1,
	...extra
});
const body = (v: unknown) => ({ body: JSON.stringify(v) });

describe('kindOf', () => {
	it('tells sign-ins, creations, changes and deletions apart', () => {
		expect(kindOf(entry('LOGIN', ''))).toBe('login');
		expect(kindOf(entry('POST', '/collections'))).toBe('create');
		expect(kindOf(entry('PUT', '/aliases/shop'))).toBe('change');
		expect(kindOf(entry('PATCH', '/collections/products'))).toBe('change');
		expect(kindOf(entry('DELETE', '/collections/products'))).toBe('delete');
	});

	it('counts flushing the analytics events as a change, not a creation', () => {
		expect(kindOf(entry('POST', '/analytics/flush'))).toBe('change');
	});
});

describe('describe', () => {
	it('describes a sign-in', () => {
		expect(describeEntry(entry('LOGIN', ''))).toBe('Signed in');
	});

	describe('collections', () => {
		it('names a created collection from the body', () => {
			expect(describeEntry(entry('POST', '/collections', body({ name: 'products' })))).toBe('Created collection products');
		});

		it('does not name a created collection when the body is missing, truncated or not an object', () => {
			expect(describeEntry(entry('POST', '/collections'))).toBe('Created collection');
			expect(describeEntry(entry('POST', '/collections', { body: '{"name":"prod', truncated: true }))).toBe('Created collection');
			expect(describeEntry(entry('POST', '/collections', { body: '["products"]' }))).toBe('Created collection');
			expect(describeEntry(entry('POST', '/collections', { body: 'not json' }))).toBe('Created collection');
		});

		it('describes changing and deleting a collection', () => {
			expect(describeEntry(entry('PATCH', '/collections/products'))).toBe('Changed collection products');
			expect(describeEntry(entry('DELETE', '/collections/products'))).toBe('Deleted collection products');
		});

		it('decodes names from the path', () => {
			expect(describeEntry(entry('DELETE', '/collections/my%20products'))).toBe('Deleted collection my products');
		});
	});

	describe('documents', () => {
		it('describes an import, with its action when given', () => {
			expect(describeEntry(entry('POST', '/collections/products/documents/import', { query: 'action=upsert' }))).toBe(
				'Imported documents into products (upsert)'
			);
			expect(describeEntry(entry('POST', '/collections/products/documents/import'))).toBe('Imported documents into products');
		});

		it('describes a delete by filter', () => {
			expect(describeEntry(entry('DELETE', '/collections/products/documents', { query: 'filter_by=price%3A%3E100' }))).toBe(
				'Deleted the documents of products matching price:>100'
			);
		});

		it('describes adding, editing and deleting one document', () => {
			expect(describeEntry(entry('POST', '/collections/products/documents'))).toBe('Added a document to products');
			expect(describeEntry(entry('PATCH', '/collections/products/documents/42'))).toBe('Edited document 42 in products');
			expect(describeEntry(entry('DELETE', '/collections/products/documents/42'))).toBe('Deleted document 42 from products');
		});
	});

	describe('aliases', () => {
		it('names the collection an alias now points at', () => {
			expect(describeEntry(entry('PUT', '/aliases/shop', body({ collection_name: 'products_2' })))).toBe('Pointed alias shop at products_2');
		});

		it('uses an ellipsis when the target is unknown', () => {
			expect(describeEntry(entry('PUT', '/aliases/shop'))).toBe('Pointed alias shop at …');
		});

		it('describes deleting an alias', () => {
			expect(describeEntry(entry('DELETE', '/aliases/shop'))).toBe('Deleted alias shop');
		});
	});

	describe('synonyms and curations', () => {
		it('describes saving and deleting a set', () => {
			expect(describeEntry(entry('PUT', '/synonym_sets/brands'))).toBe('Saved synonym set brands');
			expect(describeEntry(entry('DELETE', '/curation_sets/promos'))).toBe('Deleted curation set promos');
		});

		it('describes saving and deleting an item of a set', () => {
			expect(describeEntry(entry('PUT', '/synonym_sets/brands/items/tv'))).toBe('Saved synonym tv in brands');
			expect(describeEntry(entry('DELETE', '/synonym_sets/brands/items/tv'))).toBe('Deleted synonym tv from brands');
			expect(describeEntry(entry('PUT', '/curation_sets/promos/items/xmas'))).toBe('Saved curation rule xmas in promos');
			expect(describeEntry(entry('DELETE', '/curation_sets/promos/items/xmas'))).toBe('Deleted curation rule xmas from promos');
		});
	});

	describe('other resources', () => {
		it('describes presets and stopwords', () => {
			expect(describeEntry(entry('PUT', '/presets/listing'))).toBe('Saved preset listing');
			expect(describeEntry(entry('DELETE', '/presets/listing'))).toBe('Deleted preset listing');
			expect(describeEntry(entry('PUT', '/stopwords/common'))).toBe('Saved stopwords common');
			expect(describeEntry(entry('DELETE', '/stopwords/common'))).toBe('Deleted stopwords common');
		});

		it('describes analytics rules and flushing events', () => {
			expect(describeEntry(entry('POST', '/analytics/flush'))).toBe('Flushed the analytics events');
			expect(describeEntry(entry('POST', '/analytics/rules', body({ name: 'popular' })))).toBe('Created analytics rule popular');
			expect(describeEntry(entry('PUT', '/analytics/rules/popular'))).toBe('Saved analytics rule popular');
			expect(describeEntry(entry('DELETE', '/analytics/rules/popular'))).toBe('Deleted analytics rule popular');
		});

		it('describes stemming dictionaries', () => {
			expect(describeEntry(entry('POST', '/stemming/dictionaries/import', { query: 'id=plurals' }))).toBe('Imported stemming dictionary plurals');
			expect(describeEntry(entry('DELETE', '/stemming/dictionaries/plurals'))).toBe('Deleted stemming dictionary plurals');
		});

		it('describes creating and revoking keys', () => {
			expect(describeEntry(entry('POST', '/keys', body({ description: 'galley:user:ada@example.com' })))).toBe(
				'Created key galley:user:ada@example.com'
			);
			expect(describeEntry(entry('POST', '/keys'))).toBe('Created key');
			expect(describeEntry(entry('DELETE', '/keys/12'))).toBe('Revoked key 12');
		});
	});

	it('falls back to the method and path for anything else', () => {
		expect(describeEntry(entry('POST', '/analytics/events'))).toBe('POST /analytics/events');
		expect(describeEntry(entry('PUT', '/stemming/dictionaries/x'))).toBe('PUT /stemming/dictionaries/x');
		expect(describeEntry(entry('POST', '/something/else'))).toBe('POST /something/else');
	});

	// The server logs the escaped path (internal/server: r.URL.EscapedPath()), so a % in a name arrives as %25.
	it('decodes an escaped percent sign in a name', () => {
		expect(describeEntry(entry('DELETE', '/collections/100%25'))).toBe('Deleted collection 100%');
	});
});

describe('prettyBody', () => {
	it('indents a JSON body', () => {
		expect(prettyBody(entry('POST', '/x', { body: '{"a":[1]}' }))).toBe('{\n  "a": [\n    1\n  ]\n}');
	});

	it('returns a body that is not JSON as sent, truncated JSON included', () => {
		expect(prettyBody(entry('POST', '/x', { body: '{"a":1}\n{"a":2}' }))).toBe('{"a":1}\n{"a":2}');
		expect(prettyBody(entry('POST', '/x', { body: '{"a":', truncated: true }))).toBe('{"a":');
	});

	it('is empty without a body', () => {
		expect(prettyBody(entry('DELETE', '/x'))).toBe('');
	});
});
