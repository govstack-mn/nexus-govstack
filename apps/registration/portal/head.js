// The head of every page of the portal. The page that checks certificates is
// one of its own, so both draw it from here and it never differs.
import { button, h } from './dom.js';
import { brand, keepLanguage, signInWith } from './words.js';

const link = (href, text, current) => h('a', { href, 'aria-current': current ? 'page' : null }, text);

export const signInAt = (lang, service) =>
  location.assign(`/portal/signin?lang=${lang}${service ? `&service=${encodeURIComponent(service)}` : ''}`);

// head draws it. at is the portal's address after the #, or null on the page
// that checks certificates; signOut ends the session and draws what is left.
export function head({ w, lang, me, at, signOut }) {
  const portal = at === null ? '/portal' : '';
  const here = at ?? 'verify';
  const front = here === '' || here === '#/';
  document.getElementById('top').replaceChildren(
    brand(`${portal}#/`, w.title),
    h(
      'nav',
      { 'aria-label': w.menu },
      link(`${portal}#/`, w.home, front),
      link(`${portal}#/services`, w.services, here.startsWith('#/service')),
      me.signedIn && [
        link(`${portal}#/applications`, w.mine, here.startsWith('#/application')),
        link(`${portal}#/documents`, w.papers, here === '#/documents'),
      ],
      link('/verify', w.check, at === null),
    ),
    h(
      'div',
      { className: 'row' },
      me.signedIn && [h('span', { className: 'who' }, me.name || ''), button(w.signOut, signOut)],
      !me.signedIn && me.signIn && button(signInWith(w.signIn), () => signInAt(lang), 'main'),
      // The language is chosen on the front page, before anything is begun.
      front &&
        button(h('span', { className: 'tongue', 'data-short': lang === 'mn' ? 'EN' : 'МН' }, w.language), () => {
          keepLanguage(lang === 'mn' ? 'en' : 'mn');
          location.assign('/portal');
          location.reload();
        }),
    ),
  );
  // On a phone the menu slides sideways: the page one is on stays in sight.
  const now = document.querySelector('#top nav [aria-current]');
  if (now) now.parentElement.scrollLeft = now.offsetLeft - now.parentElement.offsetLeft - 16;
}
