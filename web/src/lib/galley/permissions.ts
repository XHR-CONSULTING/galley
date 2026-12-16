/**
 * Typesense key actions, grouped by what they act on, so a key can be built by
 * ticking levels instead of typing action names. Names follow the Typesense
 * 30.2 documentation; Typesense does not check them, so a typo would silently
 * grant nothing.
 */

export type Level = 'none' | 'read' | 'write' | 'all';

export type Resource = {
	id: string;
	label: string;
	hint: string;
	read: string[];
	/** Added to read for the write level. */
	write: string[];
	/** Wildcards of the all level: every current and future action of the resource. */
	all: string[];
	/** Shown when the level gives a lot of power. */
	danger?: string;
};

export const RESOURCES: Resource[] = [
	{
		id: 'documents',
		label: 'Documents',
		hint: 'Search, read, add, change, delete, import and export',
		read: ['documents:search', 'documents:get', 'documents:export'],
		write: ['documents:create', 'documents:upsert', 'documents:update', 'documents:delete', 'documents:import'],
		all: ['documents:*']
	},
	{
		id: 'collections',
		label: 'Collections',
		hint: 'List and read schemas, create and delete collections',
		read: ['collections:list', 'collections:get'],
		write: ['collections:create', 'collections:delete'],
		all: ['collections:*'],
		danger: 'Can delete collections and every document in them'
	},
	{
		id: 'aliases',
		label: 'Aliases',
		hint: 'Read and switch the names applications search',
		read: ['aliases:list', 'aliases:get'],
		write: ['aliases:upsert', 'aliases:delete'],
		all: ['aliases:*']
	},
	{
		id: 'synonyms',
		label: 'Synonyms',
		hint: 'Synonym sets and their items',
		read: ['synonym_sets:list', 'synonym_sets:get', 'synonym_sets/items:list', 'synonym_sets/items:get'],
		write: ['synonym_sets:upsert', 'synonym_sets:delete', 'synonym_sets/items:upsert', 'synonym_sets/items:delete'],
		all: ['synonym_sets:*', 'synonym_sets/items:*']
	},
	{
		id: 'curations',
		label: 'Curations',
		hint: 'Curation sets: pinned and hidden results',
		read: ['curation_sets:list', 'curation_sets:get', 'curation_sets/items:list', 'curation_sets/items:get'],
		write: ['curation_sets:upsert', 'curation_sets:delete', 'curation_sets/items:upsert', 'curation_sets/items:delete'],
		all: ['curation_sets:*', 'curation_sets/items:*']
	},
	{
		id: 'stopwords',
		label: 'Stopwords',
		hint: 'Words left out of queries',
		read: ['stopwords:list', 'stopwords:get'],
		write: ['stopwords:upsert', 'stopwords:delete'],
		all: ['stopwords:*']
	},
	{
		id: 'presets',
		label: 'Presets',
		hint: 'Stored search parameters',
		read: ['presets:list', 'presets:get'],
		write: ['presets:upsert', 'presets:delete'],
		all: ['presets:*']
	},
	{
		id: 'stemming',
		label: 'Stemming',
		hint: 'Dictionaries mapping words to their root',
		read: ['stemming/dictionaries:list', 'stemming/dictionaries:get'],
		write: ['stemming/dictionaries:create', 'stemming/dictionaries:delete'],
		all: ['stemming/dictionaries:*']
	},
	{
		id: 'analytics',
		label: 'Analytics',
		hint: 'Rules, and the click or conversion events applications send',
		read: ['analytics/rules:list', 'analytics/rules:get'],
		write: ['analytics/rules:upsert', 'analytics/rules:delete', 'analytics/events:create'],
		all: ['analytics:*', 'analytics/rules:*', 'analytics/events:*']
	},
	{
		id: 'monitoring',
		label: 'Monitoring',
		hint: 'Health, metrics and stats of the cluster',
		read: ['metrics.json:list', 'stats.json:list', 'debug:list'],
		write: [],
		all: ['metrics.json:*', 'stats.json:*', 'debug:*']
	},
	{
		id: 'keys',
		label: 'API keys',
		hint: 'List, create and revoke keys',
		read: ['keys:list', 'keys:get'],
		write: ['keys:create', 'keys:delete'],
		all: ['keys:*'],
		danger: 'Can create a key with more rights than this one'
	}
];

export const LEVELS: { id: Level; label: string }[] = [
	{ id: 'none', label: 'None' },
	{ id: 'read', label: 'Read' },
	{ id: 'write', label: 'Write' },
	{ id: 'all', label: 'All' }
];

export function actionsOf(r: Resource, level: Level): string[] {
	if (level === 'read') return r.read;
	if (level === 'write') return [...r.read, ...r.write];
	if (level === 'all') return r.all;
	return [];
}

function covers(set: Set<string>, action: string): boolean {
	if (set.has('*') || set.has(action)) return true;
	const i = action.lastIndexOf(':');
	return i >= 0 && set.has(`${action.slice(0, i)}:*`);
}

/** The level an action set gives on a resource, or 'custom' when only some of a level's actions are there. */
export function levelOf(r: Resource, actions: Set<string>): Level | 'custom' {
	if (actions.has('*') || r.all.every((a) => actions.has(a))) return 'all';
	const has = (list: string[]) => list.length > 0 && list.every((a) => covers(actions, a));
	if (has(r.read) && (r.write.length === 0 ? false : has(r.write))) return 'write';
	if (has(r.read)) return grantsWrite(r, actions) ? 'custom' : 'read';
	const any = [...r.read, ...r.write, ...r.all].some((a) => actions.has(a));
	return any ? 'custom' : 'none';
}

/** Whether the actions allow at least one write on the resource, alone or with others. */
export function grantsWrite(r: Resource, actions: Set<string>): boolean {
	return [...r.write, ...r.all].some((a) => covers(actions, a));
}

/** Every action the catalog knows, to tell them apart from extra ones typed by hand. */
export const KNOWN_ACTIONS = new Set(RESOURCES.flatMap((r) => [...r.read, ...r.write, ...r.all]).concat('*'));

/**
 * Whether a person can sign in to Galley with these actions: Galley checks a key
 * by listing collections, so it needs collections:list.
 */
export function canSignIn(actions: string[]): boolean {
	return covers(new Set(actions), 'collections:list');
}
