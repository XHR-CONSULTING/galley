import { test, expect } from '@playwright/test';
import { signIn, unique, CLUSTER } from './helpers';

test('a viewer key signs in as its owner and cannot write', async ({ browser }) => {
	const email = `${unique('viewer')}@example.com`;

	// An admin creates the key.
	const admin = await browser.newPage();
	await signIn(admin);
	await admin.goto(`/c/${CLUSTER}/access`);
	await admin.getByRole('button', { name: 'New key' }).click();
	const dialog = admin.getByRole('dialog', { name: 'New key' });
	await dialog.getByRole('textbox', { name: 'Email' }).fill(email);
	await dialog.getByRole('combobox').first().click();
	await admin.getByRole('option', { name: /^Viewer/ }).click();
	await dialog.getByRole('button', { name: 'Create key' }).click();
	const created = admin.getByRole('dialog', { name: 'Key created' });
	const key = await created.getByRole('textbox').inputValue();
	expect(key).toMatch(/^\S{20,}$/);
	await created.getByRole('button', { name: 'Done' }).click();

	// The person signs in with it.
	const viewer = await browser.newPage();
	await signIn(viewer, key);
	await expect(viewer.getByRole('button', { name: new RegExp(email.split('@')[0]) })).toBeVisible();
	await viewer.goto(`/c/${CLUSTER}/collections/books_v1`);
	await expect(viewer.getByRole('heading', { name: 'books_v1', level: 1 })).toBeVisible();
	await expect(viewer.getByRole('button', { name: 'Add document' })).toHaveCount(0);
	await expect(viewer.getByRole('button', { name: 'Import' })).toHaveCount(0);
	await expect(viewer.getByRole('link', { name: 'Access' })).toHaveCount(0);

	// Typesense refuses a write even when the UI is bypassed.
	const refused = await viewer.evaluate(async (cluster) => {
		const r = await fetch(`/api/clusters/${cluster}/ts/collections/books_v1/documents/1`, { method: 'DELETE', headers: { 'X-Requested-With': 'galley' } });
		return { status: r.status, body: await r.text() };
	}, CLUSTER);
	expect(refused.status).toBe(403);
	expect(refused.body).not.toContain('X-Requested-With');
	await viewer.reload();
	await expect(viewer.getByRole('heading', { name: 'books_v1', level: 1 })).toBeVisible();
	await expect(viewer.getByText('60 documents')).toBeVisible();
	await viewer.close();

	// The admin revokes it, typing the owner's name.
	await admin.reload();
	await admin.getByRole('button', { name: `Revoke key of ${email}` }).click();
	const confirm = admin.getByRole('alertdialog', { name: `Revoke ${email}?` });
	await expect(confirm.getByRole('button', { name: 'Revoke' })).toBeDisabled();
	await confirm.getByRole('textbox').fill(email);
	await confirm.getByRole('button', { name: 'Revoke' }).click();
	await expect(admin.getByRole('row').filter({ hasText: email })).toHaveCount(0);

	// The key no longer signs in.
	await admin.goto('/login');
	await admin.getByLabel(/key/i).first().fill(key);
	await admin.getByRole('button', { name: 'Sign in' }).click();
	await expect(admin.getByRole('alert').filter({ hasText: /not valid/i })).toBeVisible();
	await admin.close();
});
