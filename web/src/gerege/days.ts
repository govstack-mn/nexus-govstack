import { day, stamp } from '../lib/date';

const DAY = 86_400_000;

/** A day of the strip: its date as 2026.12.20, its number, its month and its day of the week, Sunday first. */
export type Day = { date: string; number: number; month: number; weekday: number };

/** dayAt is the day so many days from today, in Ulaanbaatar. */
export function dayAt(offset: number, now = new Date()): Day {
  const date = day(new Date(now.getTime() + offset * DAY).toISOString());
  const [y, m, d] = date.split('.').map(Number) as [number, number, number];
  return { date, number: d, month: m, weekday: new Date(Date.UTC(y, m - 1, d)).getUTCDay() };
}

/** on are those that were begun on a day, the earliest first, each with its time. */
export function on<T extends { created_at: string }>(list: T[], date: string): (T & { time: string })[] {
  return list
    .filter((one) => !Number.isNaN(Date.parse(one.created_at)))
    .map((one) => ({ ...one, at: stamp(one.created_at) }))
    .filter((one) => one.at.startsWith(date))
    .sort((a, b) => a.at.localeCompare(b.at))
    .map(({ at, ...one }) => ({ ...(one as unknown as T), time: at.slice(11) }));
}
