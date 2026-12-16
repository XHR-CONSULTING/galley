import { describe, expect, it } from 'vitest';
import type { Collection, SearchHit } from './api';
import { classify, compact, fieldMap, fillTemplate, formatNumber, highlightOf, inSchema, isEmpty, markHtml, plain, toDate } from './record';

const collection = (fields: Collection['fields']): Collection => ({ name: 'c', num_documents: 0, created_at: 0, fields });
const hit = (highlight: unknown): SearchHit => ({ document: { id: '1' }, highlight: highlight as SearchHit['highlight'] });

// 2023-11-14T22:13:20Z
const SECONDS = 1700000000;
const MILLIS = SECONDS * 1000;

describe('classify', () => {
	it('classifies null and undefined as null', () => {
		expect(classify('a', null)).toBe('null');
		expect(classify('a', undefined)).toBe('null');
	});

	it('classifies booleans, arrays and objects', () => {
		expect(classify('a', false)).toBe('bool');
		expect(classify('a', [1])).toBe('array');
		expect(classify('a', { x: 1 })).toBe('object');
	});

	describe('numbers', () => {
		it('classifies a plain number as number', () => {
			expect(classify('price', 19.99)).toBe('number');
		});

		it('reads 0 and 1 as a flag when the name looks like one', () => {
			for (const key of ['is_active', 'has_stock', 'can_ship', 'show_price', 'enable_x', 'allow_y', 'promo_enabled', 'new_flag', 'IS_NEW'])
				expect(classify(key, 1), key).toBe('flag');
			expect(classify('is_active', 0)).toBe('flag');
		});

		it('does not read other numbers as flags', () => {
			expect(classify('is_active', 2)).toBe('number');
			expect(classify('island', 1)).toBe('number');
		});

		it('reads Unix seconds and milliseconds as a date when the name looks like one', () => {
			for (const key of ['date', 'created_at', 'updated_ts', 'release_date', 'start_time', 'last_timestamp', 'date_published', 'sale_date_end'])
				expect(classify(key, SECONDS), key).toBe('date');
			expect(classify('created_at', MILLIS)).toBe('date');
		});

		it('only reads dates between 2000 and 2100, leaving small figures alone', () => {
			expect(classify('created_at', 42)).toBe('number');
			expect(classify('created_at', 946684800)).toBe('date');
			expect(classify('created_at', 946684799)).toBe('number');
			expect(classify('created_at', 4102444800)).toBe('date');
		});

		it('does not read decimals as dates', () => {
			expect(classify('created_at', SECONDS + 0.5)).toBe('number');
		});

		it('does not read a timestamp as a date when the name does not look like one', () => {
			expect(classify('format', SECONDS)).toBe('number');
			expect(classify('stats', SECONDS)).toBe('number');
			expect(classify('views', SECONDS)).toBe('number');
		});
	});

	describe('strings', () => {
		it('reads http(s) links to images as images', () => {
			expect(classify('a', 'https://cdn.example.com/p/1.jpg')).toBe('image');
			expect(classify('a', 'http://cdn.example.com/p/1.WEBP?w=200&h=100')).toBe('image');
		});

		it('reads other http(s) links as URLs', () => {
			expect(classify('a', 'https://example.com/page')).toBe('url');
			expect(classify('a', 'https://example.com/1.jpg.html')).toBe('url');
		});

		it('reads text, links with spaces and other schemes as strings', () => {
			expect(classify('a', 'hello')).toBe('string');
			expect(classify('a', 'https://example.com/a b')).toBe('string');
			expect(classify('a', 'ftp://example.com/1.png')).toBe('string');
			expect(classify('a', '')).toBe('string');
		});
	});
});

describe('toDate', () => {
	it('reads Unix seconds', () => {
		expect(toDate(SECONDS).toISOString()).toBe('2023-11-14T22:13:20.000Z');
	});

	it('reads Unix milliseconds', () => {
		expect(toDate(MILLIS).toISOString()).toBe('2023-11-14T22:13:20.000Z');
	});
});

