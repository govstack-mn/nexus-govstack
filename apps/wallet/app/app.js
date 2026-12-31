// The wallet that people keep their credentials in. Offers and requests come in
// the part of the address after #, which the server never sees.
import { head } from '/look/head.js';
import * as store from './store.js';
import { words } from './words.js';

const root = document.documentElement;
const $ = (id) => document.getElementById(id);
const COPIES = 10;
const remembered = (name, value) => {
  try {
    if (value !== undefined) localStorage.setItem(name, value);
    return localStorage.getItem(name);
  } catch {
    return null; // only this visit remembers it
  }
};
let lang = new URLSearchParams(location.search).get('lang') || remembered('wallet-lang') || 'mn';
if (!words[lang]) lang = 'mn';
let t = words[lang];
let me = { signedIn: false, types: [], demos: [] };
let after = ''; // the request that somebody has to get a credential for first
let watching; // the request that the page to try it waits for

function el(tag, attributes = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attributes)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, '');
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  e.append(...children.flat(3).filter((c) => c != null && c !== false));
  return e;
}
const pick = (thing, name) => (lang === 'en' && thing[`${name}En`]) || thing[name];
const dated = (seconds) => new Date(seconds * 1000).toLocaleDateString('sv').replaceAll('-', '.');
const value = (v) => (v === true ? t.yes : v === false ? t.no : /^\d{4}-\d\d-\d\d$/.test(v) ? v.replaceAll('-', '.') : String(v));
const show = (...what) => $('main').replaceChildren(...what.flat(3).filter(Boolean));
const trial = () => root.dataset.trial && el('p', { class: 'trial' }, t.trial);
const back = () => el('p', { class: 'back' }, el('a', { href: '#/' }, `‹ ${t.back}`));
const facts = (rows) => el('dl', { class: 'facts' }, rows.filter(Boolean).map(([k, ...v]) => el('div', {}, el('dt', {}, k), el('dd', {}, v))));
const go = (text, fn, kind) => el('button', { type: 'button', class: kind, onclick: guard(fn) }, text);

function say(text, failed = false) {
  $('status').textContent = text;
  $('status').classList.toggle('failed', failed);
  clearTimeout(say.later);
  if (text) say.later = setTimeout(() => say(''), 8000);
}

class Refused extends Error {}

const guard = (fn) => async (event) => {
  event?.preventDefault();
  const button = event?.submitter || (event?.currentTarget instanceof HTMLButtonElement && event.currentTarget);
  if (button) button.disabled = true;
  try {
    await fn(event);
  } catch (e) {
    say(e instanceof Refused ? e.message : t.failed, true);
    if (!(e instanceof Refused)) console.error(e);
  } finally {
    if (button) button.disabled = false;
  }
};

async function ask(path, init = {}) {
  const res = await fetch(path, { method: init.body !== undefined || init.post ? 'POST' : 'GET', headers: { 'X-Wallet-Page': '1', 'X-Lang': lang, ...init.headers }, body: init.body });
  const said = await res.json().catch(() => ({}));
  return { ok: res.ok, status: res.status, said };
}
async function mine(path, init) {
  const { ok, said } = await ask(path, init);
  if (ok) return said;
  if (said.code === 'UNAUTHORIZED') await refresh();
  throw new Refused(said.code === 'NOT_KNOWN' ? t.notKnown : t.failed);
}

// trusted is who may issue what and ask for what, as the block signed it.
async function trusted() {
  const [keys, list] = await Promise.all([fetch('/.well-known/jwt-vc-issuer').then((r) => r.json()), fetch('/.well-known/wallet-trust').then((r) => r.text())]);
  const said = await store.read(list, keys.jwks, 'wallet-trust+jwt');
  return { issuer: keys.issuer, jwks: keys.jwks, types: said.types, verifiers: said.verifiers };
}

