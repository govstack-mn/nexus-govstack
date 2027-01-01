import { teach } from './mongolian';

describe('dates in Mongolian', () => {
  const intl = Object.create(Intl) as typeof Intl;
  Object.assign(intl, {});
  teach(intl);
  const at = new Date('2026-12-31T18:05:00Z');
  const say = (options: Intl.DateTimeFormatOptions) => new intl.DateTimeFormat('mn', { timeZone: 'UTC', ...options }).format(at);

  it('have the words and the order of the language', () => {
    expect(say({ month: 'short' })).toBe('12 сар');
    expect(say({ month: 'long' })).toBe('12-р сар');
    expect(say({ month: 'short', day: 'numeric' })).toBe('12-р сарын 31');
    expect(say({ weekday: 'short', month: 'short', day: 'numeric' })).toBe('12-р сарын 31, Пү');
    expect(say({ dateStyle: 'medium' })).toBe('2026 оны 12-р сарын 31');
    expect(say({ weekday: 'long' })).toBe('Пүрэв');
    expect(say({ hour: 'numeric' })).toBe('18:00');
    expect(say({ hour: 'numeric', minute: '2-digit' })).toBe('18:05');
  });

  it('leave amounts of time and the other languages right', () => {
    expect(new intl.NumberFormat('mn', { style: 'unit', unit: 'minute', unitDisplay: 'long' }).format(64)).toBe('64 мин');
    expect(new intl.RelativeTimeFormat('mn', { numeric: 'auto' }).format(0, 'month')).toBe('энэ сар');
    expect(new intl.DateTimeFormat('en-GB', { timeZone: 'UTC', month: 'long' }).format(at)).toBe('December');
    expect(new intl.NumberFormat('en-GB').format(1234)).toBe('1,234');
  });
});
