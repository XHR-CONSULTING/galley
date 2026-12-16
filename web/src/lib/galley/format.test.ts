import { afterEach, describe, expect, it, vi } from 'vitest';
import { axisRange, axisTime, bytes, cores, count, date, envStyles, fixed, galleyVersion, nodeName, percent, plural, relative, slug } from './format';

// ICU puts narrow no-break spaces in some date formats; compare with plain spaces.
const spaces = (s: string) => s.replace(/[  ]/g, ' ');
const unix = (iso: string) => Date.parse(iso) / 1000;

describe('count', () => {
	it('groups thousands', () => {
		expect(count(1234567)).toBe('1,234,567');
		expect(count(999)).toBe('999');
	});

	it('accepts numbers sent as strings', () => {
		expect(count('12000')).toBe('12,000');
	});

	it('shows a dash for a missing figure', () => {
		expect(count(undefined)).toBe('–');
	});
});

describe('plural', () => {
	it('uses the singular for exactly one', () => {
		expect(plural(1, 'document')).toBe('1 document');
	});

	it('adds an s otherwise, zero included', () => {
		expect(plural(0, 'document')).toBe('0 documents');
		expect(plural(2500, 'document')).toBe('2,500 documents');
	});

	it('takes an irregular plural', () => {
		expect(plural(3, 'entry', 'entries')).toBe('3 entries');
	});
});

describe('slug', () => {
	it('lowercases and joins words with dashes', () => {
		expect(slug('Star Quest 2')).toBe('star-quest-2');
	});

	it('drops accents', () => {
		expect(slug('Crème Brûlée à Noël')).toBe('creme-brulee-a-noel');
	});

	it('collapses runs of other characters and trims them at both ends', () => {
		expect(slug('  --Hello,   World!!  ')).toBe('hello-world');
	});

	it('takes another separator', () => {
		expect(slug('Products 2026', '_')).toBe('products_2026');
	});

	it('falls back when nothing is left', () => {
		expect(slug('')).toBe('item');
		expect(slug('日本語')).toBe('item');
		expect(slug('!!!', '_', 'collection')).toBe('collection');
	});
});

describe('bytes', () => {
	it('shows bytes without decimals', () => {
		expect(bytes(0)).toBe('0 B');
		expect(bytes(1023)).toBe('1023 B');
	});

	it('uses one decimal under 10 of a unit, none above', () => {
		expect(bytes(1024)).toBe('1.0 KB');
		expect(bytes(1536)).toBe('1.5 KB');
		expect(bytes(10 * 1024)).toBe('10 KB');
		expect(bytes(5.25 * 1024 ** 3)).toBe('5.3 GB');
	});

	it('stops at terabytes', () => {
		expect(bytes(2048 * 1024 ** 4)).toBe('2048 TB');
	});

	it('accepts strings and shows a dash for a missing figure', () => {
		expect(bytes('2048')).toBe('2.0 KB');
		expect(bytes(undefined)).toBe('–');
	});
});

describe('date', () => {
	it('shows a medium date and a short time', () => {
		expect(spaces(date(unix('2026-11-26T14:05:00Z')))).toBe('Nov 26, 2026, 2:05 PM');
	});
});

describe('relative', () => {
	const now = unix('2026-12-16T12:00:00Z');

	afterEach(() => {
		vi.useRealTimers();
	});

	const ago = (seconds: number) => {
		vi.useFakeTimers();
		vi.setSystemTime(now * 1000);
		return relative(now - seconds);
	};

	it('says now for the current second', () => {
		expect(ago(0)).toBe('now');
	});

	it('picks the largest unit under its limit', () => {
		expect(ago(30)).toBe('30 seconds ago');
		expect(ago(5 * 60)).toBe('5 minutes ago');
		expect(ago(3 * 3600)).toBe('3 hours ago');
		expect(ago(86400)).toBe('yesterday');
		expect(ago(10 * 86400)).toBe('10 days ago');
		expect(ago(90 * 86400)).toBe('3 months ago');
		expect(ago(3 * 365 * 86400)).toBe('3 years ago');
	});

	it('speaks of the future for a time ahead', () => {
		expect(ago(-2 * 3600)).toBe('in 2 hours');
	});
});

