/**
 * Chrome knows no Mongolian dates and writes English ones where it is asked for
 * them, and the charts (../parts) ask the browser. This teaches Intl the words,
 * for the language 'mn' alone, so that every browser writes the same.
 */
const long = ['Ням', 'Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба'];
const short = ['Ня', 'Да', 'Мя', 'Лх', 'Пү', 'Ба', 'Бя'];
const english = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const units: Record<string, string> = { second: 'сек', minute: 'мин', hour: 'цаг', day: 'хоног', month: 'сар', year: 'жил' };
const near: Record<string, string> = { day: 'өнөөдөр', week: 'энэ долоо хоног', month: 'энэ сар', quarter: 'энэ улирал', year: 'энэ жил', hour: 'энэ цаг' };

const isMongolian = (locale: unknown) => /^mn\b/i.test(String(Array.isArray(locale) ? locale[0] : locale));

/** written puts the pieces of a date in the order of the language: 2026 оны 12-р сарын 31, Пү 18:00. */
function written(date: Date | number | undefined, options: Intl.DateTimeFormatOptions, Plain: typeof Intl.DateTimeFormat) {
  const { dateStyle, timeStyle, timeZone } = options;
  const asked = dateStyle
    ? { year: 'numeric', month: 'short', day: 'numeric', ...(dateStyle === 'full' && { weekday: 'long' }) }
    : Object.fromEntries(['weekday', 'year', 'month', 'day', 'hour', 'minute'].map((k) => [k, options[k as 'day']]).filter(([, v]) => v));
  const wanted: Intl.DateTimeFormatOptions = { ...asked, ...(timeStyle && { hour: '2-digit', minute: '2-digit' }) };
  if (Object.keys(wanted).length === 0) Object.assign(wanted, { year: 'numeric', month: 'numeric', day: 'numeric' });
  const parts = new Plain('en-GB', {
    timeZone,
    weekday: 'short',
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(date);
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
  const words: string[] = [];
  if (wanted.year) words.push(wanted.month ? `${get('year')} оны` : get('year'));
  if (wanted.month) words.push(`${Number(get('month'))}${wanted.day ? '-р сарын' : wanted.month === 'long' || wanted.year ? '-р сар' : ' сар'}`);
  if (wanted.day) words.push(String(Number(get('day'))));
  const weekday = (wanted.weekday === 'long' ? long : short)[english.indexOf(get('weekday'))]!;
  const text = [words.join(' '), wanted.weekday ? weekday : ''].filter(Boolean).join(', ');
  const time = wanted.hour ? `${get('hour')}:${wanted.minute ? get('minute') : '00'}` : '';
  return [text, time].filter(Boolean).join(' ');
}

/** teach is called once, before anything is drawn. */
export function teach(intl: typeof Intl = Intl) {
  const { DateTimeFormat, NumberFormat, RelativeTimeFormat, ListFormat } = intl;

  const Dates = function (locale?: string | string[], options: Intl.DateTimeFormatOptions = {}) {
    if (!isMongolian(locale)) return new DateTimeFormat(locale, options);
    const made = new DateTimeFormat('en-GB', { ...options, ...(options.hour && { hourCycle: 'h23' as const }) });
    const format = (date?: Date | number) => written(date, options, DateTimeFormat);
    Object.defineProperty(made, 'format', { value: format });
    Object.defineProperty(made, 'formatToParts', { value: (date?: Date | number) => [{ type: 'literal', value: format(date) }] });
    return made;
  };
  const Numbers = function (locale?: string | string[], options: Intl.NumberFormatOptions = {}) {
    const unit = options.style === 'unit' && isMongolian(locale) ? units[options.unit ?? ''] : undefined;
    if (!unit) return new NumberFormat(locale, options);
    const { style: _, unit: __, unitDisplay: ___, ...rest } = options;
    const made = new NumberFormat(locale, rest);
    const number = made.formatToParts.bind(made) as (value: number) => Intl.NumberFormatPart[];
    const toParts = (value: number) => [...number(value), { type: 'literal' as const, value: ' ' }, { type: 'unit' as const, value: unit }];
    Object.defineProperty(made, 'format', {
      value: (value: number) =>
        number(value)
          .map((p) => p.value)
          .join('') + ` ${unit}`,
    });
    return Object.defineProperty(made, 'formatToParts', { value: toParts });
  };
  const Nearby = function (locale?: string | string[], options?: Intl.RelativeTimeFormatOptions) {
    const made = new RelativeTimeFormat(locale, options);
    if (!isMongolian(locale)) return made;
    const plain = made.format.bind(made);
    return Object.defineProperty(made, 'format', {
      value: (value: number, unit: Intl.RelativeTimeFormatUnit) => (value === 0 && near[unit.replace(/s$/, '')]) || plain(value, unit),
    });
  };
  const Lists = function (locale?: string | string[], options?: Intl.ListFormatOptions) {
    const made = new ListFormat(locale, options);
    return isMongolian(locale) ? Object.defineProperty(made, 'format', { value: (list: Iterable<string>) => [...list].join(', ') }) : made;
  };
  for (const [name, taught, was] of [
    ['DateTimeFormat', Dates, DateTimeFormat],
    ['NumberFormat', Numbers, NumberFormat],
    ['RelativeTimeFormat', Nearby, RelativeTimeFormat],
    ['ListFormat', Lists, ListFormat],
  ] as const) {
    Object.setPrototypeOf(taught, was);
    (taught as { prototype: unknown }).prototype = was.prototype;
    Object.defineProperty(intl, name, { value: taught, configurable: true, writable: true });
  }
}
