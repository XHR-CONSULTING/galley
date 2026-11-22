import { toast } from 'svelte-sonner';
import { ts, errorMessage } from './api';

type ConfirmOptions = {
	title: string;
	description?: string;
	confirmLabel?: string;
	destructive?: boolean;
	typeToConfirm?: string;
};

type Pending = ConfirmOptions & { resolve: (ok: boolean) => void };

class ConfirmStore {
	pending = $state<Pending | null>(null);

	ask(options: ConfirmOptions): Promise<boolean> {
		this.pending?.resolve(false);
		return new Promise((resolve) => {
			this.pending = { ...options, resolve };
		});
	}

	close(ok: boolean): void {
		this.pending?.resolve(ok);
		this.pending = null;
	}
}

export const confirmer = new ConfirmStore();

export const confirm = (options: ConfirmOptions) => confirmer.ask(options);

/** Asks for confirmation, then deletes path and toasts the outcome. True when it was deleted. */
export async function confirmDelete(cluster: string, path: string, options: ConfirmOptions, done: string): Promise<boolean> {
	if (!(await confirm({ confirmLabel: 'Delete', destructive: true, ...options }))) return false;
	try {
		await ts(cluster, path, { method: 'DELETE' });
		toast.success(done);
		return true;
	} catch (e) {
		toast.error(errorMessage(e));
		return false;
	}
}
