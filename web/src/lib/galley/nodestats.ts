// Helpers over the statistics of Galley: requests per operation (internal/stats/ops.go) and the cluster figures
// computed from the nodes.

export const SEARCHES = ['search', 'multi_search'];

/** Requests of keys, null when ops is missing: a node's points collected before Galley kept them per node. */
export function opsOf(ops: Record<string, number> | undefined, keys: string[]): number | null {
	return ops ? keys.reduce((s, k) => s + (ops[k] ?? 0), 0) : null;
}

/** Latency of both search endpoints, weighted by their requests; null without searches. */
export function searchLatencyOf(latency: Record<string, number> | undefined, ops: Record<string, number> | undefined): number | null {
	const n = opsOf(ops, SEARCHES);
	return latency && ops && n ? ((latency.search ?? 0) * (ops.search ?? 0) + (latency.multi_search ?? 0) * (ops.multi_search ?? 0)) / n : null;
}

export const average = (vals: number[]) => vals.reduce((s, v) => s + v, 0) / vals.length;
export const highest = (vals: number[]) => Math.max(...vals);
export const total = (vals: number[]) => vals.reduce((s, v) => s + v, 0);