function drawHead(at) {
  document.title = root.dataset.name;
  root.lang = lang;
  const choose = (code) => () => {
    lang = code;
    t = words[lang];
    remembered('wallet-lang', code);
    draw();
  };
  head($('head'), {
    words: t,
    name: { text: root.dataset.name, logo: root.dataset.logo, href: '#/' },
    places: [
      { href: '#/', text: t.home, current: at === '' },
      { href: '#/try', text: t.tryIt, current: at === 'try' },
      { href: '#/log', text: t.log, current: at === 'log' },
    ],
    languages: at === '' && !me.signedIn ? [
      { code: 'mn', short: 'Мон', name: 'Монгол', current: lang === 'mn', choose: choose('mn') },
      { code: 'en', short: 'Eng', name: 'English', current: lang === 'en', choose: choose('en') },
    ] : undefined,
    person: me.signedIn ? { name: me.name, links: [{ href: '#/lost', text: t.lost }], leaveText: t.signOut, leave: guard(async () => { location.href = (await mine('/app/sign-out', { post: true })).goto || '/app'; }) } : undefined,
  });
  $('foot').replaceChildren(el('div', {}, el('p', {}, t.foot), el('p', {}, el('a', { href: '#/lost' }, t.lost))));
}

// ---- The credentials ----

const labelOf = (claims, name) => pick(claims.find((c) => c.name === name) || { label: name }, 'label');
const over = (card) => card.until * 1000 < Date.now();

const face = (card) =>
  el('a', { class: 'card' + (over(card) ? ' over' : ''), href: `#/card/${card.id}` }, el('small', {}, pick(card, 'organization')), el('b', {}, pick(card, 'name')), el('span', {}, over(card) ? t.over : `${t.until} ${dated(card.until)}`));

// A credential of which one line is seen and the others are not.
const picture = () => el('div', { class: 'picture', 'aria-hidden': 'true' }, el('i', { class: 'photo' }), el('i'), el('i'), el('i', { class: 'seen' }, '18+'), el('i'));

async function home() {
  after = '';
  const cards = await store.cards();
  if (cards.length) {
    show(trial(), el('h1', {}, t.yours), el('div', { class: 'cards' }, cards.map(face)), el('p', { class: 'acts' }, el('a', { class: 'button', href: '#/get' }, t.more), el('a', { class: 'button plain', href: '#/try' }, t.tryIt)));
    return;
  }
  show(
    el('section', { class: 'band' }, el('div', {}, el('h1', {}, t.title), el('p', {}, t.lead), el('a', { class: 'go', href: '#/get' }, t.begin)), picture()),
    trial(),
    el('section', { class: 'how' }, el('h2', {}, t.how), el('ol', {}, t.steps.map(([a, b]) => el('li', {}, el('h3', {}, a), el('p', {}, b))))),
  );
}

async function card(id) {
  const c = (await store.cards()).find((x) => x.id === id);
  if (!c) return nowhere();
  const state = el('span', { class: 'pill' }, '…');
  const acts = el('div', { class: 'acts' });
  const usual = () => acts.replaceChildren(go(t.drop, () => { sure(); acts.querySelector('button').focus(); }, 'quiet danger'));
  const sure = () => acts.replaceChildren(el('p', {}, t.sure), go(t.keep, usual, 'quiet'), go(t.dropDo, async () => { await store.forget(c); location.hash = '#/'; say(t.dropped); }, 'quiet danger'));
  usual();
  show(
    back(), el('h1', {}, pick(c, 'name')), trial(),
    el('div', { class: 'sheet' },
      facts([...c.claims.map((k) => k.name in c.values && [pick(k, 'label'), value(c.values[k.name])]), [t.by, pick(c, 'organization')], [t.until, dated(c.until)], [t.state, state], [t.copies, String(c.copies.filter((x) => !x.usedBy).length)]]),
      el('p', { class: 'hint' }, t.copiesHint), acts),
  );
  const tell = (word, tone) => { state.textContent = word; state.className = `pill ${tone}`; };
  if (over(c)) return tell(t.over, 'bad');
  try {
    const { jwks } = await trusted();
    (await store.revoked(c.copies[0], jwks)) ? tell(t.gone, 'bad') : tell(t.valid, 'good');
  } catch {
    tell(t.unknown, '');
  }
}

