import { grown, perDay } from './figures';

const now = new Date('2027-01-01T04:00:00Z');

it('counts the last seven days in Ulaanbaatar time', () => {
  // 17:00 UTC is the next day there.
  const week = perDay(['2026-12-31T17:00:00Z', '2026-12-31T10:00:00Z', '2026-12-01T10:00:00Z', ''], now);
  expect(week.map((d) => d.x)).toEqual(['12.26', '12.27', '12.28', '12.29', '12.30', '12.31', '01.01']);
  expect(week.map((d) => d.y)).toEqual([0, 0, 0, 0, 0, 1, 1]);
});

it('counts who was there at the end of each month', () => {
  expect(grown(['', '2026-10-05T00:00:00Z', '2026-12-31T17:00:00Z'], now)).toEqual([1, 1, 1, 2, 2, 2, 3]);
});
