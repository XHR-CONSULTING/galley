import { describe, expect, it } from 'vitest';
import type { Field } from './api';
import { forImport, inferFields, nameFromFile, parseDocuments } from './infer';

const lines = (s: string) => s.split('\n').map((l) => JSON.parse(l));

describe('parseDocuments', () => {
	describe('empty input', () => {
		it('returns no documents for an empty or blank text', () => {
			expect(parseDocuments('')).toEqual([]);
			expect(parseDocuments('  \n\t\n ')).toEqual([]);
		});
	});

	describe('JSON array', () => {
		it('reads an array of objects', () => {
			expect(parseDocuments('[{"a":1},{"b":"x"}]')).toEqual([{ a: 1 }, { b: 'x' }]);
		});

		it('keeps only the objects of the array, dropping scalars, nulls and nested arrays', () => {
			expect(parseDocuments('[{"a":1}, 2, "x", null, [1], {"b":2}]')).toEqual([{ a: 1 }, { b: 2 }]);
		});

		it('ignores the whitespace around the array', () => {
			expect(parseDocuments('\n\n  [{"a":1}]  \n')).toEqual([{ a: 1 }]);
		});

		it('throws on a malformed array', () => {
			expect(() => parseDocuments('[{"a":1},')).toThrow();
		});
	});

	describe('single JSON object', () => {
		it('reads one object indented over several lines', () => {
			expect(parseDocuments('{\n  "a": 1,\n  "nested": {"b": [1, 2]}\n}')).toEqual([{ a: 1, nested: { b: [1, 2] } }]);
		});
	});

	describe('JSON lines', () => {
		it('reads one object per line', () => {
			expect(parseDocuments('{"a":1}\n{"a":2}\n{"a":3}')).toEqual([{ a: 1 }, { a: 2 }, { a: 3 }]);
		});

		it('skips blank lines', () => {
			expect(parseDocuments('{"a":1}\n\n   \n{"a":2}\n')).toEqual([{ a: 1 }, { a: 2 }]);
		});

		it('drops lines that are valid JSON but not objects', () => {
			expect(parseDocuments('{"a":1}\n42\n[1,2]\n{"a":2}')).toEqual([{ a: 1 }, { a: 2 }]);
		});

		it('names the 1-based line number of a malformed line', () => {
			expect(() => parseDocuments('{"a":1}\n{"a":2}\n{"a":')).toThrow('Line 3 is not a JSON object');
		});

		it('counts blank lines in the reported line number', () => {
			expect(() => parseDocuments('{"a":1}\n\nnot json')).toThrow('Line 3 is not a JSON object');
		});
	});

	describe('file name', () => {
		it.each(['data.json', 'data.jsonl', 'DATA.NDJSON'])('refuses text that is not JSON in a %s file', (name) => {
			expect(() => parseDocuments('a,b\n1,2', name)).toThrow('Expected JSON objects');
		});

		it('reads the same text as CSV when the file name is not JSON', () => {
			expect(parseDocuments('a,b\n1,2', 'data.csv')).toEqual([{ a: 1, b: 2 }]);
			expect(parseDocuments('a,b\n1,2')).toEqual([{ a: 1, b: 2 }]);
		});
	});

	describe('CSV', () => {
		it('uses the first row as the header', () => {
			expect(parseDocuments('name,city\nAda,London\nGrace,New York')).toEqual([
				{ name: 'Ada', city: 'London' },
				{ name: 'Grace', city: 'New York' }
			]);
		});

		it('returns no documents for a header without rows', () => {
			expect(parseDocuments('name,city')).toEqual([]);
			expect(parseDocuments('name,city\n')).toEqual([]);
		});

		it('detects a semicolon separator when the header has more semicolons than commas', () => {
			expect(parseDocuments('name;price\nWidget, large;9.5')).toEqual([{ name: 'Widget, large', price: 9.5 }]);
		});

		it('keeps the comma separator when commas outnumber semicolons in the header', () => {
			expect(parseDocuments('a,b,c;d\n1,2,3;4')).toEqual([{ a: 1, b: 2, 'c;d': '3;4' }]);
		});

		it('reads quoted fields containing the separator, newlines and escaped quotes', () => {
			const csv = 'id,text\n1,"Hello, world"\n2,"two\nlines"\n3,"say ""hi"""';
			expect(parseDocuments(csv)).toEqual([
				{ id: 1, text: 'Hello, world' },
				{ id: 2, text: 'two\nlines' },
				{ id: 3, text: 'say "hi"' }
			]);
		});

		it('accepts Windows line endings', () => {
			expect(parseDocuments('a,b\r\n1,2\r\n3,4\r\n')).toEqual([
				{ a: 1, b: 2 },
				{ a: 3, b: 4 }
			]);
		});

		it('skips blank rows', () => {
			expect(parseDocuments('a,b\n1,2\n\n , \n3,4')).toEqual([
				{ a: 1, b: 2 },
				{ a: 3, b: 4 }
			]);
		});

		it('trims header names and values', () => {
			expect(parseDocuments(' a , b \n  x  , y ')).toEqual([{ a: 'x', b: 'y' }]);
		});

		it('leaves empty and missing cells out of the document', () => {
			expect(parseDocuments('a,b,c\n1,,3\n4')).toEqual([{ a: 1, c: 3 }, { a: 4 }]);
		});

		it('ignores cells beyond the header', () => {
			expect(parseDocuments('a\n1,2,3')).toEqual([{ a: 1 }]);
		});

		describe('typing of values', () => {
			const value = (v: string) => parseDocuments(`v\n${v}`)[0].v;

			it('turns integers and decimals into numbers', () => {
				expect(value('42')).toBe(42);
				expect(value('-7')).toBe(-7);
				expect(value('0')).toBe(0);
				expect(value('3.14')).toBe(3.14);
				expect(value('-0.5')).toBe(-0.5);
			});

			it('turns true and false into booleans, case-sensitively', () => {
				expect(value('true')).toBe(true);
				expect(value('false')).toBe(false);
				expect(value('TRUE')).toBe('TRUE');
			});

			it('keeps numbers with leading zeros as strings (zip codes, references)', () => {
				expect(value('01234')).toBe('01234');
				expect(value('007')).toBe('007');
			});

			it('keeps numbers of 16 characters or more as strings, beyond what a double holds exactly', () => {
				expect(value('123456789012345')).toBe(123456789012345);
				expect(value('1234567890123456')).toBe('1234567890123456');
			});

			it('keeps other number notations as strings', () => {
				for (const v of ['1e5', '.5', '5.', '+3', '0x1F', '1 000', 'NaN', 'Infinity']) expect(value(v)).toBe(v);
			});

			it('keeps dates as strings', () => {
				expect(value('2026-12-16')).toBe('2026-12-16');
				expect(value('2026-12-16T10:00:00Z')).toBe('2026-12-16T10:00:00Z');
			});

			it('keeps a quoted number typed as a number: quotes only group characters', () => {
				expect(value('"42"')).toBe(42);
			});
		});
	});
});