// ---- To get one ----

async function getOne() {
  const kinds = me.types;
  const signIn = me.canSignIn ? [el('p', {}, t.signInWhy), el('a', { class: 'button', href: `/app/sign-in?to=get&lang=${lang}` }, t.signIn)] : el('p', { class: 'hint' }, t.noSignIn);
  show(
    back(), el('h1', {}, t.get), trial(),
    kinds.length ? el('p', {}, t.getLead) : el('p', { class: 'hint' }, t.nothingToGet),
    kinds.map((k) =>
      el('section', { class: 'sheet kind' }, el('h2', {}, pick(k, 'name')), facts([[t.by, pick(k, 'organization')], [t.has, k.claims.map((c) => pick(c, 'label')).join(', ')]]),
        me.signedIn && go(t.take, async () => {
          const { link } = await mine(`/app/get/${k.key}`, { post: true });
          await fetchOne(await offered(new URLSearchParams(link.split('?')[1])), '');
        }))),
    kinds.length > 0 && !me.signedIn && el('div', { class: 'sheet kind' }, signIn),
  );
}

// offered is an offer, read and checked.
async function offered(q) {
  const at = q.get('credential_offer_uri') || '';
  if (!at.startsWith(location.origin + '/offers/')) throw new Refused(t.untrustedIssuer);
  const [{ ok, said }, trust] = await Promise.all([ask(at), trusted()]);
  if (!ok) throw new Refused(t.offerGone);
  const key = said.credential_configuration_ids?.[0];
  const type = trust.types.find((k) => k.key === key);
  if (said.credential_issuer !== trust.issuer || !type) throw new Refused(t.untrustedIssuer);
  const grant = said.grants['urn:ietf:params:oauth:grant-type:pre-authorized_code'];
  return { key, type, trust, code: grant['pre-authorized_code'], pinned: Boolean(grant.tx_code) };
}

async function fetchOne(o, pin) {
  const form = new URLSearchParams({ grant_type: 'urn:ietf:params:oauth:grant-type:pre-authorized_code', 'pre-authorized_code': o.code });
  if (o.pinned) form.set('tx_code', pin);
  const token = await ask('/token', { body: form });
  if (!token.ok) throw new Refused(o.pinned && token.said.error === 'invalid_grant' ? t.wrongPin : t.offerGone);
  const { said: fresh } = await ask('/nonce', { post: true });
  const keys = await store.newKeys(COPIES, o.trust.issuer, fresh.c_nonce);
  const got = await ask('/credential', { headers: { Authorization: `Bearer ${token.said.access_token}`, 'Content-Type': 'application/json' }, body: JSON.stringify({ credential_configuration_id: o.key, proofs: { jwt: keys.map((k) => k.proof) } }) });
  if (!got.ok || got.said.credentials.length !== keys.length) throw new Refused(t.offerGone);
  const { type } = o;
  const taken = await Promise.all(got.said.credentials.map((c, i) => store.take(c.credential, keys[i], { jwks: o.trust.jwks, issuer: o.trust.issuer, vct: type.vct })));
  const kept = { id: crypto.randomUUID(), vct: type.vct, key: type.key, name: type.name, nameEn: type.nameEn, organization: type.organization, organizationEn: type.organizationEn, claims: type.claims, values: taken[0].claims, until: taken[0].until, copies: taken.map((x) => x.copy), got: new Date().toISOString() };
  await store.keep(kept);
  navigator.storage?.persist?.().catch(() => {}); // the browser may say no
  const to = after;
  after = '';
  location.hash = to || `#/card/${kept.id}`;
  say(t.got);
}

