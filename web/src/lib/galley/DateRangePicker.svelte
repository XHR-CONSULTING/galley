<script lang="ts" module>
	export type Range = {
		/** A preset id, or 'custom'. */
		preset: string;
		/** Unix seconds; to is exclusive. */
		from: number;
		to: number;
	};

	export const presets = [
		{ id: '1h', label: 'Last hour', seconds: 3600 },
		{ id: '24h', label: 'Last 24 hours', seconds: 86400 },
		{ id: '7d', label: 'Last 7 days', seconds: 7 * 86400 },
		{ id: '30d', label: 'Last 30 days', seconds: 30 * 86400 },
		{ id: '90d', label: 'Last 90 days', seconds: 90 * 86400 }
	];

	/** The range of a preset, ending now. */
	export function presetRange(id: string): Range {
		const p = presets.find((x) => x.id === id) ?? presets[1];
		const to = Math.ceil(Date.now() / 60000) * 60;
		return { preset: p.id, from: to - p.seconds, to };
	}
</script>

<script lang="ts">
	import { getLocalTimeZone, today, type DateValue } from '@internationalized/date';
	import type { DateRange } from 'bits-ui';
	import CalendarIcon from '@lucide/svelte/icons/calendar';
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { RangeCalendar } from '#lib/components/ui/range-calendar/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { cn } from '#lib/utils.js';

	let { value = $bindable() }: { value: Range } = $props();

	let open = $state(false);
	let picked = $state<DateRange | undefined>(undefined);
	const tz = getLocalTimeZone();
	const max = today(tz);

	const day = (s: number) => new Date(s * 1000).toLocaleDateString('en', { month: 'short', day: 'numeric', year: 'numeric' });
	const label = $derived(
		value.preset === 'custom' ? `${day(value.from)} – ${day(value.to - 1)}` : (presets.find((p) => p.id === value.preset)?.label ?? '')
	);

	function choose(id: string) {
		value = presetRange(id);
		open = false;
	}

	// A full day from the start of the first one to the end of the last one, never past now.
	function apply(range: DateRange | undefined) {
		if (!range?.start || !range?.end) return;
		const start = (range.start as DateValue).toDate(tz).getTime() / 1000;
		const end = Math.min((range.end as DateValue).add({ days: 1 }).toDate(tz).getTime() / 1000, Math.ceil(Date.now() / 60000) * 60);
		value = { preset: 'custom', from: start, to: end };
		open = false;
	}
</script>

<Popover.Root bind:open>
	<Popover.Trigger>
		{#snippet child({ props })}
			<Button {...props} variant="outline" size="sm" class="gap-2 font-normal">
				<CalendarIcon class="size-4 text-faint" />{label}
			</Button>
		{/snippet}
	</Popover.Trigger>
	<Popover.Content align="end" class="w-auto p-0">
		<div class="flex flex-col sm:flex-row">
			<ul class="grid content-start gap-0.5 border-b p-2 sm:border-r sm:border-b-0">
				{#each presets as p (p.id)}
					<li>
						<button
							type="button"
							class={cn('w-full rounded-sm px-2.5 py-1.5 text-left text-sm whitespace-nowrap hover:bg-hover', value.preset === p.id && 'bg-hover font-medium')}
							onclick={() => choose(p.id)}>{p.label}</button
						>
					</li>
				{/each}
			</ul>
			<RangeCalendar bind:value={picked} maxValue={max} numberOfMonths={2} onValueChange={apply} class="p-2" />
		</div>
	</Popover.Content>
</Popover.Root>
