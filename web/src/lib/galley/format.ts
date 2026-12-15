const numberFormat = new Intl.NumberFormat('en');

export function count(n: number | string | undefined): string {
	return n === undefined ? '–' : numberFormat.format(Number(n));
}

export function plural(n: number, singular: string, pluralForm = `${singular}s`): string {
	return `${count(n)} ${n === 1 ? singular : pluralForm}`;
}

/** A name made of lowercase letters, digits and sep, accents dropped: slug("Star Quest 2") is "star-quest-2". */
export function slug(text: string, sep = '-', fallback = 'item'): string {
	const out = text
		.normalize('NFKD')
		.replace(/[\u0300-\u036f]/g, '')
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, sep)
		.split(sep)
		.filter(Boolean)
		.join(sep);
	return out || fallback;
}

export function bytes(n: number | string | undefined): string {
	if (n === undefined) return '–';
	let value = Number(n);
	const units = ['B', 'KB', 'MB', 'GB', 'TB'];
	let i = 0;
	while (value >= 1024 && i < units.length - 1) {
		value /= 1024;
		i++;
	}
	return `${value.toFixed(value >= 10 || i === 0 ? 0 : 1)} ${units[i]}`;
}

export function date(unixSeconds: number): string {
	return new Date(unixSeconds * 1000).toLocaleString('en', { dateStyle: 'medium', timeStyle: 'short' });
}

export function relative(unixSeconds: number): string {
	const diff = Date.now() / 1000 - unixSeconds;
	const steps: [number, Intl.RelativeTimeFormatUnit][] = [
		[60, 'second'],
		[60, 'minute'],
		[24, 'hour'],
		[30, 'day'],
		[12, 'month'],
		[Infinity, 'year']
	];
	let value = diff;
	for (const [size, unit] of steps) {
		if (Math.abs(value) < size) {
			return new Intl.RelativeTimeFormat('en', { numeric: 'auto' }).format(-Math.round(value), unit);
		}
		value /= size;
	}
	return '';
}

export function percent(part: number, total: number): number {
	return total > 0 ? Math.round((part / total) * 100) : 0;
}

/** Classes of each environment: its dot, its badge, and the top border of the page header (none in dev). */
export const envStyles: Record<string, { dot: string; badge: string; strip: string }> = {
	dev: {
		dot: 'bg-success',
		badge: 'border-success/30 bg-success/10 text-success',
		strip: ''
	},
	staging: {
		dot: 'bg-warning',
		badge: 'border-warning/30 bg-warning/10 text-warning',
		strip: 'border-t-2 border-t-warning'
	},
	prod: {
		dot: 'bg-destructive',
		badge: 'border-destructive/30 bg-destructive/10 text-destructive',
		strip: 'border-t-2 border-t-destructive'
	}
};

/**
 * Time label of a chart: the date for daily steps, the hour otherwise, with the
 * date too once the range spans a day. long is for tooltips: always the date, and the year for daily steps.
 */
export function axisTime(t: number, step: number, spanDays: number, long = false): string {
	const d = new Date(t * 1000);
	const day = d.toLocaleDateString('en', { month: 'short', day: 'numeric', ...(long && step >= 86400 ? { year: 'numeric' } : {}) });
	if (step >= 86400) return day;
	const hm = d.toLocaleTimeString('en', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
	return long || spanDays >= 1 ? `${day} ${hm}` : hm;
}

/** Time span of a chart point, for its tooltip: Nov 26 12:55 – 13:00; the start alone for a minute or a day. */
export function axisRange(t: number, step: number, spanDays: number): string {
	const start = axisTime(t, step, spanDays, true);
	if (step <= 60 || step >= 86400) return start;
	const end = new Date((t + step) * 1000).toLocaleTimeString('en', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
	return `${start} – ${end}`;
}

/** The name of a Typesense node: its host, without the default port. */
export function nodeName(url: string): string {
	try {
		const u = new URL(url);
		return u.port === '8108' ? u.hostname : u.host;
	} catch {
		return url;
	}
}

/** A figure with one decimal under 10 and none above, then its unit: 3.2 ms, 42 %. */
export function fixed(v: number, unit: string): string {
	return `${v.toFixed(v < 10 && v > 0 ? 1 : 0)}${unit}`;
}

/** CPU in cores, precise enough for an idle container. */
export function cores(v: number): string {
	return v === 0 ? '0' : v < 0.01 ? v.toFixed(3) : v < 1 ? v.toFixed(2) : v.toFixed(1);
}