async function offer(q) {
  const o = await offered(q);
  const pin = el('input', { id: 'pin', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: 6, pattern: '[0-9]{6}', required: true });
  show(
    el('h1', {}, t.offer), trial(),
    el('form', { class: 'sheet kind', onsubmit: guard(() => fetchOne(o, pin.value)) },
      el('h2', {}, pick(o.type, 'name')), facts([[t.by, pick(o.type, 'organization')], [t.has, o.type.claims.map((c) => pick(c, 'label')).join(', ')]]),
      o.pinned && el('div', { class: 'field' }, el('label', { for: 'pin' }, t.pin), pin, el('p', { class: 'hint' }, t.pinHint)),
      el('div', { class: 'acts' }, el('button', { type: 'submit' }, t.take), el('a', { class: 'button plain', href: '#/' }, t.notNow))),
  );
}

// ---- To show one ----

// requested is a request, once it is known that who asks may ask for that.
async function requested(q) {
  const at = q.get('request_uri') || '';
  if (!at.startsWith(location.origin + '/requests/')) throw new Refused(t.untrusted);
  const [res, trust] = await Promise.all([fetch(at), trusted()]);
  if (!res.ok) throw new Refused(t.requestGone);
  const r = await store.read(await res.text(), trust.jwks, 'oauth-authz-req+jwt').catch(() => { throw new Refused(t.untrusted); });
  const verifier = trust.verifiers.find((v) => v.key === r.client_id);
  const good = verifier && q.get('client_id') === r.client_id && r.iss === r.client_id && r.response_type === 'vp_token' && r.response_mode === 'direct_post' && r.response_uri.startsWith(location.origin + '/responses/') && r.nonce;
  if (!good || !r.dcql_query?.credentials?.length || r.dcql_query.credential_sets) throw new Refused(t.untrusted);
  const wants = r.dcql_query.credentials.map((c) => {
    const type = trust.types.find((k) => c.meta?.vct_values?.includes(k.vct));
    const names = (c.claims || []).map((x) => x.path[0]);
    if (c.format !== 'dc+sd-jwt' || !type || !verifier.allowed[type.key] || names.some((n) => !verifier.allowed[type.key].includes(n))) throw new Refused(t.untrusted);
    return { id: c.id, type, names };
  });
  return { ...r, verifier, wants };
}