describe('isEmpty', () => {
	it('is true for null, undefined, empty strings, arrays and objects', () => {
		for (const v of [null, undefined, '', [], {}]) expect(isEmpty(v)).toBe(true);
	});

	it('is false for zero, false, blank strings and filled values', () => {
		for (const v of [0, false, ' ', [null], { a: undefined }]) expect(isEmpty(v)).toBe(false);
	});
});

describe('fieldMap', () => {
	it('maps schema fields by name, wildcard patterns left out', () => {
		const m = fieldMap(collection([{ name: 'title', type: 'string' }, { name: '.*_facet', type: 'auto' }, { name: 'prices.EUR', type: 'float' }]));
		expect([...m.keys()]).toEqual(['title', 'prices.EUR']);
	});

	it('is empty without a collection', () => {
		expect(fieldMap(null).size).toBe(0);
	});
});

describe('inSchema', () => {
	const fields = fieldMap(collection([{ name: 'title', type: 'string' }, { name: 'prices.EUR', type: 'float' }]));

	it('returns the field of a key in the schema', () => {
		expect(inSchema(fields, 'title')).toEqual({ name: 'title', type: 'string' });
	});

	it('returns nested for a key whose subfields are in the schema', () => {
		expect(inSchema(fields, 'prices')).toBe('nested');
	});

	it('returns undefined for other keys, prefixes without a dot included', () => {
		expect(inSchema(fields, 'tit')).toBeUndefined();
		expect(inSchema(fields, 'price')).toBeUndefined();
	});
});

describe('markHtml', () => {
	it('escapes HTML and keeps Typesense marks as styled marks', () => {
		expect(markHtml('<b>Fish</b> & <mark>chips</mark>')).toBe('&lt;b&gt;Fish&lt;/b&gt; &amp; <mark class="hl">chips</mark>');
	});

	it('does not let a script through', () => {
		expect(markHtml('<script>alert(1)</script>')).not.toContain('<script>');
	});

	it('escapes marks with attributes, which Typesense never sends', () => {
		expect(markHtml('<mark onclick="x">a</mark>')).toBe('&lt;mark onclick="x"&gt;a</mark>');
	});
});

describe('highlightOf', () => {
	it('returns the snippet of a matched string field', () => {
		expect(highlightOf(hit({ title: { snippet: '<mark>red</mark> shoe', matched_tokens: ['red'] } }), 'title')).toBe('<mark>red</mark> shoe');
	});

	it('returns undefined when the field did not match', () => {
		expect(highlightOf(hit({ title: { snippet: 'red shoe', matched_tokens: [] } }), 'title')).toBeUndefined();
		expect(highlightOf(hit({}), 'title')).toBeUndefined();
		expect(highlightOf(hit(undefined), 'title')).toBeUndefined();
		expect(highlightOf(null, 'title')).toBeUndefined();
	});

	it('returns one entry per element of a string[] field, undefined where the element did not match', () => {
		const h = hit({ tags: [{ snippet: 'a', matched_tokens: [] }, { snippet: '<mark>b</mark>', matched_tokens: ['b'] }, null] });
		expect(highlightOf(h, 'tags')).toEqual([undefined, '<mark>b</mark>', undefined]);
	});

	it('returns undefined when no element of a string[] field matched', () => {
		expect(highlightOf(hit({ tags: [{ snippet: 'a', matched_tokens: [] }] }), 'tags')).toBeUndefined();
	});
});

