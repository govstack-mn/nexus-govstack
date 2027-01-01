// Every colour of a page from one colour of a person's own, as Dashmason takes them (../parts/LICENSE): the hue stays,
// the lightness is fixed and the strength has a limit.
import type { Both } from './palettes';

type Lch = [light: number, strength: number, hue: number];

const curve = (one: number) => (one <= 0.04045 ? one / 12.92 : ((one + 0.055) / 1.055) ** 2.4);
const back = (one: number) => Math.round(255 * Math.min(1, Math.max(0, one <= 0.0031308 ? one * 12.92 : 1.055 * one ** (1 / 2.4) - 0.055)));

/** toLch is the lightness, the strength and the hue of a colour (#rrggbb), as oklch counts them. */
export function toLch(hex: string): Lch {
  const [r, g, b] = [1, 3, 5].map((at) => curve(parseInt(hex.slice(at, at + 2), 16) / 255)) as Lch;
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const x = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const y = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, Math.hypot(x, y), Math.atan2(y, x)];
}

/** toHex is the same the other way. A strength that a screen cannot show is taken back, so that the lightness stays. */
export function toHex(light: number, strength: number, hue: number): string {
  for (let c = strength; ; c -= 0.004) {
    const x = Math.max(0, c) * Math.cos(hue);
    const y = Math.max(0, c) * Math.sin(hue);
    const l = (light + 0.3963377774 * x + 0.2158037573 * y) ** 3;
    const m = (light - 0.1055613458 * x - 0.0638541728 * y) ** 3;
    const s = (light - 0.0894841775 * x - 1.291485548 * y) ** 3;
    const rgb = [
      4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
      -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
      -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
    ];
    if (c <= 0 || rgb.every((one) => one >= -0.002 && one <= 1.002)) return `#${rgb.map((one) => back(one).toString(16).padStart(2, '0')).join('')}`;
  }
}

/** fromOwn is the names of the colours that follow from one; the page and the words come with them. */
export function fromOwn(brand: string): Both {
  const [light, strength, hue] = toLch(brand);
  const step = (l: number, most: number) => toHex(l, Math.min(strength, most), hue);
  // The colour for what waits is a coral; beside a red or an orange it is a gold.
  const red = strength > 0.04 && hue > 0.08 && hue < 1.14;
  return [
    {
      brand,
      c1: step(Math.min(light, 0.5), 1),
      'on-c1': '#ffffff',
      c2: step(0.7, 0.16),
      'on-c2': '#15172a',
      c3: step(0.87, 0.07),
      'on-c3': '#15172a',
      c4: red ? '#ffb52e' : '#ff6a45',
      'on-c4': '#15172a',
      c5: step(0.21, 0.09),
      'on-c5': '#ffffff',
      page: step(0.952, 0.008),
      card: '#ffffff',
      'card-2': step(0.957, 0.01),
      soft: step(0.945, 0.025),
      text: step(0.21, 0.03),
      muted: step(0.47, 0.03),
      line: step(0.9, 0.012),
      'line-strong': step(0.6, 0.03),
      lead: 'var(--ui-c1)',
    },
    {
      brand,
      c1: step(Math.min(0.55, Math.max(0.5, light)), 0.24),
      'on-c1': '#ffffff',
      c2: step(0.77, 0.12),
      'on-c2': '#0e0f1d',
      c3: step(0.94, 0.03),
      'on-c3': '#0e0f1d',
      c4: red ? '#ffc24a' : '#ff7d5a',
      'on-c4': '#0e0f1d',
      c5: step(0.37, 0.08),
      'on-c5': '#ffffff',
      page: step(0.175, 0.02),
      card: step(0.22, 0.035),
      'card-2': step(0.285, 0.055),
      soft: step(0.3, 0.07),
      text: step(0.96, 0.008),
      muted: step(0.76, 0.03),
      line: step(0.34, 0.04),
      'line-strong': step(0.58, 0.05),
      lead: 'var(--ui-c1)',
    },
  ];
}