async function request(q) {
  const r = await requested(q);
  const cards = (await store.cards()).filter((c) => !over(c));
  const chosen = r.wants.map((w) => {
    const have = cards.filter((c) => c.vct === w.type.vct && w.names.every((n) => n in c.values));
    // One copy for one verifier: with another they could not know the person again,
    // with the same at two verifiers those could compare.
    const find = (test) => have.flatMap((c) => c.copies.filter(test).map((copy) => ({ card: c, copy })))[0];
    return { ...w, have: have.length > 0, ...(find((c) => c.usedBy === r.client_id) || find((c) => !c.usedBy)) };
  });
  const answer = async (fields) => {
    const { ok, status, said } = await ask(r.response_uri, { body: new URLSearchParams({ state: r.state, ...fields }) });
    if (!ok) throw new Refused(status === 404 ? t.requestGone : t.failed);
    return said.redirect_uri?.startsWith('https://') ? said.redirect_uri : '';
  };
  const done = (text, to) => show(el('div', { class: 'sheet done', role: 'status' }, el('h1', {}, text), el('p', { class: 'acts' }, to && el('a', { class: 'button', href: to }, t.goBack), el('a', { class: 'button plain', href: '#/' }, t.back))));
  const lack = chosen.find((c) => !c.copy);
  show(
    el('h1', {}, t.ask), trial(),
    el('div', { class: 'sheet request' },
      el('h2', {}, pick(r.verifier, 'name')), facts([[t.why, (lang === 'en' && r.purpose_en) || r.purpose]]),
      chosen.map((c) => {
        const rest = c.card ? c.card.claims.filter((k) => k.name in c.card.values && !c.names.includes(k.name)) : [];
        return el('section', {}, el('h3', {}, pick(c.type, 'name')),
          c.names.length ? [el('p', { class: 'hint' }, t.shows), facts(c.names.map((n) => [labelOf(c.type.claims, n), c.card ? value(c.card.values[n]) : '–']))] : el('p', {}, t.onlyKnown),
          rest.length > 0 && el('p', { class: 'hidden' }, `${t.hidden}: ${rest.map((k) => pick(k, 'label')).join(', ')}`));
      }),
      lack && el('p', { class: 'trial' }, lack.have ? t.used(pick(lack.type, 'name')) : t.lacks(pick(lack.type, 'name'))),
      el('div', { class: 'acts' },
        lack ? el('a', { class: 'button', href: '#/get', onclick: () => { after = location.hash; sessionStorage.setItem('wallet-after', after); } }, t.getFirst)
          : go(t.show, async () => {
            const token = {};
            for (const c of chosen) {
              c.copy.usedBy = r.client_id;
              await store.keep(c.card); // first: a copy that may have been seen is never shown elsewhere
              token[c.id] = [await store.present(c.copy, c.names, r.client_id, r.nonce)];
            }
            const to = await answer({ vp_token: JSON.stringify(token) });
            await store.remember({ at: new Date().toISOString(), name: r.verifier.name, nameEn: r.verifier.nameEn, what: chosen.map((c) => ({ name: c.type.name, nameEn: c.type.nameEn, claims: c.names.map((n) => c.type.claims.find((k) => k.name === n)) })) });
            done(t.shown, to);
          }),
        go(t.refuse, async () => done(t.refusedDone, await answer({ error: 'access_denied' })), 'quiet'))),
  );
}

async function log() {
  const all = await store.history();
  show(
    back(), el('h1', {}, t.log), el('p', { class: 'hint' }, all.length ? t.logLead : t.logNone),
    all.length > 0 && [el('ul', { class: 'log sheet' }, all.map((e) => el('li', {}, el('time', { datetime: e.at }, `${dated(Date.parse(e.at) / 1000)} ${new Date(e.at).toTimeString().slice(0, 5)}`), el('b', {}, pick(e, 'name')), el('span', {}, e.what.map((w) => `${pick(w, 'name')}: ${w.claims.map((k) => pick(k, 'label')).join(', ') || t.noClaims}`).join('; '))))),
      go(t.logClear, async () => { await store.forgetHistory(); await log(); }, 'quiet danger')],
  );
}

// ---- To try it, as an organization that asks ----

function code(rows) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  const n = rows.length + 8;
  for (const [k, v] of Object.entries({ viewBox: `0 0 ${n} ${n}`, class: 'qr', role: 'img', 'aria-label': 'QR', 'shape-rendering': 'crispEdges' })) svg.setAttribute(k, v);
  const path = document.createElementNS(svg.namespaceURI, 'path');
  path.setAttribute('d', rows.flatMap((r, y) => [...r].map((c, x) => (c === '1' ? `M${x + 4} ${y + 4}h1v1h-1z` : ''))).join(''));
  svg.append(path);
  return svg;
}

