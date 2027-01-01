/** The shapes that more than one design uses. Everything counts in pixels. No React in here. */

export type Point = [x: number, y: number];

const round = (value: number) => +value.toFixed(2);
export const at = (x: number, y: number) => `${round(x)} ${round(y)}`;

/** About how wide a text is, rather too wide than too narrow. It needs no browser, so a server draws the same. */
export function widthOf(text: string, size: number, bold = false): number {
  const width = [...text].reduce((sum, letter) => {
    if (/[\s.,:;'|ijl]/.test(letter)) return sum + 4.2;
    if (letter > '\u2e7f') return sum + 15;
    if (/[mwMNOQW%@]/.test(letter)) return sum + 13;
    if (/[-−()frt]/.test(letter)) return sum + 6;
    return sum + (/[a-z]/.test(letter) ? 7.8 : 9.2);
  }, 0);
  return ((width * size) / 14) * (bold ? 1.05 : 1);
}

/** A smooth curve that goes exactly through every point. It begins flat and goes on after its end with this slope. */
export function curveThrough(points: Point[], slope = 0): (x: number) => number {
  const end = points.length - 1;
  const [endX, endY] = points[end]!;
  if (!end) return () => endY;
  const xs = points.map(([x]) => x);
  const ys = points.map(([, y]) => y);
  const widths = xs.slice(1).map((x, i) => x - xs[i]!);
  const climbs = ys.slice(1).map((y, i) => (y - ys[i]!) / widths[i]!);

  // A cubic spline: one bend for each point, so that slope and bend are the same on both sides of it
  const share = [0.5];
  const rest = [(1.5 * climbs[0]!) / widths[0]!];
  for (let i = 1; i < end; i++) {
    const line = 2 * (xs[i + 1]! - xs[i - 1]!) - widths[i - 1]! * share[i - 1]!;
    share[i] = widths[i]! / line;
    rest[i] = (3 * (climbs[i]! - climbs[i - 1]!) - widths[i - 1]! * rest[i - 1]!) / line;
  }
  const bends: number[] = [];
  const wide = widths[end - 1]!;
  bends[end] = (3 * slope - 3 * climbs[end - 1]! - wide * rest[end - 1]!) / (wide * (2 - share[end - 1]!));
  for (let i = end - 1; i >= 0; i--) bends[i] = rest[i]! - share[i]! * bends[i + 1]!;

  return (x) => {
    if (x > endX) return endY + slope * (x - endX);
    const next = xs.findIndex((one, i) => i > 0 && x <= one);
    const i = Math.max(0, next - 1);
    const way = Math.max(0, x - xs[i]!);
    const start = climbs[i]! - (widths[i]! * (bends[i + 1]! + 2 * bends[i]!)) / 3;
    return ys[i]! + way * (start + way * (bends[i]! + (way * (bends[i + 1]! - bends[i]!)) / (3 * widths[i]!)));
  };
}

/** A band along a curve, `half` thick on each side. */
export function bandAlong(y: (x: number) => number, from: number, to: number, half: number): string {
  const arc = `A${round(half)} ${round(half)} 0 0 1 `;
  // One number is a round spot
  if (to - from < 1) return `M${at(from - half, y(from))}${arc}${at(from + half, y(from))}${arc}${at(from - half, y(from))}Z`;
  const count = Math.ceil((to - from) / 1.5);
  const upper: string[] = [];
  const lower: string[] = [];
  for (let i = 0; i <= count; i++) {
    const x = from + ((to - from) * i) / count;
    const climb = y(x + 0.25) - y(x - 0.25);
    const length = Math.hypot(1, 2 * climb);
    const up = half * length ** 0.7;
    upper.push(at(x, y(x) - up));
    lower.unshift(at(x, y(x) + up));
  }
  return `M${upper.join('L')}L${lower.join('L')}Z`;
}
