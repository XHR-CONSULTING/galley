import { test, expect } from '@playwright/test';
import { signIn, CLUSTER } from './helpers';

test.beforeEach(async ({ page }) => {
	await signIn(page);
	await page.goto(`/c/${CLUSTER}/collections/books_v1`);
});

test('searching a collection finds its documents', async ({ page }) => {
	await page.getByRole('textbox', { name: 'Search documents' }).fill('sherlock');
	const rows = page.getByRole('table').last().getByRole('row');
	await expect(rows.filter({ hasText: 'The Adventures of Sherlock Holmes' })).toBeVisible();
	await expect(rows.filter({ hasText: 'Pride and Prejudice' })).toHaveCount(0);
});

test('a facet value filters the documents', async ({ page }) => {
	await page.getByRole('button', { name: /^fr \d+$/ }).click();
	const rows = page.getByRole('table').last().getByRole('row');
	await expect(rows.filter({ hasText: 'Germinal' })).toBeVisible();
	await expect(rows.filter({ hasText: 'Pride and Prejudice' })).toHaveCount(0);
});

test('a synonym of the collection is applied', async ({ page }) => {
	await page.getByRole('textbox', { name: 'Search documents' }).fill('sci-fi');
	await expect(page.getByRole('table').last().getByRole('row').filter({ hasText: 'The Time Machine' })).toBeVisible();
});
