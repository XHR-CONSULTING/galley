import { allows } from './access';
import { api, type Cluster, type Feature, type ManagedResource, type Session } from './api';

class ClusterStore {
	list = $state<Cluster[]>([]);
	session = $state<Session | null>(null);
	loaded = $state(false);

	async load(force = false): Promise<void> {
		if (this.loaded && !force) return;
		this.session = await api<Session>('/api/session');
		this.list = await api<Cluster[]>('/api/clusters');
		this.loaded = true;
	}

	get(id: string): Cluster | undefined {
		return this.list.find((c) => c.id === id);
	}

	/** Whether the signed-in key may perform this Typesense action on the cluster. */
	can(id: string, action: string): boolean {
		const c = this.get(id);
		return c !== undefined && allows(c.actions, action);
	}

	/** Whether a write is possible: the cluster is not read-only and the key allows it. */
	isWritable(id: string, action: string): boolean {
		return this.get(id)?.read_only === false && this.can(id, action);
	}

	/** Whether an optional feature is on. */
	feature(name: Feature): boolean {
		return this.session?.features?.includes(name) ?? false;
	}

	/** Whether an outside process rewrites this resource on the cluster, so a change made here will not last. */
	managed(id: string, resource: ManagedResource): boolean {
		return this.get(id)?.managed?.includes(resource) ?? false;
	}

	/** The sentence telling a change to this resource will not last, or null when Galley owns it. */
	managedWarning(id: string, resource: ManagedResource): string | null {
		if (!this.managed(id, resource)) return null;
		const note = this.get(id)?.managed_note;
		return `The ${resource} of this cluster are rewritten from elsewhere${note ? ` (${note})` : ''}: a change made here lasts until the next rewrite. Make it where they are maintained to keep it.`;
	}

	reset(): void {
		this.list = [];
		this.session = null;
		this.loaded = false;
	}
}

export const clusters = new ClusterStore();
