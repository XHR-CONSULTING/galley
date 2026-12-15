import type { Collection } from './api';
import { baseName } from './collections';

/** How the records of a collection are shown, kept per browser. */
export type DisplayPrefs = {
	title: string;
	image: string;
	attributes: string[];
	view: 'cards' | 'json';
	/** Columns of the Documents table, after id. */
	columns: string[];
};

const STORAGE_KEY = 'galley.display';

/**
 * Collections are often rebuilt under a timestamped name behind an alias
 * (products_fr_20261121221528680): the preferences follow the base name, so
 * they survive a rebuild and apply to every language.
 */
export function displayKey(collection: string): string {
	return baseName(collection).replace(/_[a-z]{2}$/, '');
}

function readAll(): Record<string, Partial<DisplayPrefs>> {
	try {
		return JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}') ?? {};
	} catch {
		return {};
	}
}

const TITLE_CANDIDATES = ['name', 'title', 'fullname', 'label', 'heading', 'product_name'];
const IMAGE_CANDIDATES = ['image', 'image_url', 'thumbnail', 'thumbnail_url', 'cover', 'picture', 'photo', 'img'];

/** Sensible defaults from the schema, used until someone picks their own. */
export function defaults(collection: Collection): DisplayPrefs {
	const names = collection.fields.map((f) => f.name);
	const strings = collection.fields.filter((f) => f.type === 'string' && f.index !== false && !f.name.includes('*')).map((f) => f.name);
	const title = TITLE_CANDIDATES.find((c) => names.includes(c)) ?? strings[0] ?? 'id';
	const image = IMAGE_CANDIDATES.find((c) => names.includes(c));
	const attributes = collection.fields
		.filter((f) => f.facet && !f.name.includes('*') && f.name !== title)
		.slice(0, 5)
		.map((f) => f.name);
	const columns = [...new Set([title, ...attributes].filter((n) => n !== 'id'))];
	if (columns.length < 4) {
		for (const f of collection.fields) {
			if (columns.length >= 6) break;
			if (!f.name.includes('*') && f.name !== 'id' && f.type !== 'object' && f.type !== 'object[]' && !columns.includes(f.name)) columns.push(f.name);
		}
	}
	return { title, image: image ? `{${image}}` : '', attributes, view: 'cards', columns };
}

class DisplayStore {
	private all = $state<Record<string, Partial<DisplayPrefs>>>(typeof localStorage === 'undefined' ? {} : readAll());

	get(collection: Collection): DisplayPrefs {
		return { ...defaults(collection), ...this.all[displayKey(collection.name)] };
	}

	set(collection: Collection, prefs: Partial<DisplayPrefs>): void {
		const key = displayKey(collection.name);
		this.all[key] = { ...this.all[key], ...prefs };
		this.save();
	}

	/** Drops one preference, back to its default. */
	unset(collection: Collection, pref: keyof DisplayPrefs): void {
		const key = displayKey(collection.name);
		const { [pref]: _, ...rest } = this.all[key] ?? {};
		this.all[key] = rest;
		this.save();
	}

	reset(collection: Collection): void {
		delete this.all[displayKey(collection.name)];
		this.save();
	}

	private save(): void {
		try {
			localStorage.setItem(STORAGE_KEY, JSON.stringify(this.all));
		} catch {
			// Private browsing or blocked storage: the choice lasts for this page only.
		}
	}
}

export const display = new DisplayStore();
