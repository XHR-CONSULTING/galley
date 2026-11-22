<script lang="ts">
	import { page } from '$app/state';
	import { untrack } from 'svelte';
	import { useSidebar } from '#lib/components/ui/sidebar/index.js';

	// On mobile the sidebar is a drawer: close it once a link has been followed.
	const sidebar = useSidebar();

	$effect(() => {
		void page.url.pathname;
		untrack(() => sidebar.setOpenMobile(false));
	});
</script>
