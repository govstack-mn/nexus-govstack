import { looks } from '../lib/theme';
import { toLch } from './own';
import { names, tints, variables, wear } from './wear';

/** How well words can be read, as WCAG counts it. */
function contrast(a: string, b: string) {
  const light = (hex: string) =>
    [0.2126, 0.7152, 0.0722].reduce((sum, part, at) => {
      const one = parseInt(hex.slice(1 + at * 2, 3 + at * 2), 16) / 255;
      return sum + part * (one <= 0.04045 ? one / 12.92 : ((one + 0.055) / 1.055) ** 2.4);
    }, 0.05);
  const [x, y] = [light(a), light(b)];
  return Math.max(x, y) / Math.min(x, y);
}
const hex = /^#[0-9a-f]{6}$/;

describe('what the page wears', () => {
  it('leaves the two looks with a style sheet of their own alone', () => {
    expect(variables('bold', '', false)).toEqual({});
    expect(variables('soft', '', true)).toEqual({});
  });

  it('can be read in every look, every colour, light and dark', () => {
    const bad: string[] = [];
    let pairs = 0;
    for (const look of looks)
      for (const tint of ['', ...tints, '#e01b24', '#f5c211', '#0f7b4f', '#ffffff', '#000000', '#00ffff', '#8b5e3c'])
        for (const dark of [false, true]) {
          const v = variables(look, tint, dark);
          if (!v['--color-page']) continue;
          const c = (name: string) => (name.startsWith('#') ? name : (v[`--color-${name}`] ?? v[`--ui-${name}`]!));
          for (const [words, ground] of [
            ['ink', 'page'],
            ['ink', 'card'],
            ['ink', 'muted'],
            ['ink', 'accent'],
            ['ink-muted', 'card'],
            ['ink-muted', 'page'],
            ['ink-muted', 'muted'],
            ['link', 'card'],
            ['link', 'page'],
            ['#ffffff', 'primary'],
            // What stands on the colours themselves: the open row of the menu, a row of the table, a card.
            ['on-c1', 'c1'],
            ['on-c2', 'c2'],
            ['on-c3', 'c3'],
            ['on-c5', 'c5'],
          ] as const) {
            if (!hex.test(c(words)) || !hex.test(c(ground))) continue;
            pairs++;
            const n = contrast(c(words), c(ground));
            if (n < 4.5) bad.push(`${look} ${tint || '-'} ${dark ? 'dark' : 'light'}: ${words} on ${ground} ${n.toFixed(2)}`);
          }
        }
    expect(bad).toEqual([]);
    expect(pairs).toBeGreaterThan(2000);
  });

  it('puts the colours on <html> and takes them off again', () => {
    const root = document.documentElement;
    wear({ look: 'glass', tint: 'china', amount: 'quiet', dark: false, style: variables('glass', 'china', false) });
    expect([root.dataset.look, root.dataset.tint, root.dataset.amount]).toEqual(['glass', 'china', 'quiet']);
    expect(root.style.getPropertyValue('--color-primary')).toBe(names('glass', 'china', false)!.c1);
    wear({ look: 'bold', tint: '', amount: 'full', dark: false, style: {} });
    expect(root.style.getPropertyValue('--color-primary')).toBe('');
    expect(root.dataset.tint).toBeUndefined();
  });

  it('keeps the hue of a colour of one’s own', () => {
    const hue = (h: string) => toLch(h)[2];
    expect(Math.abs(hue(names('bold', '#0f7b4f', false)!.c2!) - hue('#0f7b4f'))).toBeLessThan(0.05);
  });
});
