import { useAtomValue } from 'jotai';
import { atomWithStorage } from 'jotai/utils';
import { usePlatform } from '../lib/platform';
import { calm, dressed, keptLook, lookAtom, useDark, type Look } from '../lib/theme';
import { PAIRS, STYLES } from './palettes';
import { fromOwn } from './own';
import { setCorner } from '../parts/shape';

/** A tint is a ready pair of colours or a colour of the person's own (#rrggbb); empty is the look's. */
export const tints = Object.keys(PAIRS);
export const isOwn = (tint: unknown): tint is string => typeof tint === 'string' && /^#[0-9a-f]{6}$/.test(tint);
export const tintAtom = atomWithStorage('nexus.tint', '');

/** An amount is how strong the colour of the large areas is. */
export const amounts = ['white', 'quiet', 'soft', 'full'] as const;
export type Amount = (typeof amounts)[number];
export const amountAtom = atomWithStorage<Amount>('nexus.amount', 'full');

type Names = Record<string, string>;

/** names are the colours and shapes of a look in a tint, by Dashmason's names; none for a look that stands in styles.css and soft.css. */
export function names(look: Look, tint: string, dark: boolean): Names | undefined {
  const at = dark || look === 'modern-dark' ? 1 : 0;
  const pair = isOwn(tint) ? fromOwn(tint)[at] : PAIRS[tint]?.[at];
  if (calm(look)) return pair;
  const style = STYLES[look]!;
  if (!pair) return style.own[at];
  const kept = Object.fromEntries(
    Object.entries(style.kept[at]).map(([name, value]) => [name, value.replace(/var\(--pair-([\w-]+)\)/g, (_, one: string) => pair[one] ?? pair.soft!)]),
  );
  return { ...pair, ...kept };
}

const SERIF = "'Source Serif 4 Variable', Georgia, serif";
const INTER = "'Inter Variable', 'Manrope Variable', sans-serif";
const APPLE = `-apple-system, BlinkMacSystemFont, ${INTER}`;
const ROUND = "'Nunito Variable', 'Manrope Variable', sans-serif";

/** rings is public/rings.svg, the drawing of the sign-in page, in other colours. */
function rings(brand: string, now: string) {
  const near = `color-mix(in srgb, ${brand} 86%, white)`;
  const far = `color-mix(in srgb, ${brand} 93%, white)`;
  const ring = (r: number, colour: string, width: number) => `<circle cx="400" cy="300" r="${r}" stroke="${colour}" stroke-width="${width}"/>`;
  const drawing =
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 320" fill="none"><circle cx="400" cy="300" r="90" fill="${near}"/>` +
    `${ring(165, near, 46)}${ring(262, far, 54)}<path d="M235 300a165 165 0 0 1 165-165" stroke="${now}" stroke-width="46"/></svg>`;
  return `url("data:image/svg+xml,${encodeURIComponent(drawing)}")`;
}

/** variables are the same as the page's own: --ui-… for the parts, --color-… and the corners for everything else. */
export function variables(look: Look, tint: string, dark: boolean): Names {
  const n = names(look, tint, dark);
  if (!n) return {};
  const out: Names = Object.fromEntries(Object.entries(n).map(([name, value]) => [`--ui-${name}`, value]));
  const clear = n.line?.startsWith('rgba');
  Object.assign(out, {
    '--color-brand': n.c1,
    '--color-primary': n.c1,
    '--color-primary-strong': `oklch(from ${n.c1} calc(l - 0.06) c h)`,
    '--color-link': dark || look === 'modern-dark' ? (n.done ?? n.c2) : n.c1,
    '--color-highlight': n.c4,
    '--rings': rings(n.c1!, n.c4!),
    '--color-deep': n.c5,
    '--color-sky': n.c2,
    '--color-pale': n.c3,
    '--color-accent': n.soft,
    '--color-page': n.page,
    '--color-muted': n['card-2'],
    '--color-card': n.card,
    '--color-ink': n.text,
    '--color-ink-muted': n.muted,
    '--color-ink-subtle': n.muted,
    '--color-line': clear ? `color-mix(in srgb, ${n['line-strong']} 32%, ${n.card})` : n.line,
    '--color-line-strong': n['line-strong'],
    '--soft-blue': `color-mix(in srgb, ${n.c2} 20%, transparent)`,
    '--soft-amber': `color-mix(in srgb, ${n.c4} 14%, transparent)`,
  });
  if (!calm(look)) {
    const corner = Number(n.corner);
    const px = (size: number) => `${Math.round(size * corner * 10) / 10}px`;
    Object.assign(out, {
      '--radius-card': n.radius,
      '--radius-pin': n['radius-small'],
      '--radius-mine': n.radius,
      '--radius-md': px(6),
      '--radius-lg': px(8),
      '--radius-xl': px(12),
      '--radius-2xl': px(16),
      '--radius-3xl': px(24),
    });
    if (look === 'editorial') out['--font-head'] = SERIF;
    if (look === 'gerege') {
      out['--font-head'] = out['--font-sans'] = INTER;
      out['--keys'] = /Mac|iPhone|iPad/.test(navigator.platform) ? "'⌘ K'" : "'Ctrl K'";
    }
    if (look === 'crystal') out['--font-head'] = out['--font-sans'] = APPLE;
    if (look === 'playful-clay') out['--font-head'] = out['--font-sans'] = ROUND;
  }
  return Object.fromEntries(Object.entries(out).filter(([, value]) => value !== undefined));
}