describe('inferFields', () => {
	const fieldsOf = (docs: Record<string, unknown>[]) => inferFields(docs).fields;
	const field = (docs: Record<string, unknown>[], name: string) => fieldsOf(docs).find((f) => f.name === name);

	it('returns nothing for no documents', () => {
		expect(inferFields([])).toEqual({ fields: [], nested: false });
	});

	it('types scalars: string, bool, int32, int64 and float', () => {
		const doc = { s: 'x', b: true, i: 1, big: 2 ** 31, neg: -(2 ** 31), f: 1.5 };
		expect(fieldsOf([doc])).toEqual([
			{ name: 's', type: 'string' },
			{ name: 'b', type: 'bool', facet: true },
			{ name: 'i', type: 'int32' },
			{ name: 'big', type: 'int64' },
			{ name: 'neg', type: 'int64' },
			{ name: 'f', type: 'float' }
		]);
	});

	it('uses int32 up to 2^31 - 1', () => {
		expect(field([{ n: 2 ** 31 - 1 }], 'n')?.type).toBe('int32');
	});

	it('leaves out the id field, which Typesense manages', () => {
		expect(fieldsOf([{ id: '1', name: 'a' }]).map((f) => f.name)).toEqual(['name']);
	});

	it('keeps fields in the order they are first seen', () => {
		expect(fieldsOf([{ b: 1 }, { a: 1, b: 2, c: 3 }]).map((f) => f.name)).toEqual(['b', 'a', 'c']);
	});

	describe('merging types across documents', () => {
		it('widens int32 and int64 to int64', () => {
			expect(field([{ n: 1 }, { n: 2 ** 40 }], 'n')?.type).toBe('int64');
		});

		it('widens any integer mixed with a float to float', () => {
			expect(field([{ n: 1 }, { n: 1.5 }], 'n')?.type).toBe('float');
			expect(field([{ n: 2 ** 40 }, { n: 0.5 }], 'n')?.type).toBe('float');
		});

		it('falls back to string when other types are mixed', () => {
			expect(field([{ v: 1 }, { v: 'one' }], 'v')?.type).toBe('string');
			expect(field([{ v: true }, { v: 1 }], 'v')?.type).toBe('string');
		});

		it('falls back to string when a field is an array in some documents and a scalar in others', () => {
			expect(field([{ v: ['a'] }, { v: 'a' }], 'v')?.type).toBe('string');
			expect(field([{ v: 'a' }, { v: ['a'] }], 'v')?.type).toBe('string');
		});

		it('merges the element types of arrays across documents', () => {
			expect(field([{ v: [1] }, { v: [1.5] }], 'v')?.type).toBe('float[]');
		});
	});

	describe('nulls and missing values', () => {
		it('marks a field optional when some documents lack it', () => {
			expect(field([{ a: 1, b: 1 }, { a: 2 }], 'b')).toEqual({ name: 'b', type: 'int32', optional: true });
		});

		it('treats null as missing: it neither types the field nor counts as present', () => {
			expect(field([{ a: null }, { a: 3 }], 'a')).toEqual({ name: 'a', type: 'int32', optional: true });
		});

		it('leaves out a field that is null everywhere', () => {
			expect(fieldsOf([{ a: null }, { a: null }])).toEqual([]);
		});
	});

	describe('arrays', () => {
		it('types arrays by their elements', () => {
			expect(field([{ v: ['a', 'b'] }], 'v')?.type).toBe('string[]');
			expect(field([{ v: [1, 2] }], 'v')?.type).toBe('int32[]');
			expect(field([{ v: [1, 2.5] }], 'v')?.type).toBe('float[]');
			expect(field([{ v: [true] }], 'v')?.type).toBe('bool[]');
		});

		it('turns an array mixing strings and numbers into string[]', () => {
			expect(field([{ v: ['a', 1] }], 'v')?.type).toBe('string[]');
		});

		it('ignores null elements when typing an array', () => {
			expect(field([{ v: [null, 1] }], 'v')?.type).toBe('int32[]');
		});

		it('leaves out an empty array, which tells nothing about its type', () => {
			expect(fieldsOf([{ v: [] }])).toEqual([]);
		});

		it('takes the type from a later document when the first one has an empty array, and marks it optional', () => {
			expect(field([{ v: [] }, { v: ['a'] }], 'v')).toEqual({ name: 'v', type: 'string[]', facet: true, optional: true });
		});
	});

	describe('nested objects', () => {
		it('types objects and arrays of objects, and reports the schema as nested', () => {
			const r = inferFields([{ o: { a: 1 }, list: [{ a: 1 }] }]);
			expect(r.fields).toEqual([
				{ name: 'o', type: 'object' },
				{ name: 'list', type: 'object[]' }
			]);
			expect(r.nested).toBe(true);
		});

		it('does not report flat documents as nested', () => {
			expect(inferFields([{ a: 1, b: ['x'] }]).nested).toBe(false);
		});
	});

	describe('facets', () => {
		it('makes booleans and string arrays facets', () => {
			expect(field([{ v: false }], 'v')?.facet).toBe(true);
			expect(field([{ v: ['a'] }], 'v')?.facet).toBe(true);
		});

		it('makes a short string repeated often a facet', () => {
			const docs = ['red', 'blue', 'red', 'blue', 'red', 'blue'].map((color) => ({ color }));
			expect(field(docs, 'color')?.facet).toBe(true);
		});

		it('does not make a string facet when every value is distinct', () => {
			const docs = ['a', 'b', 'c', 'd'].map((name) => ({ name }));
			expect(field(docs, 'name')?.facet).toBeUndefined();
		});

		it('makes a string facet when there are at most half as many distinct values as documents', () => {
			expect(field([{ v: 'a' }, { v: 'a' }, { v: 'b' }, { v: 'b' }], 'v')?.facet).toBe(true);
			expect(field([{ v: 'a' }, { v: 'a' }, { v: 'b' }, { v: 'c' }], 'v')?.facet).toBeUndefined();
		});

		it('does not make long repeated strings facets (40 characters on average or more)', () => {
			const long = 'x'.repeat(40);
			expect(field([{ v: long }, { v: long }], 'v')?.facet).toBeUndefined();
			const short = 'x'.repeat(39);
			expect(field([{ v: short }, { v: short }], 'v')?.facet).toBe(true);
		});

		it('does not make a string facet when it has more than 200 distinct values', () => {
			const docs = Array.from({ length: 1000 }, (_, i) => ({ v: `v${i % 201}` }));
			expect(field(docs, 'v')?.facet).toBeUndefined();
			const fewer = Array.from({ length: 1000 }, (_, i) => ({ v: `v${i % 200}` }));
			expect(field(fewer, 'v')?.facet).toBe(true);
		});

		it('never makes numbers facets', () => {
			expect(field([{ v: 1 }, { v: 1 }, { v: 1 }], 'v')?.facet).toBeUndefined();
		});
	});

	describe('sample', () => {
		it('looks only at the first documents of the sample', () => {
			const docs = [{ a: 1 }, { a: 2 }, { a: 'late', b: 1 }];
			expect(inferFields(docs, 2).fields).toEqual([{ name: 'a', type: 'int32' }]);
		});

		it('judges optional fields against the sample, not every document', () => {
			const docs = [{ a: 1 }, { a: 2 }, {}];
			expect(inferFields(docs, 2).fields[0].optional).toBeUndefined();
		});
	});

	it('infers a schema from a parsed CSV where a column mixes zip codes and numbers', () => {
		const docs = parseDocuments('city,zip,price\nParis,75001,9.5\nLyon,01234,10');
		expect(inferFields(docs).fields).toEqual([
			{ name: 'city', type: 'string' },
			{ name: 'zip', type: 'string' },
			{ name: 'price', type: 'float' }
		]);
	});
});