function tryIt() {
  show(back(), el('h1', {}, t.tryIt), trial(), el('p', {}, me.demos.length ? t.tryLead : t.noDemos),
    me.demos.map((v) => {
      const box = el('section', { class: 'sheet kind' });
      const first = () => box.replaceChildren(el('h2', {}, pick(v, 'name')), facts(Object.entries(v.allowed).map(([k, claims]) => {
        const type = me.types.find((x) => x.key === k);
        return [type ? pick(type, 'name') : k, claims.map((n) => (type ? labelOf(type.claims, n) : n)).join(', ') || t.noClaims];
      })), go(t.tryDo, start));
      const start = async () => {
        const a = await mine(`/app/try/${v.key}`, { post: true });
        const mark = (watching = {});
        const state = el('p', { role: 'status', class: 'hint' }, t.waiting);
        box.replaceChildren(el('h2', {}, pick(v, 'name')), el('div', { class: 'scan' }, code(a.qr), el('div', {}, el('p', {}, t.scan), el('a', { class: 'button plain', href: a.link, target: '_blank', rel: 'noopener' }, t.openHere), state)));
        while (watching === mark) {
          await new Promise((ok) => setTimeout(ok, 2000));
          if (watching !== mark) return;
          const { ok, said } = await ask(`/app/tried/${a.id}?key=${a.key}`);
          if (!ok || said.status === 'waiting') continue;
          watching = null;
          const type = (k) => me.types.find((x) => x.key === k) || { claims: [] };
          box.replaceChildren(
            el('h2', {}, pick(v, 'name')),
            ...(said.status === 'shown' ? [el('p', { role: 'status' }, el('span', { class: 'pill good' }, t.saw)), facts(said.shown.flatMap((s) => Object.keys(s.claims).length ? Object.entries(s.claims).map(([n, x]) => [labelOf(type(s.type).claims, n), value(x)]) : [[t.sawNothing, s.pseudonym.slice(0, 12)]])), el('p', { class: 'hint' }, t.trusted)]
              : [el('p', { role: 'status' }, { refused: t.sawRefused, failed: t.sawFailed, over: t.sawOver }[said.status])]),
            go(t.again, start, 'quiet'),
          );
        }
      };
      first();
      return box;
    }));
}

function lost() {
  show(back(), el('h1', {}, t.lost), el('div', { class: 'sheet kind' }, el('p', {}, t.lostLead),
    me.signedIn ? go(t.lostDo, async () => { say(t.lostDone((await mine('/app/lost', { post: true })).revoked)); }, 'danger') : me.canSignIn ? el('a', { class: 'button', href: `/app/sign-in?to=lost&lang=${lang}` }, t.signIn) : el('p', { class: 'hint' }, t.noSignIn)));
}

const nowhere = () => show(el('h1', {}, t.missing), el('p', {}, el('a', { href: '#/' }, t.back)));

async function refresh() {
  const { ok, said } = await ask('/app/me');
  if (ok) me = said;
}

async function draw() {
  watching = null;
  const [path, search = ''] = location.hash.replace(/^#\/?/, '').split('?');
  const [place, id] = path.split('/');
  drawHead(place);
  const pages = { '': home, card: () => card(id), get: getOne, offer: () => offer(new URLSearchParams(search)), request: () => request(new URLSearchParams(search)), log, try: tryIt, lost };
  try {
    await (pages[place] || nowhere)();
  } catch (e) {
    if (!(e instanceof Refused)) console.error(e);
    show(el('div', { class: 'sheet done', role: 'alert' }, el('h1', {}, e instanceof Refused ? e.message : t.failed), el('p', {}, el('a', { class: 'button plain', href: '#/' }, t.back))));
  }
}

async function start() {
  const why = new URLSearchParams(location.search).get('signin');
  try {
    await store.cards();
  } catch (e) {
    console.error(e);
    drawHead('');
    show(el('div', { class: 'sheet done', role: 'alert' }, el('h1', {}, t.noStore)));
    return;
  }
  await refresh();
  try {
    after = sessionStorage.getItem('wallet-after') || '';
    sessionStorage.removeItem('wallet-after');
  } catch {
    // They find their request again themselves.
  }
  if (location.search) history.replaceState(null, '', '/app' + location.hash);
  addEventListener('hashchange', async () => {
    say('');
    await draw();
    scrollTo(0, 0);
    $('main').focus({ preventScroll: true });
  });
  await draw();
  if (why) say(t.signin[why] || t.signin.failed, true);
}
start();
