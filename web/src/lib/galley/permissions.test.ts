import { describe, expect, it } from 'vitest';
import { KNOWN_ACTIONS, LEVELS, RESOURCES, actionsOf, canSignIn, grantsWrite, levelOf, type Level, type Resource } from './permissions';

// Action sets of the built-in roles, copied from internal/access/access.go.
const viewer = [
	'collections:list',
	'collections:get',
	'documents:search',
	'documents:get',
	'documents:export',
	'aliases:list',
	'aliases:get',
	'synonym_sets:list',
	'synonym_sets:get',
	'synonym_sets/items:list',
	'synonym_sets/items:get',
	'curation_sets:list',
	'curation_sets:get',
	'curation_sets/items:list',
	'curation_sets/items:get',
	'stopwords:list',
	'stopwords:get',
	'presets:list',
	'presets:get',
	'metrics.json:list',
	'stats.json:list',
	'debug:list'
];
const relevance = ['synonym_sets:*', 'synonym_sets/items:*', 'curation_sets:*', 'curation_sets/items:*', 'stopwords:*'];
const editor = [
	...viewer,
	'documents:create',
	'documents:upsert',
	'documents:update',
	'documents:delete',
	'documents:import',
	'aliases:upsert',
	...relevance
];
const curator = [...viewer, ...relevance, 'presets:*'];

const resource = (id: string): Resource => {
	const r = RESOURCES.find((x) => x.id === id);
	if (!r) throw new Error(`no resource ${id}`);
	return r;
};

/** The level of every resource for an action list, as the key form shows them. */
const levels = (actions: string[]): Record<string, Level | 'custom'> =>
	Object.fromEntries(RESOURCES.map((r) => [r.id, levelOf(r, new Set(actions))]));

describe('catalog', () => {
	it('has unique resource ids', () => {
		const ids = RESOURCES.map((r) => r.id);
		expect(new Set(ids).size).toBe(ids.length);
	});

	it('only uses resource:action names', () => {
		for (const r of RESOURCES) for (const a of [...r.read, ...r.write, ...r.all]) expect(a).toMatch(/^[a-z_./]+:([a-z]+|\*)$/);
	});

	it('gives every resource read actions and at least one wildcard for the all level', () => {
		for (const r of RESOURCES) {
			expect(r.read.length).toBeGreaterThan(0);
			expect(r.all.length).toBeGreaterThan(0);
			for (const a of r.all) expect(a).toMatch(/:\*$/);
		}
	});

	it('offers the levels none, read, write and all in that order', () => {
		expect(LEVELS.map((l) => l.id)).toEqual(['none', 'read', 'write', 'all']);
	});

	it('warns about the resources that can escalate or destroy', () => {
		expect(RESOURCES.filter((r) => r.danger).map((r) => r.id)).toEqual(['collections', 'keys']);
	});

	it('knows every catalog action, and the * wildcard', () => {
		expect(KNOWN_ACTIONS.has('*')).toBe(true);
		expect(KNOWN_ACTIONS.has('documents:search')).toBe(true);
		expect(KNOWN_ACTIONS.has('documents:*')).toBe(true);
		expect(KNOWN_ACTIONS.has('synonym_sets/items:upsert')).toBe(true);
		expect(KNOWN_ACTIONS.has('documents:serch')).toBe(false);
	});

	it('knows every action of the built-in roles', () => {
		for (const a of [...editor, ...curator]) expect(KNOWN_ACTIONS.has(a), a).toBe(true);
	});
});

describe('actionsOf', () => {
	const documents = resource('documents');

	it('gives nothing for none', () => {
		expect(actionsOf(documents, 'none')).toEqual([]);
	});

	it('gives the read actions for read', () => {
		expect(actionsOf(documents, 'read')).toEqual(['documents:search', 'documents:get', 'documents:export']);
	});

	it('gives read plus write actions for write', () => {
		expect(actionsOf(documents, 'write')).toEqual([...documents.read, ...documents.write]);
	});

	it('gives the wildcards for all, which also cover future actions', () => {
		expect(actionsOf(documents, 'all')).toEqual(['documents:*']);
		expect(actionsOf(resource('synonyms'), 'all')).toEqual(['synonym_sets:*', 'synonym_sets/items:*']);
	});

	it('gives only the read actions for write on a resource without writes', () => {
		const monitoring = resource('monitoring');
		expect(actionsOf(monitoring, 'write')).toEqual(monitoring.read);
	});
});

