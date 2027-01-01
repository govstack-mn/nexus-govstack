import { days, hourly, iso, month, months, served, servedIn, split } from './data';

const now = new Date('2027-01-01T09:00:00+08:00');

describe('the made-up figures', () => {
  it('count days and months back from the day in Ulaanbaatar', () => {
    expect(iso(0, new Date('2026-12-31T17:00:00Z'))).toBe('2027-01-01');
    expect(days(2, 0, now).map((d) => d.x)).toEqual(['2026-12-30', '2026-12-31']);
    expect(month(0, now)).toBe('2027-01');
    expect(months(2, now)).toEqual(['2026-11', '2026-12']);
  });

  it('are the same every time, and add up', () => {
    expect(served('2026-12-30')).toBe(served('2026-12-30'));
    const december = Array.from({ length: 31 }, (_, i) => served(`2026-12-${String(i + 1).padStart(2, '0')}`)).reduce((a, b) => a + b, 0);
    expect(servedIn('2026-12')).toBe(december);
    expect(hourly('2026-12-30').reduce((a, p) => a + p.y, 0)).toBe(served('2026-12-30'));
    expect(split(1001, [3, 2, 1], 'x').reduce((a, b) => a + b, 0)).toBe(1001);
  });
});
