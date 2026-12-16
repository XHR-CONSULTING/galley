import { describe, expect, it } from 'vitest';
import { SEARCHES, average, highest, opsOf, searchLatencyOf, total } from './nodestats';

describe('opsOf', () => {
	it('adds the requests of the given operations', () => {
		expect(opsOf({ search: 10, multi_search: 5, import: 2 }, SEARCHES)).toBe(15);
	});

	it('counts a missing operation as 0', () => {
		expect(opsOf({ search: 10 }, SEARCHES)).toBe(10);
		expect(opsOf({}, SEARCHES)).toBe(0);
	});

	it('is null when the operations were not recorded', () => {
		expect(opsOf(undefined, SEARCHES)).toBeNull();
	});
});

describe('searchLatencyOf', () => {
	it('weights the latency of each search endpoint by its requests', () => {
		expect(searchLatencyOf({ search: 10, multi_search: 40 }, { search: 3, multi_search: 1 })).toBe(17.5);
	});

	it('ignores the latency of an endpoint without requests', () => {
		expect(searchLatencyOf({ search: 8, multi_search: 1000 }, { search: 4 })).toBe(8);
	});

	it('ignores the latency of other operations', () => {
		expect(searchLatencyOf({ search: 8, import: 500 }, { search: 1, import: 9 })).toBe(8);
	});

	it('is null without searches, latencies or operations', () => {
		expect(searchLatencyOf({ search: 8 }, { import: 3 })).toBeNull();
		expect(searchLatencyOf(undefined, { search: 3 })).toBeNull();
		expect(searchLatencyOf({ search: 8 }, undefined)).toBeNull();
	});
});

describe('aggregates', () => {
	it('computes the average, highest and total of node values', () => {
		expect(average([1, 2, 6])).toBe(3);
		expect(highest([1, 7, 3])).toBe(7);
		expect(total([1, 2, 3])).toBe(6);
	});

	it('gives NaN, -Infinity and 0 for no nodes: callers must check for an empty list', () => {
		expect(average([])).toBeNaN();
		expect(highest([])).toBe(-Infinity);
		expect(total([])).toBe(0);
	});
});
