import type { Collection, Field } from './api';
import { confirmDelete } from './confirm.svelte';
import { count } from './format';

/** Asks for a typed confirmation, then deletes the collection. True when it was deleted. */
export function deleteCollection(cluster: string, collection: Collection, aliases: string[]): Promise<boolean> {
	return confirmDelete(
		cluster,
		`/collections/${encodeURIComponent(collection.name)}`,
		{
			title: `Delete collection ${collection.name}?`,
			description: aliases.length
				? `Alias ${aliases.join(', ')} points to it: every search on it will fail. ${count(collection.num_documents)} documents are deleted for good.`
				: `${count(collection.num_documents)} documents are deleted for good.`,
			confirmLabel: 'Delete collection',
			typeToConfirm: collection.name
		},
		`Collection ${collection.name} deleted`
	);
}

export function collectionHref(cluster: string, name: string, tab?: string): string {
	const base = `/c/${cluster}/collections/${encodeURIComponent(name)}`;
	return tab ? `${base}?tab=${tab}` : base;
}

export const FIELD_TYPES = [
	'string',
	'string[]',
	'int32',
	'int32[]',
	'int64',
	'int64[]',
	'float',
	'float[]',
	'bool',
	'bool[]',
	'geopoint',
	'geopoint[]',
	'object',
	'object[]',
	'auto',
	'string*',
	'image'
];

/** Values Typesense fills in on every field: left out when a schema is copied, so the copy reads like a hand-written one. */
const FIELD_DEFAULTS: Record<string, unknown> = {
	facet: false,
	index: true,
	infix: false,
	optional: false,
	locale: '',
	stem: false,
	stem_dictionary: '',
	store: true,
	truncate_len: 100
};

export function cleanField(f: Field): Field {
	const out: Record<string, unknown> = {};
	for (const [k, v] of Object.entries(f)) if (!(k in FIELD_DEFAULTS) || FIELD_DEFAULTS[k] !== v) out[k] = v;
	return out as Field;
}

/** A creation schema from an existing collection: same fields and options, no documents, a new name. */
export function schemaOf(c: Collection, name: string): Record<string, unknown> {
	const schema: Record<string, unknown> = { name, fields: c.fields.map(cleanField) };
	if (c.default_sorting_field) schema.default_sorting_field = c.default_sorting_field;
	if (c.enable_nested_fields) schema.enable_nested_fields = true;
	if (c.token_separators?.length) schema.token_separators = c.token_separators;
	if (c.symbols_to_index?.length) schema.symbols_to_index = c.symbols_to_index;
	if (c.synonym_sets?.length) schema.synonym_sets = c.synonym_sets;
	if (c.curation_sets?.length) schema.curation_sets = c.curation_sets;
	if (c.metadata && Object.keys(c.metadata).length) schema.metadata = c.metadata;
	return schema;
}

/** The alias-style name of a collection rebuilt under a timestamped name: products_fr_20261121221528680 is products_fr. */
export function baseName(collection: string): string {
	return collection.replace(/_\d{10,}$/, '');
}

/** Name of a collection copied from another: the alias-style base plus a timestamp, as in name_20261121120000. */
export function copyName(base: string): string {
	const stamp = new Date().toISOString().replace(/\D/g, '').slice(0, 14);
	return `${base.replace(/_\d{14,}$/, '')}_${stamp}`;
}
