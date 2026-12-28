// The head of every page, the same on every site: head.css says how it looks.
// A page that is written by hand has the elements in it and loads this file for
// what <details> does not do by itself; a page drawn by a script calls head().

const make = (tag, props = {}, ...inside) => {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(props)) if (value !== undefined && value !== null && value !== false) el.setAttribute(name, value);
  el.append(...inside.flat(9).filter(Boolean));
  return el;
};

const magnifier = () => {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  for (const [k, v] of Object.entries({ viewBox: '0 0 24 24', width: 22, height: 22, fill: 'none', stroke: 'currentColor', 'stroke-width': 2, 'stroke-linecap': 'round', 'aria-hidden': 'true' })) svg.setAttribute(k, v); // prettier-ignore
  const path = document.createElementNS(svg.namespaceURI, 'path');
  path.setAttribute('d', 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14Z M21 21l-5-5');
  svg.append(path);
  return svg;
};

/** letters are up to two first letters of a name. */
export const letters = (name) =>
  String(name || '')
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => [...part][0] || '')
    .join('')
    .toUpperCase();

const languages = (list, label) =>
  list?.length > 0 &&
  make(
    'nav',
    { class: 'site-lang', 'aria-label': label },
    list.map((l) => {
      const a = make('a', { href: l.href || '#', lang: l.code, hreflang: l.code, 'aria-label': l.name, 'aria-current': l.current && 'true' }, l.short);
      if (l.choose) {
        a.addEventListener('click', (event) => {
          event.preventDefault();
          if (!l.current) l.choose();
        });
      }
      return a;
    }),
  );

/**
 * head draws the head into an element, usually <header>.
 *
 *   words      {menu, language, account, search}: what is read aloud
 *   name       {href, text, logo, wide}: wide is a logo that says the name itself
 *   places     [{href, text, current}], in words on a wide screen and in the menu on a phone; nothing in place of one that is not there
 *   languages  [{code, short, name, current, href or choose}], or none
 *   search     the address of the search, or none
 *   person     {name, about, links: [{href, text}], leave, leaveText}, or none
 *   inMenu, atEnd  elements of the page's own, such as the sign-in button
 */
export function head(host, { words, name, places = [], languages: tongues, search, person, inMenu, atEnd }) {
  host.className = 'site-head';
  const leave = person?.leave && make('button', { type: 'button', class: 'site-leave' }, person.leaveText);
  leave?.addEventListener('click', person.leave);
  const menu = inMenu || places.some(Boolean) || tongues; // a button that opens nothing is not drawn
  const parts = [
    menu &&
      make(
        'details',
        { class: 'site-menu' },
        make('summary', { 'aria-label': words.menu }, make('span', { class: 'site-lines' })),
        make(
          'nav',
          { class: 'site-places', 'aria-label': words.menu },
          inMenu,
          places.filter(Boolean).map((p) => make('a', { href: p.href, 'aria-current': p.current && 'page' }, p.text)),
          languages(tongues, words.language),
        ),
      ),
    make(
      'a',
      { class: 'site-name', href: name.href },
      name.logo && make('img', { src: name.logo, alt: name.wide ? name.text : '' }),
      !(name.logo && name.wide) && make('span', {}, name.text),
    ),
    make(
      'div',
      { class: 'site-end' },
      search && make('a', { class: 'site-search', href: search, 'aria-label': words.search }, magnifier()),
      languages(tongues, words.language),
      atEnd,
      person &&
        make(
          'details',
          { class: 'site-person' },
          make(
            'summary',
            { 'aria-label': `${words.account}: ${person.name || ''}` },
            make('span', { class: 'site-letters', 'aria-hidden': 'true' }, letters(person.name)),
            person.name && make('span', { class: 'site-who' }, person.name),
          ),
          make(
            'div',
            { class: 'site-theirs' },
            make('p', {}, make('strong', {}, person.name || ''), person.about && make('small', {}, person.about)),
            (person.links || []).filter(Boolean).map((l) => make('a', { href: l.href, target: l.target }, l.text)),
            leave,
          ),
        ),
    ),
  ];
  host.replaceChildren(...parts.filter(Boolean));
}

// One is open at a time; a click beside it, Escape and a choice in it close it.
const opened = () => document.querySelectorAll('.site-head details[open]');
document.addEventListener('click', (event) => {
  for (const d of opened()) {
    // The dimmed page is drawn by the element itself.
    if (event.target === d || !d.contains(event.target) || event.target.closest('a')) d.open = false;
  }
});
document.addEventListener('keydown', (event) => {
  if (event.key !== 'Escape') return;
  for (const d of opened()) {
    d.open = false;
    d.querySelector('summary').focus();
  }
});
// Back to a page that was left through its menu.
addEventListener('pageshow', () => opened().forEach((d) => (d.open = false)));
