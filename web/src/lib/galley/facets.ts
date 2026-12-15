import { ts, type Collection, type FacetCount, type SearchResult } from './api';

export type Selection = Record<string, string[]>;

/** Facet fields of a schema; wildcard patterns are not names Typesense can facet on. */
export function facetFields(collection: Collection): string[] {
	return collection.fields.filter((f) => f.facet && !f.name.includes('*')).map((f) => f.name);
}

/** Fields a query can search: indexed strings, wildcard patterns excluded. */
export function searchableFields(collection: Collection): string[] {
	return collection.fields.filter((f) => (f.type === 'string' || f.type === 'string[]') && f.index !== false && !f.name.includes('*')).map((f) => f.name);
}

/** filter_by clause of the selected facet values, leaving one field out for its own counts. */
export function facetClause(selected: Selection, except?: string): string {
	return Object.entries(selected)
		.filter(([field, values]) => values.length && field !== except)
		.map(([field, values]) => `${field}:=[${values.map((v) => '`' + v.replace(/`/g, '') + '`').join(',')}]`)
		.join(' && ');
}

/**
 * Counts of each facet with a selected value, computed without its own selection (disjunctive faceting):
 * picking one brand keeps the other brands listed, so several can be combined.
 * paramsFor returns the search parameters with the selection of one field left out.
 */
export async function disjunctiveCounts(
	cluster: string,
	collection: string,
	selected: Selection,
	paramsFor: (except: string) => URLSearchParams
): Promise<Map<string, FacetCount>> {
	const fields = Object.keys(selected).filter((f) => selected[f].length);
	if (!fields.length) return new Map();
	const searches = fields.map((field) => ({ ...Object.fromEntries(paramsFor(field)), collection, facet_by: field, per_page: 0, page: 1 }));
	const r = await ts<{ results: SearchResult[] }>(cluster, '/multi_search', { method: 'POST', body: JSON.stringify({ searches }) });
	const out = new Map<string, FacetCount>();
	r.results.forEach((res, i) => {
		const counts = res.facet_counts?.find((f) => f.field_name === fields[i]);
		if (counts) out.set(fields[i], counts);
	});
	return out;
}

/** The main result with the counts of the selected facets replaced by their disjunctive counts. */
export function withOwnCounts(result: SearchResult, own: Map<string, FacetCount>): SearchResult {
	if (result.facet_counts) result.facet_counts = result.facet_counts.map((f) => own.get(f.field_name) ?? f);
	return result;
}
