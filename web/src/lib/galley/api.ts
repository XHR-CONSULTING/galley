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
	/** The optional features that are on (not in GALLEY_DISABLED_FEATURES). */
	features?: Feature[];
};

export type Feature = 'activity' | 'analytics_fixes' | 'save_preset' | 'delete_by_filter' | 'scoped_keys' | 'schema_from_file' | 'stemming';

/** What an outside process (an indexer, a deploy job) may rewrite on a cluster (GALLEY_CLUSTER_<ID>_MANAGED). */
export type ManagedResource = 'synonyms' | 'curations' | 'presets' | 'stopwords' | 'documents';

/** One write made through Galley, or one sign-in (method LOGIN). */
export type ActivityEntry = {
	t: number;
	who: string;
	key_prefix?: string;
	method: 'LOGIN' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
	path: string;
	query?: string;
	status: number;
	duration_ms: number;
	body?: string;
	truncated?: boolean;
	remote?: string;
};

export type ActivityPage = { entries: ActivityEntry[]; more: boolean; since: number; retention_days: number };

export type StemmingDictionary = { id: string; words: { word: string; root: string }[] };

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
	managed?: ManagedResource[];
	/** Where the managed resources are maintained. */
	managed_note?: string;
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
	stem_dictionary?: string;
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

export type NodePoint = {
	cpu: number;
	mem: number;
	mem_total: number;
	disk: number;
	disk_total: number;
	uptime: number;
	/** The node's container, when Galley reads it (Kubernetes or Docker): CPU in cores, working set and limit in bytes. */
	container?: { cpu: number; mem: number; mem_limit: number };
	/** The node's requests and average latency per operation; absent from points collected before they were kept per node. */
	ops?: Record<string, number>;
	latency?: Record<string, number>;
	/** Most write batches waiting, and requests turned away. */
	pending: number;
	overloaded: number;
	role?: 'leader' | 'follower';
};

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

export type HealthStatus = 'ok' | 'unknown' | 'warning' | 'critical';
/** Level of each figure that is not ok: cpu, memory, disk, latency, pending, overloaded. */
export type HealthAlerts = Partial<Record<'cpu' | 'memory' | 'disk' | 'latency' | 'pending' | 'overloaded', HealthStatus>>;

export type NodeHealth = {
	url: string;
	status: HealthStatus;
	reasons: string[];
	alerts: HealthAlerts;
	reachable: boolean;
	healthy: boolean;
	role?: 'leader' | 'follower';
	/** % of the machine. */
	cpu: number;
	/** Cores, when Galley reads the container. */
	container_cpu: number | null;
	/** % of memory_limit: the container's limit, or the machine's memory. */
	memory: number;
	memory_used: number;
	memory_limit: number;
	memory_of_container: boolean;
	disk: number;
	disk_used: number;
	disk_total: number;
	rps: number;
	search_rps: number;
	write_rps: number;
	search_latency: number;
	pending: number;
	overloaded: number;
};

export type HealthThresholds = {
	cpu_warning: number;
	cpu_critical: number;
	memory_warning: number;
	memory_critical: number;
	disk_warning: number;
	disk_critical: number;
	latency_factor: number;
	latency_floor_ms: number;
	latency_min_searches: number;
	pending_minutes: number;
};

/** The cluster now, from what Galley collects for the statistics (internal/stats/health.go). */
export type ClusterHealth = {
	status: HealthStatus;
	reasons: string[];
	up: number;
	total: number;
	leader: string;
	cpu: number;
	cpu_max: number;
	busiest: string;
	memory: number;
	memory_node: string;
	disk: number;
	disk_node: string;
	rps: number;
	search_rps: number;
	write_rps: number;
	search_latency: number;
	latency_max: number;
	pending: number;
	overloaded: number;
	alerts: HealthAlerts;
	nodes: NodeHealth[] | null;
	thresholds: HealthThresholds;
};

export function clusterHealth(cluster: string): Promise<ClusterHealth> {
	return api<ClusterHealth>(`/api/clusters/${encodeURIComponent(cluster)}/health`);
}

export type ActivityQuery = { from?: number; to?: number; who?: string; method?: string; q?: string; failed?: boolean; limit?: number };

/** The writes made through Galley on the cluster, newest first. from and to are Unix milliseconds. */
export function activity(cluster: string, query: ActivityQuery): Promise<ActivityPage> {
	const params = new URLSearchParams();
	for (const [k, v] of Object.entries(query)) {
		if (v === undefined || v === '' || v === false) continue;
		params.set(k, v === true ? '1' : String(v));
	}
	return api<ActivityPage>(`/api/clusters/${encodeURIComponent(cluster)}/activity?${params}`);
}
