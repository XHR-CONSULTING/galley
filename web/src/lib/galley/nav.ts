import type { Component } from 'svelte';
import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
import Database from '@lucide/svelte/icons/database';
import Link2 from '@lucide/svelte/icons/link-2';
import FlaskConical from '@lucide/svelte/icons/flask-conical';
import Replace from '@lucide/svelte/icons/replace';
import Pin from '@lucide/svelte/icons/pin';
import TextQuote from '@lucide/svelte/icons/text-quote';
import Bookmark from '@lucide/svelte/icons/bookmark';
import KeyRound from '@lucide/svelte/icons/key-round';
import ChartLine from '@lucide/svelte/icons/chart-line';
import ChartColumn from '@lucide/svelte/icons/chart-column';
import Activity from '@lucide/svelte/icons/activity';
import History from '@lucide/svelte/icons/history';
import SpellCheck from '@lucide/svelte/icons/spell-check';
import { clusters } from './clusters.svelte';

export type NavItem = {
	/** Path segment under /c/<cluster>, '' for the overview. */
	segment: string;
	label: string;
	icon: Component;
	/** Second key of the "g <key>" shortcut. */
	key: string;
	/** Whether the page is shown on this cluster, always when absent. */
	shown?: (cluster: string) => boolean;
};

const canReadStats = (cluster: string) => clusters.can(cluster, 'stats.json:list');

export type NavGroup = { label: string; items: NavItem[] };

const WORKSPACE: NavGroup = {
	label: 'Workspace',
	items: [
		{ segment: '', label: 'Overview', icon: LayoutDashboard, key: 'o' },
		{ segment: 'collections', label: 'Collections', icon: Database, key: 'c' },
		{ segment: 'search', label: 'Search Lab', icon: FlaskConical, key: 'l' },
		{ segment: 'aliases', label: 'Aliases', icon: Link2, key: 'a' }
	]
};

const RELEVANCE: NavGroup = {
	label: 'Relevance',
	items: [
		{ segment: 'synonyms', label: 'Synonyms', icon: Replace, key: 's' },
		{ segment: 'curations', label: 'Curations', icon: Pin, key: 'u' },
		{ segment: 'stopwords', label: 'Stopwords', icon: TextQuote, key: 'w' },
		{ segment: 'presets', label: 'Presets', icon: Bookmark, key: 'p' },
		{ segment: 'stemming', label: 'Stemming', icon: SpellCheck, key: 'm', shown: () => clusters.feature('stemming') },
		{ segment: 'analytics', label: 'Analytics', icon: ChartLine, key: 'y' }
	]
};

const ADMIN: NavGroup = {
	label: 'Administration',
	items: [
		{ segment: 'statistics', label: 'Statistics', icon: ChartColumn, key: 't', shown: canReadStats },
		// Only when Galley reads a search proxy for this cluster.
		{ segment: 'search-proxy', label: 'Search proxy', icon: Activity, key: 'r', shown: (c) => canReadStats(c) && !!clusters.get(c)?.search_proxy },
		{ segment: 'activity', label: 'Activity', icon: History, key: 'v', shown: (c) => canReadStats(c) && clusters.feature('activity') },
		{ segment: 'access', label: 'Access', icon: KeyRound, key: 'k', shown: (c) => clusters.can(c, 'keys:list') }
	]
};

/** The navigation of a cluster for the signed-in key, without the pages it cannot use and the groups left empty. */
export function navGroups(cluster: string): NavGroup[] {
	return [WORKSPACE, RELEVANCE, ADMIN]
		.map((g) => ({ ...g, items: g.items.filter((i) => i.shown?.(cluster) ?? true) }))
		.filter((g) => g.items.length > 0);
}

/** Display name of a path segment, for breadcrumbs. */
export function segmentLabel(segment: string): string | undefined {
	return [WORKSPACE, RELEVANCE, ADMIN].flatMap((g) => g.items).find((i) => i.segment === segment)?.label;
}

export function navHref(cluster: string, item: NavItem): string {
	return item.segment ? `/c/${cluster}/${item.segment}` : `/c/${cluster}`;
}
