import { describe, expect, it } from 'vitest';
import { allows, ownerLabel, parseDescription } from './access';

describe('allows', () => {
	it('grants an action listed as is', () => {
		expect(allows(['collections:list'], 'collections:list')).toBe(true);
	});

	it('grants everything with *', () => {
		expect(allows(['*'], 'keys:create')).toBe(true);
	});

	it('grants every action of a resource with resource:*', () => {
		expect(allows(['documents:*'], 'documents:import')).toBe(true);
		expect(allows(['synonym_sets/items:*'], 'synonym_sets/items:upsert')).toBe(true);
	});

	it('does not let a parent wildcard cover a sub-resource', () => {
		expect(allows(['synonym_sets:*'], 'synonym_sets/items:upsert')).toBe(false);
	});

	it('does not grant other actions or resources', () => {
		expect(allows([], 'collections:list')).toBe(false);
		expect(allows(['collections:get'], 'collections:list')).toBe(false);
		expect(allows(['documents:*'], 'collections:list')).toBe(false);
	});

	it('does not match on prefixes', () => {
		expect(allows(['collections:list'], 'collections:lis')).toBe(false);
		expect(allows(['collection:*'], 'collections:list')).toBe(false);
	});

	it('treats an action without a colon as its own resource', () => {
		expect(allows(['debug:*'], 'debug')).toBe(true);
		expect(allows(['debug'], 'debug')).toBe(true);
	});
});

describe('parseDescription', () => {
	it('reads a person key', () => {
		expect(parseDescription('galley:user:ada@example.com')).toEqual({ kind: 'user', name: 'ada@example.com' });
	});

	it('reads an application key', () => {
		expect(parseDescription('galley:app:storefront')).toEqual({ kind: 'app', name: 'storefront' });
	});

	it('keeps colons in the name', () => {
		expect(parseDescription('galley:app:shop:eu')).toEqual({ kind: 'app', name: 'shop:eu' });
	});

	it('reads any other description as an unknown owner named after it', () => {
		expect(parseDescription('Search key for the website')).toEqual({ kind: 'unknown', name: 'Search key for the website' });
		expect(parseDescription('galley:robot:x')).toEqual({ kind: 'unknown', name: 'galley:robot:x' });
		expect(parseDescription('galley:user:')).toEqual({ kind: 'unknown', name: 'galley:user:' });
	});

	it('reads a missing description as an unknown owner without a name', () => {
		expect(parseDescription()).toEqual({ kind: 'unknown', name: '' });
	});
});

describe('ownerLabel', () => {
	it('is empty without an owner', () => {
		expect(ownerLabel(undefined)).toBe('');
	});

	it('names the instance key', () => {
		expect(ownerLabel({ kind: 'instance', name: 'whatever' })).toBe('Instance key');
	});

	it('shows the owner name', () => {
		expect(ownerLabel({ kind: 'user', name: 'ada@example.com' })).toBe('ada@example.com');
	});

	it('falls back to "Unnamed key" for an empty name', () => {
		expect(ownerLabel({ kind: 'unknown', name: '' })).toBe('Unnamed key');
	});
});
