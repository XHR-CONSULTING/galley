import { allows } from './access';
import { api, type Cluster, type Session } from './api';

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

	reset(): void {
		this.list = [];
		this.session = null;
		this.loaded = false;
	}
}

export const clusters = new ClusterStore();