describe('forImport', () => {
	it('writes one JSON document per line', () => {
		expect(lines(forImport([{ a: 1 }, { a: 2 }]))).toEqual([{ a: 1 }, { a: 2 }]);
	});

	it('returns an empty string for no documents', () => {
		expect(forImport([])).toBe('');
	});

	it('turns the id into a string, as Typesense requires', () => {
		expect(lines(forImport([{ id: 7 }, { id: 'x' }]))).toEqual([{ id: '7' }, { id: 'x' }]);
	});

	it('leaves out an undefined id so Typesense generates one', () => {
		expect(lines(forImport([{ id: undefined, a: 1 }]))).toEqual([{ a: 1 }]);
	});

	// Otherwise every document with "id": null would get the id "null" and overwrite the previous one.
	it('leaves out a null id so Typesense generates one', () => {
		expect(lines(forImport([{ id: null, a: 1 }, { id: null, a: 2 }]))).toEqual([{ a: 1 }, { a: 2 }]);
	});

	it('converts numbers and booleans to strings in string fields', () => {
		const fields: Field[] = [{ name: 'zip', type: 'string' }, { name: 'flag', type: 'string' }];
		expect(lines(forImport([{ zip: 75001, flag: true }, { zip: '01234', flag: 'no' }], fields))).toEqual([
			{ zip: '75001', flag: 'true' },
			{ zip: '01234', flag: 'no' }
		]);
	});

	it('converts numeric strings to numbers in number fields', () => {
		const fields: Field[] = [{ name: 'n', type: 'int32' }, { name: 'f', type: 'float' }, { name: 'big', type: 'int64' }];
		expect(lines(forImport([{ n: '12', f: ' 1.5 ', big: '9007199254740991' }], fields))).toEqual([
			{ n: 12, f: 1.5, big: 9007199254740991 }
		]);
	});

	it('leaves blank and non-numeric strings unchanged in number fields, for Typesense to reject', () => {
		const fields: Field[] = [{ name: 'n', type: 'int32' }];
		expect(lines(forImport([{ n: '' }, { n: '  ' }, { n: 'abc' }], fields))).toEqual([{ n: '' }, { n: '  ' }, { n: 'abc' }]);
	});

	it('converts each element of an array field', () => {
		const fields: Field[] = [{ name: 'tags', type: 'string[]' }, { name: 'sizes', type: 'int32[]' }];
		expect(lines(forImport([{ tags: [1, 'a', true], sizes: ['1', 2] }], fields))).toEqual([{ tags: ['1', 'a', 'true'], sizes: [1, 2] }]);
	});

	it('leaves a scalar unchanged in an array field', () => {
		const fields: Field[] = [{ name: 'tags', type: 'string[]' }];
		expect(lines(forImport([{ tags: 1 }], fields))).toEqual([{ tags: 1 }]);
	});

	it('keeps nulls, and values of fields missing from the schema, as they are', () => {
		const fields: Field[] = [{ name: 'a', type: 'string' }];
		expect(lines(forImport([{ a: null, other: 5, o: { x: 1 } }], fields))).toEqual([{ a: null, other: 5, o: { x: 1 } }]);
	});

	it('works without fields, only turning the id into a string', () => {
		expect(lines(forImport([{ id: 1, n: '2' }]))).toEqual([{ id: '1', n: '2' }]);
	});
});

describe('nameFromFile', () => {
	it('drops the extension and turns the name into a collection name', () => {
		expect(nameFromFile('Products 2026.csv')).toBe('products_2026');
	});

	it('drops accents and only the last extension', () => {
		expect(nameFromFile('Catalogue Été.backup.jsonl')).toBe('catalogue_ete_backup');
	});

	it('falls back to "collection" when nothing usable is left', () => {
		expect(nameFromFile('.csv')).toBe('collection');
		expect(nameFromFile('***.json')).toBe('collection');
	});
});
