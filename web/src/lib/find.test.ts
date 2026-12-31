import { readFileSync } from 'node:fs';
import { finds } from './find';

// The same examples and the same file as the backend's (backend/pkg/find, blocksdk/look).
const same = JSON.parse(readFileSync('../backend/pkg/find/same.json', 'utf8')) as [string, string, boolean][];

it.each(same)('%s, asked for as «%s»: %s', (text, typed, found) => {
  expect(finds(typed, text)).toBe(found);
});

it('is the file every page has', () => {
  expect(readFileSync('src/lib/find.js', 'utf8')).toBe(readFileSync('../backend/pkg/blocksdk/look/find.js', 'utf8'));
});