describe('levelOf', () => {
	it('round-trips every level of every resource through actionsOf', () => {
		for (const r of RESOURCES) {
			for (const level of ['none', 'read', 'write', 'all'] as Level[]) {
				const expected = level === 'write' && r.write.length === 0 ? 'read' : level;
				expect(levelOf(r, new Set(actionsOf(r, level))), `${r.id} ${level}`).toBe(expected);
			}
		}
	});

	it('reads * as all on every resource', () => {
		for (const r of RESOURCES) expect(levelOf(r, new Set(['*']))).toBe('all');
	});

	it('reads resource:* as all, and as covering the read and write actions', () => {
		expect(levelOf(resource('documents'), new Set(['documents:*']))).toBe('all');
	});

	it('needs every wildcard of a resource for all', () => {
		expect(levelOf(resource('synonyms'), new Set(['synonym_sets:*', 'synonym_sets/items:*']))).toBe('all');
		expect(levelOf(resource('synonyms'), new Set(['synonym_sets:*']))).toBe('custom');
	});

	it('does not let synonym_sets:* cover the synonym_sets/items actions', () => {
		const r = resource('synonyms');
		expect(levelOf(r, new Set(['synonym_sets:*', 'synonym_sets/items:list']))).toBe('custom');
	});

	it('reads a partial read set as custom', () => {
		expect(levelOf(resource('documents'), new Set(['documents:search']))).toBe('custom');
	});

	it('reads a write action without the reads as custom', () => {
		expect(levelOf(resource('documents'), new Set(['documents:import']))).toBe('custom');
	});

	it('reads actions of other resources as none', () => {
		expect(levelOf(resource('keys'), new Set(['documents:*', 'collections:list']))).toBe('none');
	});

	it('ignores actions it does not know', () => {
		expect(levelOf(resource('documents'), new Set(['documents:serch']))).toBe('none');
	});

	// A write action on top of the read set is not plain 'read': the key form would not warn about it.
	it('reads the full read set plus some write actions as custom', () => {
		expect(levelOf(resource('collections'), new Set(['collections:list', 'collections:get', 'collections:delete']))).toBe('custom');
	});

	it('tells when actions allow a write, alone or through a wildcard', () => {
		const collections = resource('collections');
		expect(grantsWrite(collections, new Set(['collections:list', 'collections:get']))).toBe(false);
		expect(grantsWrite(collections, new Set(['collections:delete']))).toBe(true);
		expect(grantsWrite(collections, new Set(['collections:*']))).toBe(true);
		expect(grantsWrite(collections, new Set(['*']))).toBe(true);
	});

	describe('built-in roles', () => {
		it('shows the viewer role as read everywhere except analytics and keys', () => {
			expect(levels(viewer)).toEqual({
				documents: 'read',
				collections: 'read',
				aliases: 'read',
				synonyms: 'read',
				curations: 'read',
				stopwords: 'read',
				presets: 'read',
				stemming: 'none',
				analytics: 'none',
				monitoring: 'read',
				keys: 'none'
			});
		});

		it('shows the editor role as writing documents and owning the relevance settings', () => {
			expect(levels(editor)).toMatchObject({
				documents: 'write',
				collections: 'read',
				// aliases:upsert without aliases:delete: neither read only nor full write.
				aliases: 'custom',
				synonyms: 'all',
				curations: 'all',
				stopwords: 'all',
				presets: 'read',
				keys: 'none'
			});
		});

		it('shows the curator role as owning the relevance settings and presets, documents read only', () => {
			expect(levels(curator)).toMatchObject({
				documents: 'read',
				collections: 'read',
				aliases: 'read',
				synonyms: 'all',
				curations: 'all',
				stopwords: 'all',
				presets: 'all',
				keys: 'none'
			});
		});

		it('shows the admin role (*) as all everywhere', () => {
			expect(new Set(Object.values(levels(['*'])))).toEqual(new Set(['all']));
		});

		it('shows the search-only app role as custom documents and nothing else', () => {
			expect(levels(['documents:search'])).toMatchObject({ documents: 'custom', collections: 'none', keys: 'none' });
		});

		it('shows the indexing app role (documents:*) as all documents and nothing else', () => {
			const l = levels(['documents:*']);
			expect(l.documents).toBe('all');
			expect(Object.entries(l).filter(([id]) => id !== 'documents').every(([, v]) => v === 'none')).toBe(true);
		});
	});
});

describe('canSignIn', () => {
	it('lets in every built-in person role', () => {
		expect(canSignIn(viewer)).toBe(true);
		expect(canSignIn(editor)).toBe(true);
		expect(canSignIn(curator)).toBe(true);
		expect(canSignIn(['*'])).toBe(true);
	});

	it('accepts collections:list through collections:*', () => {
		expect(canSignIn(['collections:*'])).toBe(true);
	});

	it('refuses keys that cannot list collections', () => {
		expect(canSignIn([])).toBe(false);
		expect(canSignIn(['documents:search'])).toBe(false);
		expect(canSignIn(['documents:*'])).toBe(false);
		expect(canSignIn(['collections:get'])).toBe(false);
	});
});
