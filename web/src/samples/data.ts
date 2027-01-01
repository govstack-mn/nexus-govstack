/**
 * Made-up figures for the sample charts (Samples.tsx): nobody's real work. All of
 * them come from one count, how many services were given on a day, so that the
 * sums of one chart are the sums of another. The same day always gives the same.
 */
const DAY = 86_400_000;

/** iso is a day in Ulaanbaatar, so many days before the one it is: 2026-12-31. */
export const iso = (ago: number, now = new Date()) => new Date(now.getTime() + 8 * 3_600_000 - ago * DAY).toISOString().slice(0, 10);

/** chance is a steady number from 0 to 1 for a word. */
function chance(word: string) {
  let h = 2166136261;
  for (const c of word) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  h = Math.imul(h ^ (h >>> 15), 2246822507);
  return ((h ^ (h >>> 13)) >>> 0) / 4294967296;
}

/** served is how many services were given on a day: few at the weekend and in July, more from year to year. */
export function served(date: string) {
  const at = new Date(`${date}T00:00Z`);
  const weekend = [0, 6].includes(at.getUTCDay()) ? 0.28 : 1;
  const season = [1.04, 0.86, 1.06, 1.1, 1.02, 0.94, 0.62, 0.84, 1.16, 1.2, 1.12, 1.08][at.getUTCMonth()]!;
  const growth = 1 + (at.getUTCFullYear() - 2026) * 0.22;
  return Math.round(410 * weekend * season * growth * (0.84 + 0.32 * chance(date)));
}

/** days are the last so many whole days, yesterday last. */
export const days = (count: number, skip = 0, now = new Date()) =>
  Array.from({ length: count }, (_, i) => iso(count - i + skip, now)).map((x) => ({ x, y: served(x) }));

/** month is a month as far before this one as said: 2026-12. */
export function month(ago: number, now = new Date()) {
  const [y, m] = iso(0, now).split('-').map(Number) as [number, number];
  const at = y * 12 + m - 1 - ago;
  return `${Math.floor(at / 12)}-${String((at % 12) + 1).padStart(2, '0')}`;
}

/** servedIn is the sum of the days of a month. */
export function servedIn(name: string) {
  const [y, m] = name.split('-').map(Number) as [number, number];
  const length = new Date(Date.UTC(y, m, 0)).getUTCDate();
  return Array.from({ length }, (_, i) => served(`${name}-${String(i + 1).padStart(2, '0')}`)).reduce((a, b) => a + b, 0);
}

/** months are the last so many whole months, the one before this last. */
export const months = (count: number, now = new Date()) => Array.from({ length: count }, (_, i) => month(count - i, now));

/** split shares a whole out by weights that drift from month to month; the last part takes what is left over by rounding. */
export function split(whole: number, weights: number[], word: string) {
  const own = weights.map((w, i) => w * (0.9 + 0.2 * chance(`${word}/${i}`)));
  const all = own.reduce((a, b) => a + b, 0);
  const parts = own.map((w) => Math.round((whole * w) / all));
  parts[parts.length - 1]! += whole - parts.reduce((a, b) => a + b, 0);
  return parts;
}

/** How a day falls on its hours, from 8 to 18. */
const hours = [3, 9, 14, 15, 8, 6, 12, 14, 11, 6, 2];
export const hourly = (date: string) => split(served(date), hours, date).map((y, i) => ({ x: `${date}T${String(i + 8).padStart(2, '0')}:00`, y }));