export type Worn = { look: Look; tint: string; amount: Amount; dark: boolean; style: Names };

/** useWorn is what the page wears now: the person's choices, and where there is none the platform's look. */
export function useWorn(): Worn {
  const look = dressed(useAtomValue(lookAtom), usePlatform().look ?? keptLook());
  const chosen = useAtomValue(tintAtom);
  const tint = isOwn(chosen) || tints.includes(chosen) ? chosen : '';
  const asked = useAtomValue(amountAtom);
  const amount = amounts.includes(asked) ? asked : 'full';
  const night = useDark();
  const dark = night || look === 'modern-dark';
  return { look, tint, amount, dark, style: variables(look, tint, dark) };
}

let put: string[] = [];

/** wear puts it on <html>, where the style sheets read it. */
export function wear({ look, tint, amount, style }: Worn) {
  const root = document.documentElement;
  root.dataset.look = look;
  if (look === 'modern-dark') root.dataset.theme = 'dark';
  if (tint) root.dataset.tint = isOwn(tint) ? 'own' : tint;
  else delete root.dataset.tint;
  if (amount === 'full') delete root.dataset.amount;
  else root.dataset.amount = amount;
  for (const name of put) if (!(name in style)) root.style.removeProperty(name);
  for (const [name, value] of Object.entries(style)) root.style.setProperty(name, value);
  put = Object.keys(style);
  setCorner(calm(look) ? 1 : Number(style['--ui-corner']));
  void edges(look);
}

/** bends is whether the browser can bend what is behind glass. Only Chromium's can; Safari says so too, and then shows nothing. */
function bends(): boolean {
  const { userAgentData } = navigator as Navigator & { userAgentData?: { brands: { brand: string }[] } };
  return !!userAgentData?.brands.some(({ brand }) => brand === 'Chromium');
}

/** edges puts the filters of a look with lit edges into the page. */
async function edges(look: Look) {
  const there = document.getElementById('ui-edges');
  if (there?.dataset.look === look) return;
  if (calm(look) || !(look === 'crystal' ? bends() : STYLES[look]!.own[0]['lit-edge'])) return there?.remove();
  const { EDGES } = await import('./edges');
  if (document.documentElement.dataset.look !== look) return;
  document.getElementById('ui-edges')?.remove();
  document.body.insertAdjacentHTML(
    'beforeend',
    `<svg id="ui-edges" data-look="${look}" width="0" height="0" style="position:absolute" aria-hidden="true">${EDGES[look]}</svg>`,
  );
}

/** What a block's own style sheet (backend/pkg/blocksdk/look/look.css) calls the colours. */
const BLOCK = {
  ink: 'ink',
  muted: 'ink-muted',
  line: 'line',
  field: 'line-strong',
  page: 'page',
  card: 'card',
  quiet: 'muted',
  tint: 'accent',
  primary: 'link',
  button: 'primary',
  'button-strong': 'primary-strong',
  panel: 'primary',
  now: 'highlight',
  'now-tint': 'warn-soft',
  good: 'success',
  'good-tint': 'success-soft',
  danger: 'danger',
  'danger-tint': 'danger-soft',
};

/** colours are those of the page for an app in a frame, as #rrggbb; none while the look's own ones are worn, which the app has itself. */
export function colours(): Names | undefined {
  const root = document.documentElement;
  if (!root.style.getPropertyValue('--color-page')) return undefined;
  const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
  if (!pen) return undefined;
  const style = getComputedStyle(root);
  return Object.fromEntries(
    Object.entries(BLOCK).map(([name, ours]) => {
      pen.fillStyle = '#000';
      pen.fillStyle = style.getPropertyValue(`--color-${ours}`).trim();
      pen.fillRect(0, 0, 1, 1);
      const [r, g, b] = pen.getImageData(0, 0, 1, 1).data;
      return [name, `#${[r!, g!, b!].map((one) => one.toString(16).padStart(2, '0')).join('')}`];
    }),
  );
}
