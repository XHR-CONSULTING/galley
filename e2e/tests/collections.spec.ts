import { test, expect } from '@playwright/test';
import { signIn, unique, CLUSTER } from './helpers';

test('create a collection, then delete it by typing its name', async ({ page }) => {
	const name = unique('e2e');
	await signIn(page);
	await page.goto(`/c/${CLUSTER}/collections`);

	await page.getByRole('button', { name: 'New collection' }).click();
	const form = page.getByRole('dialog', { name: 'New collection' });
	await form.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
	await form.getByRole('button', { name: 'Create' }).click();
	await expect(form).toBeHidden();

	await page.goto(`/c/${CLUSTER}/collections`);
	await expect(page.getByRole('link', { name, exact: true })).toBeVisible();

	await page.getByRole('button', { name: `Actions for ${name}` }).click();
	await page.getByRole('menuitem', { name: 'Delete…' }).click();
	const confirm = page.getByRole('alertdialog').or(page.getByRole('dialog')).last();
	const del = confirm.getByRole('button', { name: /delete/i }).last();
	await expect(del).toBeDisabled();
	await confirm.getByRole('textbox').fill(name);
	await del.click();
	await expect(page.getByRole('link', { name, exact: true })).toHaveCount(0);
});
