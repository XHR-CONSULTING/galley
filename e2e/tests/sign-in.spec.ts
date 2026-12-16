import { test, expect } from '@playwright/test';
import { signIn, CLUSTER } from './helpers';

test('a wrong key is refused', async ({ page }) => {
	await page.goto('/login');
	await page.getByLabel(/key/i).first().fill('not-a-real-key');
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/login/);
	await expect(page.getByRole('alert').or(page.getByText(/invalid|unknown|not valid|refused/i)).first()).toBeVisible();
});

test('the admin key signs in and lands on the overview', async ({ page }) => {
	await signIn(page);
	await expect(page.getByRole('heading', { name: 'Overview', level: 1 })).toBeVisible();
	await expect(page.getByRole('region', { name: 'Cluster health' })).toBeVisible();
});

test('signing out goes back to the sign-in page', async ({ page }) => {
	await signIn(page);
	await page.getByRole('button', { name: /Instance key/ }).click();
	await page.getByRole('menuitem', { name: 'Sign out' }).click();
	await expect(page).toHaveURL(/\/login/);
	await page.goto(`/c/${CLUSTER}/collections`);
	await expect(page).toHaveURL(/\/login/);
});
