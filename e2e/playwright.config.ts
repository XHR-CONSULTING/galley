import { defineConfig, devices } from '@playwright/test';

// The tests run against a Galley already up, by default the demo:
//   docker compose -f examples/demo/compose.yaml up -d --build
export default defineConfig({
	testDir: './tests',
	fullyParallel: true,
	forbidOnly: !!process.env.CI,
	retries: process.env.CI ? 1 : 0,
	reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
	use: {
		baseURL: process.env.GALLEY_URL ?? 'http://127.0.0.1:8120',
		trace: 'retain-on-failure'
	},
	projects: [
		{ name: 'e2e', use: { ...devices['Desktop Chrome'] }, testIgnore: /screenshots/ },
		{ name: 'screenshots', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } }, testMatch: /screenshots/ }
	]
});