describe('fillTemplate', () => {
	const doc = { id: 'p 1', slug: 'red-shoe', image_url: 'https://cdn.example.com/1.jpg', path: '/img/1.jpg', brand: { name: 'A&B' }, empty: '' };

	it('is empty without a template', () => {
		expect(fillTemplate('', doc)).toBe('');
	});

	it('fills placeholders with URL-encoded values', () => {
		expect(fillTemplate('https://shop.example.com/p/{id}?b={brand.name}', doc)).toBe('https://shop.example.com/p/p%201?b=A%26B');
	});

	it('takes a single placeholder as a full URL, not encoded', () => {
		expect(fillTemplate('{image_url}', doc)).toBe('https://cdn.example.com/1.jpg');
		expect(fillTemplate(' {image_url} ', doc)).toBe('https://cdn.example.com/1.jpg');
	});

	it('refuses a single placeholder that is not an http(s) URL', () => {
		expect(fillTemplate('{path}', doc)).toBe('');
		expect(fillTemplate('{slug}', { slug: 'javascript:alert(1)' })).toBe('');
	});

	it('is empty when a value is missing, null or empty', () => {
		expect(fillTemplate('https://x/{nope}', doc)).toBe('');
		expect(fillTemplate('https://x/{empty}', doc)).toBe('');
		expect(fillTemplate('https://x/{a}', { a: null })).toBe('');
		expect(fillTemplate('{nope}', doc)).toBe('');
	});

	it('keeps 0 and false, which are values', () => {
		expect(fillTemplate('https://x/{n}/{b}', { n: 0, b: false })).toBe('https://x/0/false');
	});

	it('returns a template without placeholders as is', () => {
		expect(fillTemplate('https://x/', doc)).toBe('https://x/');
	});
});

describe('plain', () => {
	it('shows null and undefined as null', () => {
		expect(plain(null)).toBe('null');
		expect(plain(undefined)).toBe('null');
	});

	it('shows objects and arrays as JSON, other values as text', () => {
		expect(plain({ a: [1] })).toBe('{"a":[1]}');
		expect(plain([1, 'x'])).toBe('[1,"x"]');
		expect(plain(3.5)).toBe('3.5');
		expect(plain(true)).toBe('true');
	});
});

describe('formatNumber', () => {
	it('does not group numbers under 10,000, so years read as written', () => {
		expect(formatNumber(2022)).toBe('2022');
		expect(formatNumber(9999)).toBe('9999');
	});

	it('groups thousands from 10,000 up, negatives included', () => {
		expect(formatNumber(10000)).toBe('10,000');
		expect(formatNumber(-1234567)).toBe('-1,234,567');
	});

	it('keeps up to 6 decimals', () => {
		expect(formatNumber(0.1234567)).toBe('0.123457');
		expect(formatNumber(1.5)).toBe('1.5');
	});
});

describe('compact', () => {
	it('shows a dash for null and for an empty array', () => {
		expect(compact('a', null)).toBe('—');
		expect(compact('a', [])).toBe('—');
	});

	it('shows flags as yes or no', () => {
		expect(compact('is_new', 1)).toBe('yes');
		expect(compact('is_new', 0)).toBe('no');
	});

	it('shows dates as a medium date', () => {
		expect(compact('created_at', SECONDS)).toBe('Nov 14, 2023');
	});

	it('formats numbers', () => {
		expect(compact('price', 12345.5)).toBe('12,345.5');
	});

	it('shows the first three elements of an array and how many more there are', () => {
		expect(compact('tags', ['a', 'b'])).toBe('a, b');
		expect(compact('tags', ['a', 'b', 'c'])).toBe('a, b, c');
		expect(compact('tags', ['a', 'b', 'c', 'd', 'e'])).toBe('a, b, c +2');
	});

	it('shows objects inside arrays as {…}', () => {
		expect(compact('variants', [{ sku: 1 }, null, 2])).toBe('{…}, null, 2');
	});

	it('shows an object by its number of keys', () => {
		expect(compact('o', { a: 1, b: 2 })).toBe('{ 2 keys }');
	});

	it('shows booleans and strings as text', () => {
		expect(compact('a', true)).toBe('true');
		expect(compact('a', 'https://example.com')).toBe('https://example.com');
	});
});
