import { readFileSync } from 'node:fs';

// The build turns light-dark() into two variables that it sets only beside color-scheme. The designs keep their colours on <html>, so the scheme has to
// stand there in all three cases; else Glass loses every rim and light in the built page, while development looks right.
it('writes the colour scheme on <html>', () => {
  const css = readFileSync('src/styles.css', 'utf8');
  expect(css).toMatch(/^:root \{\n {2}color-scheme: light;/m);
  expect(css).toMatch(/:root:not\(\[data-theme='light'\]\) \{\n {4}color-scheme: dark;/);
  expect(css).toMatch(/^:root\[data-theme='dark'\] \{\n {2}color-scheme: dark;/m);
});
