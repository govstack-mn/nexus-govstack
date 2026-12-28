// The head of every page of the portal: the one every site has (/look/head.js).
// The page that checks certificates is one of its own, so both draw it from here
// and it never differs.
import { head as draw } from '/look/head.js';
import { button, guard } from './dom.js';
import { brand, keepLanguage, signInWith } from './words.js';

// signInAt goes to sign in, and comes back to a service or to the page of a link.
export const signInAt = (lang, service, to) =>
  location.assign(`/portal/signin?lang=${lang}${service ? `&service=${encodeURIComponent(service)}` : ''}${to ? `&to=${encodeURIComponent(to)}` : ''}`);

const languages = [
  { code: 'mn', short: 'МН', name: 'Монгол' },
  { code: 'en', short: 'EN', name: 'English' },
];

// head draws it. at is the portal's address after the #, or null on the page
// that checks certificates; signOut ends the session and draws what is left.
export function head({ w, lang, me, at, signOut }) {
  const portal = at === null ? '/portal' : '';
  const here = at ?? 'verify';
  const front = here === '' || here === '#/';
  draw(document.getElementById('top'), {
    words: { menu: w.menu, language: w.language, account: w.account, search: w.findService },
    name: brand(`${portal}#/`, w.title),
    places: [
      { href: `${portal}#/`, text: w.home, current: front },
      { href: `${portal}#/services`, text: w.services, current: here.startsWith('#/service') },
      me.signedIn && { href: `${portal}#/applications`, text: w.mine, current: here.startsWith('#/application') },
      me.signedIn && { href: `${portal}#/documents`, text: w.papers, current: here === '#/documents' },
      { href: '/verify', text: w.check, current: at === null },
    ],
    search: `${portal}#/services`,
    // The language is chosen on the front page, before anything is begun.
    languages:
      front &&
      languages.map((l) => ({
        ...l,
        current: l.code === lang,
        choose: () => {
          keepLanguage(l.code);
          location.assign('/portal');
          location.reload();
        },
      })),
    person: me.signedIn && {
      name: me.name || w.account,
      links: [
        { href: `${portal}#/applications`, text: w.mine },
        { href: `${portal}#/documents`, text: w.papers },
        { href: `${portal}#/mandates`, text: w.mandates },
      ],
      leave: guard(signOut),
      leaveText: w.signOut,
    },
    atEnd: !me.signedIn && me.signIn && button(signInWith(w.signIn), () => signInAt(lang), 'main'),
  });
}
