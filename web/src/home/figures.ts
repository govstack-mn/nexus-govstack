import { day } from '../lib/date';

const DAY = 86_400_000;

/** perDay is how many of the moments fall on each of the last seven days in Ulaanbaatar, today last: 12.20, 3. */
export function perDay(moments: string[], now = new Date()): { x: string; y: number }[] {
  const counted = new Map<string, number>();
  for (const at of moments) if (known(at)) counted.set(day(at), (counted.get(day(at)) ?? 0) + 1);
  return Array.from({ length: 7 }, (_, i) => {
    const date = day(new Date(now.getTime() - (6 - i) * DAY).toISOString());
    return { x: date.slice(5), y: counted.get(date) ?? 0 };
  });
}

/** grown is how many there were at the end of each of the last seven months, this one last; who has no date was always there. */
export function grown(joined: string[], now = new Date()): number[] {
  const [year, month] = day(now.toISOString()).split('.').map(Number) as [number, number, number];
  const months = joined.map((at) => (known(at) ? day(at).slice(0, 7) : ''));
  return Array.from({ length: 7 }, (_, i) => {
    const at = year * 12 + month - 1 - (6 - i);
    const last = `${Math.floor(at / 12)}.${String((at % 12) + 1).padStart(2, '0')}`;
    return months.filter((m) => m <= last).length;
  });
}

const known = (at: string) => !Number.isNaN(Date.parse(at));
