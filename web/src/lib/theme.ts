import { useSyncExternalStore } from 'react';
import { useAtomValue } from 'jotai';
import { atomWithStorage } from 'jotai/utils';

export type Theme = 'system' | 'light' | 'dark';

/** themeAtom is the person's choice of light or dark; system follows the device. */
export const themeAtom = atomWithStorage<Theme>('nexus.theme', 'system');

/** apply puts the choice on <html>, where the stylesheet reads it. */
export function apply(theme: Theme) {
  if (theme === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

/** dark is whether the page is shown dark now. */
export const dark = () =>
  document.documentElement.dataset.theme === 'dark' ||
  (document.documentElement.dataset.theme !== 'light' && !!window.matchMedia?.('(prefers-color-scheme: dark)').matches);

const DARK = '(prefers-color-scheme: dark)';
const follow = (changed: () => void) => {
  const media = window.matchMedia?.(DARK);
  media?.addEventListener('change', changed);
  return () => media?.removeEventListener('change', changed);
};

/** useDark is dark, kept up to date with the person's choice and the device. */
export function useDark(): boolean {
  const theme = useAtomValue(themeAtom);
  const device = useSyncExternalStore(follow, () => !!window.matchMedia?.(DARK).matches);
  return theme === 'dark' || (theme !== 'light' && device);
}

/**
 * looks are the designs a platform can wear: bold is the one in styles.css,
 * soft (soft.css) the one of docs.nexus.gerege.net, and the others are
 * Dashmason's styles (../look). gerege has a menu and a home of its own too
 * (../gerege). People know the first three as Classic, Social and Glass:
 * crystal (../look/crystal.css) is the one shown as Glass, and glass, which is
 * Dashmason's, as Frosted. The names here are saved in browsers and settings, so
 * they stay. A new one is a name here and among the options of brand.look.
 */
export const looks = [
  'bold',
  'gerege',
  'crystal',
  'soft',
  'minimal',
  'editorial',
  'glass',
  'soft-tactile',
  'playful-clay',
  'neubrutalism',
  'aurora',
  'modern-dark',
] as const;
export type Look = (typeof looks)[number];
export const isLook = (value: unknown): value is Look => looks.some((l) => l === value);
/** calm is a look with a style sheet of its own. */
export const calm = (look: Look) => look === 'bold' || look === 'soft';

/** lookAtom is the person's own choice; empty is the platform's. */
export const lookAtom = atomWithStorage<Look | ''>('nexus.look', '');

/** mains are the three designs that a person changes between in their own menu. */
export const mains = ['bold', 'gerege', 'crystal'] as const;

const PLATFORMS = 'nexus.look.platform';
export const keptLook = () => localStorage.getItem(PLATFORMS);

/**
 * dressed is the person's look, or the platform's. The platform's is kept in
 * the browser, so that the next page does not start in another one while the
 * server is asked.
 */
export function dressed(own: unknown, platforms: unknown): Look {
  if (isLook(platforms)) localStorage.setItem(PLATFORMS, platforms);
  const kept = keptLook();
  return isLook(own) ? own : isLook(kept) ? kept : 'bold';
}

/** look is what the page wears now. */
export const look = (): Look => {
  const worn = document.documentElement.dataset.look;
  return isLook(worn) ? worn : 'bold';
};
