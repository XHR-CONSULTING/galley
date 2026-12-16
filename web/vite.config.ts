import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter({
				pages: '../internal/ui/dist',
				assets: '../internal/ui/dist',
				fallback: '200.html'
			})
		})
	],
	server: {
		proxy: { '/api': 'http://127.0.0.1:8120' }
	},
	test: {
		include: ['src/**/*.test.ts'],
		environment: 'node',
		// Dates are formatted the same on every machine.
		env: { TZ: 'UTC' }
	}
});
