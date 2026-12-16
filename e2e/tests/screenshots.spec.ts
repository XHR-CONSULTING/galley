// Takes the screenshots of the README and the docs, from the demo with some traffic on it:
//   cd e2e && npm run screenshots
import { test, expect, type Page } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { signIn, CLUSTER } from './helpers';

const out = (name: string) => fileURLToPath(new URL(`../../docs/images/${name}.png`, import.meta.url));

const PEOPLE: [string, RegExp][] = [
	['alice@example.com', /^Editor/],
	['bob@example.com', /^Viewer/],
	['carol@example.com', /^Curator/]
];

async function ensureKeys(page: Page) {
	await page.goto(`/c/${CLUSTER}/access`);
	await page.waitForLoadState('networkidle');
	await expect(page.getByRole('tab', { name: /^People/ })).toBeVisible();
	for (const [email, role] of PEOPLE) {
		if (await page.getByRole('row').filter({ hasText: email }).count()) continue;
		await page.getByRole('button', { name: 'New key' }).click();
		const dialog = page.getByRole('dialog', { name: 'New key' });
		await dialog.getByRole('textbox', { name: 'Email' }).fill(email);
		await dialog.getByRole('combobox').first().click();
		await page.getByRole('option', { name: role }).click();
		await dialog.getByRole('button', { name: 'Create key' }).click();
		await page.getByRole('dialog', { name: 'Key created' }).getByRole('button', { name: 'Done' }).click();
		await expect(page.getByRole('row').filter({ hasText: email })).toBeVisible();
	}
}

test.describe.configure({ mode: 'serial' });

test('screenshots', async ({ page }) => {
	await page.emulateMedia({ colorScheme: 'light' });
	await signIn(page);
	await ensureKeys(page);

	await page.goto(`/c/${CLUSTER}`);
	await expect(page.getByRole('heading', { name: 'Healthy' })).toBeVisible();
	await page.waitForTimeout(1500);
	await page.screenshot({ path: out('overview') });

	for (const scheme of ['light', 'dark'] as const) {
		await page.emulateMedia({ colorScheme: scheme });
		await page.goto(`/c/${CLUSTER}/collections/books_v1`);
		await page.getByRole('button', { name: /^adventure \d+$/ }).click();
		await expect(page.getByRole('table').last().getByRole('row').filter({ hasText: 'Treasure Island' })).toBeVisible();
		await page.waitForTimeout(500);
		await page.screenshot({ path: out(scheme === 'light' ? 'documents' : 'documents-dark') });
	}
	await page.emulateMedia({ colorScheme: 'light' });

	await page.goto(`/c/${CLUSTER}/search?collection=books_v1`);
	await page.getByRole('textbox', { name: /^Search…/ }).fill('verne');
	await expect(page.getByText(/\d+ found/)).toBeVisible();
	await page.waitForTimeout(800);
	await page.screenshot({ path: out('search-lab') });

	await page.goto(`/c/${CLUSTER}/access`);
	await expect(page.getByRole('row').filter({ hasText: 'alice@example.com' })).toBeVisible();
	await page.screenshot({ path: out('access') });

	await page.goto(`/c/${CLUSTER}/statistics`);
	await page.getByRole('button', { name: 'Last 24 hours' }).click();
	await page.getByText('Last hour', { exact: true }).click();
	await page.keyboard.press('Escape');
	await page.waitForTimeout(2500);
	await page.screenshot({ path: out('statistics') });
});
