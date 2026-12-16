import { expect, type Page } from '@playwright/test';

/** Admin key of the demo cluster (examples/demo/compose.yaml). */
export const ADMIN_KEY = process.env.GALLEY_ADMIN_KEY ?? 'galley-demo-admin-key';
export const CLUSTER = process.env.GALLEY_CLUSTER ?? 'demo';

export async function signIn(page: Page, key = ADMIN_KEY) {
	await page.goto('/login');
	await page.getByLabel(/key/i).first().fill(key);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(new RegExp(`/c/${CLUSTER}`));
}

/** A name no other test run uses, so the suite can run in parallel and again on the same Typesense. */
export const unique = (prefix: string) => `${prefix}_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
