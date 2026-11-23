import { goto } from '$app/navigation';

export class ApiError extends Error {
	constructor(
		public status: number,
		message: string
	) {
		super(message);
	}
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
	const headers = new Headers(init.headers);
	headers.set('X-Requested-With', 'galley');
	if (init.body && !headers.has('Content-Type')) {
		headers.set('Content-Type', 'application/json');
	}

	const res = await fetch(path, { ...init, headers, credentials: 'same-origin' });
	const text = await res.text();
	let data: unknown = text;
	try {
		data = text ? JSON.parse(text) : null;
	} catch {
		// Typesense exports are JSONL, not JSON.
	}

	if (res.status === 401 && path !== '/api/login') {
		await goto('/login');
	}
	if (!res.ok) {
		const message = (data as { message?: string } | null)?.message ?? res.statusText;
		throw new ApiError(res.status, message);
	}
	return data as T;
}

export function ts<T>(cluster: string, path: string, init?: RequestInit): Promise<T> {
	return api<T>(`/api/clusters/${encodeURIComponent(cluster)}/ts${path}`, init);
}

export async function tsText(cluster: string, path: string): Promise<string> {
	const res = await fetch(`/api/clusters/${encodeURIComponent(cluster)}/ts${path}`, { credentials: 'same-origin' });
	if (!res.ok) throw new ApiError(res.status, res.statusText);
	return res.text();
}

export function errorMessage(e: unknown): string {
	return e instanceof Error ? e.message : String(e);
}

export type SynonymItem = { id: string; synonyms: string[]; root?: string; locale?: string; symbols_to_index?: string[] };
export type SynonymSet = { name: string; items: SynonymItem[] };

export type CurationItem = {
	id: string;
	rule: { query?: string; match?: 'exact' | 'contains'; filter_by?: string; tags?: string[] };
	includes?: { id: string; position: number }[];
	excludes?: { id: string }[];
	filter_by?: string;
	sort_by?: string;
	replace_query?: string;
	remove_matched_tokens?: boolean;
	filter_curated_hits?: boolean;
	effective_from_ts?: number;
	effective_to_ts?: number;
	stop_processing?: boolean;
	metadata?: Record<string, unknown>;
};
export type CurationSet = { name: string; items: CurationItem[] };

export type StopwordSet = { id: string; stopwords: string[]; locale?: string };

export type AnalyticsRule = {
	name: string;
	type: 'popular_queries' | 'nohits_queries' | 'counter' | 'log';
	collection: string;
	event_type: string;
	rule_tag?: string;
	params: {
		destination_collection?: string;
		limit?: number;
		capture_search_requests?: boolean;
		expand_query?: boolean;
		meta_fields?: string[];
		counter_field?: string;
		weight?: number;
		[option: string]: unknown;
	};
};

export type Preset = { name: string; value: Record<string, unknown> };

export type ApiKey = {
	id: number;
	description?: string;
	actions: string[];
	collections: string[];
	value_prefix?: string;
	value?: string;
	expires_at?: number;
	autodelete?: boolean;
};

export type OwnerKind = 'user' | 'app' | 'unknown' | 'instance';
export type Owner = { kind: OwnerKind; name: string };

export type Role = {
	id: string;
	label: string;
	hint: string;
	for: 'user' | 'app';
	actions: string[];
	/** Action sets of the role in earlier versions: keys created with them keep the label. */
	legacy?: string[][];
};

export type Session = {
	authenticated: boolean;
	version: string;
	roles: Role[];
	identity?: Owner;
	/** Cluster id -> why the signed-in key could not be used there. */
	problems?: Record<string, string>;
	/** Whether Galley collects statistics (GALLEY_DATA_DIR is set). */
	statistics?: boolean;
};

/** A cluster the signed-in key works on, with what the key may do there. */
export type Cluster = {
	id: string;
	name: string;
	env: 'dev' | 'staging' | 'prod';
	read_only: boolean;
	key_id: number;
	role: string;
	actions: string[];
	collections: string[];
	expires_at?: number;
	/** Whether Galley reads the search proxy in front of the cluster (GALLEY_CLUSTER_<ID>_SEARCH_PROXY). */
	search_proxy?: boolean;
};