describe('percent', () => {
	it('rounds to a whole percent', () => {
		expect(percent(1, 3)).toBe(33);
		expect(percent(2, 3)).toBe(67);
		expect(percent(5, 5)).toBe(100);
	});

	it('is 0 when the total is 0 or less, instead of dividing by zero', () => {
		expect(percent(5, 0)).toBe(0);
		expect(percent(5, -1)).toBe(0);
	});
});

describe('envStyles', () => {
	it('has a dot color for each known environment', () => {
		expect(Object.keys(envStyles)).toEqual(['dev', 'staging', 'prod']);
		expect(envStyles.prod.dot).toBe('bg-destructive');
	});
});

describe('axisTime', () => {
	const t = unix('2026-11-26T12:55:00Z');

	it('shows the hour alone for a range within a day', () => {
		expect(axisTime(t, 300, 0.5)).toBe('12:55');
	});

	it('adds the date once the range spans a day', () => {
		expect(axisTime(t, 300, 1)).toBe('Nov 26 12:55');
	});

	it('shows the date alone for daily steps', () => {
		expect(axisTime(t, 86400, 30)).toBe('Nov 26');
	});

	it('always shows the date in tooltips, and the year for daily steps', () => {
		expect(axisTime(t, 300, 0.5, true)).toBe('Nov 26 12:55');
		expect(axisTime(t, 86400, 30, true)).toBe('Nov 26, 2026');
	});

	it('uses a 24-hour clock', () => {
		expect(axisTime(unix('2026-11-26T00:05:00Z'), 60, 0)).toBe('00:05');
		expect(axisTime(unix('2026-11-26T23:05:00Z'), 60, 0)).toBe('23:05');
	});
});

describe('axisRange', () => {
	const t = unix('2026-11-26T12:55:00Z');

	it('shows the start and end of a point', () => {
		expect(axisRange(t, 300, 0.5)).toBe('Nov 26 12:55 – 13:00');
	});

	it('shows the start alone for a minute step', () => {
		expect(axisRange(t, 60, 0.5)).toBe('Nov 26 12:55');
	});

	it('shows the day alone for a daily step', () => {
		expect(axisRange(t, 86400, 30)).toBe('Nov 26, 2026');
	});
});

describe('nodeName', () => {
	it('drops the default Typesense port', () => {
		expect(nodeName('http://typesense-1:8108')).toBe('typesense-1');
	});

	it('keeps any other port', () => {
		expect(nodeName('http://typesense-1:9108')).toBe('typesense-1:9108');
	});

	it('shows the host of a URL on the scheme default port', () => {
		expect(nodeName('https://search.example.com')).toBe('search.example.com');
		expect(nodeName('https://search.example.com:443/path')).toBe('search.example.com');
	});

	it('returns what is not a URL as is', () => {
		expect(nodeName('not a url')).toBe('not a url');
		expect(nodeName('')).toBe('');
	});

	it('expects a scheme: a bare host:port parses as a URL with an empty host', () => {
		expect(nodeName('typesense-1:8108')).toBe('');
	});
});

describe('fixed', () => {
	it('keeps one decimal under 10', () => {
		expect(fixed(3.24, ' ms')).toBe('3.2 ms');
		expect(fixed(0.04, ' ms')).toBe('0.0 ms');
	});

	it('drops decimals from 10 up, and for zero', () => {
		expect(fixed(42.6, ' %')).toBe('43 %');
		expect(fixed(10, '')).toBe('10');
		expect(fixed(0, ' ms')).toBe('0 ms');
	});
});

describe('cores', () => {
	it('shows zero as 0', () => {
		expect(cores(0)).toBe('0');
	});

	it('is more precise the smaller the figure', () => {
		expect(cores(0.0042)).toBe('0.004');
		expect(cores(0.256)).toBe('0.26');
		expect(cores(3.14159)).toBe('3.1');
	});
});

describe('galleyVersion', () => {
	it('prefixes a release with v, whether the build gave it with or without', () => {
		expect(galleyVersion('0.6.0')).toBe('Galley v0.6.0');
		expect(galleyVersion('v0.6.0')).toBe('Galley v0.6.0');
		expect(galleyVersion('v0.7.0-rc.1')).toBe('Galley v0.7.0-rc.1');
	});

	it('shows a commit or a dev build as given', () => {
		expect(galleyVersion('dev')).toBe('Galley dev');
		expect(galleyVersion('a0c9871')).toBe('Galley a0c9871');
	});

	it('shows nothing without a version', () => {
		expect(galleyVersion(undefined)).toBe('');
		expect(galleyVersion('')).toBe('');
	});
});
