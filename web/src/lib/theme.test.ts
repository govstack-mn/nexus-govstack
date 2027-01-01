import { apply, dark, dressed } from './theme';

describe('theme', () => {
  it('puts the choice on <html>', () => {
    apply('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(dark()).toBe(true);
    apply('light');
    expect(dark()).toBe(false);
    apply('system');
    expect(document.documentElement.dataset.theme).toBeUndefined();
  });

  it('is the person’s look, then the platform’s, and never an unknown one', () => {
    expect(dressed('', 'soft')).toBe('soft');
    expect(dressed('glass', 'soft')).toBe('glass');
    expect(dressed('', undefined)).toBe('soft');
    localStorage.clear();
    expect(dressed('gone', undefined)).toBe('bold');
  });
});