export type CreatedKey = {
	value: string;
	description: string;
	keys: { cluster: string; id: number; role: string; actions: string[] }[];
};

export type Field = {
	name: string;
	type: string;
	facet?: boolean;
	optional?: boolean;
	index?: boolean;
	sort?: boolean;
	infix?: boolean;
	locale?: string;
	stem?: boolean;
	embed?: unknown;
	[option: string]: unknown;
};

export type Collection = {
	name: string;
	num_documents: number;
	created_at: number;
	fields: Field[];
	default_sorting_field?: string;
	token_separators?: string[];
	symbols_to_index?: string[];
	enable_nested_fields?: boolean;
	synonym_sets?: string[];
	curation_sets?: string[];
	metadata?: Record<string, unknown>;
};

export type Alias = { name: string; collection_name: string };

export type SearchHit = {
	curated?: boolean;
	document: Record<string, unknown> & { id: string };
	highlight?: Record<string, { snippet?: string; matched_tokens?: string[] }>;
	text_match?: number;
	text_match_info?: Record<string, unknown>;
};

export type FacetCount = {
	field_name: string;
	counts: { value: string; count: number; highlighted?: string }[];
	stats?: Record<string, number>;
};

export type SearchResult = {
	found: number;
	out_of: number;
	page: number;
	search_time_ms: number;
	hits: SearchHit[];
	facet_counts?: FacetCount[];
	request_params?: Record<string, unknown>;
};

/** Live state of one node, from GET /api/clusters/{id}/nodes. */
export type NodeView = {
	url: string;
	name: string;
	healthy: boolean;
	error?: string;
	/** Raft: 1 leader, 4 follower. */
	state?: number;
	version?: string;
	metrics?: Record<string, string>;
	stats?: Record<string, number | Record<string, number>>;
};

export function clusterNodes(cluster: string): Promise<NodeView[]> {
	return api<NodeView[]>(`/api/clusters/${encodeURIComponent(cluster)}/nodes`);
}

export type NodePoint = { cpu: number; mem: number; mem_total: number; disk: number; disk_total: number; uptime: number };

export type StatsPoint = {
	t: number;
	ops: Record<string, number>;
	latency: Record<string, number>;
	nodes?: Record<string, NodePoint>;
};

export type Statistics = {
	from: number;
	to: number;
	step: number;
	since: number;
	nodes: string[] | null;
	points: StatsPoint[];
	totals: Record<string, number>;
	latency: Record<string, number>;
	collections: { op: string; collection: string; count: number }[] | null;
	/** The search proxy in front of the cluster, null when Galley never read one in the range. */
	proxy: ProxyStatistics | null;
};

export type ProxyPoint = {
	t: number;
	/** Requests by status class: 2xx, 3xx, 4xx, 5xx. */
	codes: Record<string, number>;
	/** Calls to Typesense by result: ok, refused, not_found, error, unreachable. */
	typesense: Record<string, number>;
	no_hits: number;
	stale: number;
	/** In ms, null without requests. */
	p50: number | null;
	p95: number | null;
	typesense_p95: Record<string, number | null>;
	/** Replicas that answered Galley on average, null when Galley did not read the proxy. */
	replicas: number | null;
};

export type ProxyStatistics = {
	points: ProxyPoint[];
	/** keys: endpoint, method, code. */
	requests: { keys: string[]; count: number }[] | null;
	/** keys: operation, result. */
	typesense: { keys: string[]; count: number }[] | null;
	no_hits: number;
	stale: number;
	p50: number | null;
	p95: number | null;
	typesense_p95: Record<string, number | null>;
};

/** Statistics Galley collected over [from, to), in Unix seconds, with days starting at the viewer's midnight. */
export function statistics(cluster: string, from: number, to: number): Promise<Statistics> {
	const params = new URLSearchParams({ from: String(from), to: String(to), tz: Intl.DateTimeFormat().resolvedOptions().timeZone });
	return api<Statistics>(`/api/clusters/${encodeURIComponent(cluster)}/stats?${params}`);
}
