// The page where people book a time. What is free is seen without signing in.
import { head } from '/look/head.js';
import { words } from './words.js';

const root = document.documentElement;
const $ = (id) => document.getElementById(id);
const stored = () => {
  try {
    return localStorage.getItem('scheduler-lang');
  } catch {
    return null;
  }
};
let lang = new URLSearchParams(location.search).get('lang') || stored() || 'mn';
if (!words[lang]) lang = 'mn';
let t = words[lang];
let me = { signedIn: false };
let offices = [];
let moving = null; // the booking that gets another time
let done = ''; // what the next page begins by saying

function el(tag, attributes = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attributes)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, '');
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  e.append(...children.flat().filter((c) => c != null && c !== false));
  return e;
}

const pick = (thing, name) => (lang === 'en' && thing[`${name}En`]?.length ? thing[`${name}En`] : thing[name]);
const two = (n) => String(n).padStart(2, '0');
// The office's clock, wherever the reader is: the answers carry its own time.
const clock = (iso) => iso.slice(11, 16);
const dayOf = (iso) => iso.slice(0, 10);
const weekday = (day) => new Date(`${day}T12:00:00Z`).getUTCDay();
const dated = (day) => day.replaceAll('-', '.');
const plus = (day, n) => new Date(Date.parse(`${day}T12:00:00Z`) + n * 864e5).toISOString().slice(0, 10);
const when = (b) => `${dated(dayOf(b.from))}, ${t.weekdays[weekday(dayOf(b.from))].toLowerCase()} ${clock(b.from)}–${clock(b.to)}`;
const until = (time, minutes) => {
  const all = Number(time.slice(0, 2)) * 60 + Number(time.slice(3)) + minutes;
  return `${two(Math.floor(all / 60))}:${two(all % 60)}`;
};

function say(text, failed = false) {
  $('status').textContent = text;
  $('status').classList.toggle('failed', failed);
  clearTimeout(say.later);
  if (text) say.later = setTimeout(() => say(''), 8000);
}

class Refused extends Error {
  constructor(code) {
    super(t.errors[code] || t.failed);
    this.code = code;
  }
}

async function api(path, body) {
  let res;
  try {
    res = await fetch(path, body ? { method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'application/json', 'X-Scheduler-Page': '1', 'X-Lang': lang } } : { headers: { 'X-Lang': lang } });
  } catch {
    throw new Refused('');
  }
  const said = await res.json().catch(() => ({}));
  if (!res.ok) throw new Refused(said.code);
  return said;
}

const guard = (fn) => async (event) => {
  event?.preventDefault();
  const button = event?.submitter || (event?.currentTarget instanceof HTMLButtonElement && event.currentTarget);
  if (button) button.disabled = true;
  try {
    await fn(event);
  } catch (e) {
    say(e instanceof Refused ? e.message : t.failed, true);
    if (e.code === 'UNAUTHORIZED') await refresh();
    if (!(e instanceof Refused)) console.error(e);
  } finally {
    if (button) button.disabled = false;
  }
};

const signInAt = (to) => `/book/sign-in?lang=${lang}${to ? `&to=${encodeURIComponent(to)}` : ''}`;

function drawHead(at) {
  document.title = root.dataset.name;
  root.lang = lang;
  const choose = (code) => () => {
    lang = code;
    t = words[lang];
    try {
      localStorage.setItem('scheduler-lang', code);
    } catch {
      // Only this visit remembers it.
    }
    draw();
  };
  head($('head'), {
    words: t,
    name: { text: root.dataset.name, logo: root.dataset.logo, href: '#/' },
    places: [
      { href: '#/', text: t.home, current: at !== 'mine' },
      { href: '#/mine', text: t.mine, current: at === 'mine' },
    ],
    languages: me.signedIn ? undefined : [
      { code: 'mn', short: 'Мон', name: 'Монгол', current: lang === 'mn', choose: choose('mn') },
      { code: 'en', short: 'Eng', name: 'English', current: lang === 'en', choose: choose('en') },
    ],
    person: me.signedIn ? { name: me.name, about: me.email, links: [{ href: '#/mine', text: t.mine }], leaveText: t.signOut, leave: guard(async () => { location.href = (await api('/book/sign-out', {})).goto || '/book'; }) } : undefined,
    atEnd: !me.signedIn && me.canSignIn && el('button', { type: 'button', onclick: () => (location.href = signInAt(at === 'mine' ? 'mine' : '')) }, t.signIn),
  });
  $('foot').replaceChildren(el('div', {}, el('p', {}, t.privacy), el('p', {}, t.foot)));
}

const show = (...what) => $('main').replaceChildren(...what.flat().filter(Boolean));
const trial = () => root.dataset.trial && el('p', { class: 'trial' }, t.trial);

// ---- The front ----

// A week in which one time after another is taken, and one becomes yours.
function picture() {
  const box = el('div', { class: 'week', 'aria-hidden': 'true' });
  const taken = [1, 2, 5, 8, 9, 13, 16, 18];
  for (let d = 1; d <= 5; d++) box.append(el('b', {}, t.short[d]));
  for (let i = 0; i < 20; i++) {
    const cell = el('i', { class: i === 12 ? 'yours' : taken.includes(i) ? 'taken' : null });
    cell.style.animationDelay = `${i === 12 ? 1100 : 60 * i}ms`;
    box.append(cell);
  }
  return box;
}

async function home() {
  let next = null;
  if (me.signedIn) {
    const { bookings } = await api('/book/bookings');
    next = bookings.filter((b) => b.status === 'confirmed' || b.status === 'started').at(-1);
  }
  show(
    el('section', { class: 'band' }, el('div', {}, el('h1', {}, t.title), el('p', {}, t.lead), el('a', { class: 'go', href: '#offices', onclick: (e) => { e.preventDefault(); $('offices').scrollIntoView({ block: 'start' }); $('offices').focus({ preventScroll: true }); } }, t.begin)), picture()),
    trial(),
    next && el('section', { class: 'next' }, el('h2', {}, t.next), ticket(next)),
    el('h2', { id: 'offices', tabindex: '-1' }, t.offices),
    offices.length ? offices.map(office) : el('p', { class: 'hint' }, t.noOffices),
    el('section', { class: 'how' }, el('h2', {}, t.how), el('ol', {}, t.steps.map(([a, b]) => el('li', {}, el('h3', {}, a), el('p', {}, b))))),
  );
}

const office = (o) =>
  el(
    'section',
    { class: 'office sheet' },
    el('h3', {}, pick(o, 'name')),
    el('p', { class: 'hint' }, [pick(o, 'address'), o.phone].filter(Boolean).join(' · ')),
    el('ul', {}, o.services.map((s) => el('li', {}, el('a', { href: `#/${o.key}/${s.key}` }, el('span', {}, el('b', {}, pick(s, 'name')), pick(s, 'about') && el('small', {}, pick(s, 'about'))), el('em', {}, t.minutes(s.minutes)))))),
  );

// ---- A service and its free times ----

async function service(officeKey, serviceKey, chosen) {
  const o = offices.find((x) => x.key === officeKey);
  const s = o?.services.find((x) => x.key === serviceKey);
  if (!s) return show(el('h1', {}, t.missing), el('p', {}, el('a', { href: '#/' }, t.back)));
  const { days, minutes } = await api(`/book/offices/${officeKey}/${serviceKey}/times`);
  const bring = pick(s, 'bring') || [];
  const times = el('div', { class: 'times' });
  const last = el('div', { class: 'last' });
  let day = chosen ? dayOf(chosen) : days.find((d) => d.times.length)?.day;
  let time = chosen?.slice(11) || '';
  // Weeks begin on Monday, also the one that has begun already.
  const monday = (d) => plus(d, -((weekday(d) + 6) % 7));
  let week = day && monday(day);

  function drawTimes() {
    const found = days.find((d) => d.day === day);
    const cell = (d) => {
      const n = days.find((x) => x.day === d)?.times.length;
      return el(
        'button',
        { type: 'button', class: 'day', disabled: !n, 'aria-pressed': String(d === day), 'aria-label': `${t.weekdays[weekday(d)]} ${dated(d)}, ${t.free(n)}`, onclick: () => { day = d; time = ''; drawTimes(); times.querySelector('[aria-pressed=true]')?.focus(); } },
        el('small', {}, t.short[weekday(d)]), el('b', {}, String(Number(d.slice(8)))), el('small', {}, n ? String(n) : '–'),
      );
    };
    const turn = (by, name, sign, off) => el('button', { type: 'button', class: 'quiet turn', 'aria-label': name, disabled: off, onclick: () => { week = plus(week, by); day = days.find((d) => d.day >= week && d.day < plus(week, 7) && d.times.length)?.day || ''; time = ''; drawTimes(); } }, sign);
    times.replaceChildren(
      el('div', { class: 'month' }, el('h2', {}, t.day), turn(-7, t.earlier, '‹', week <= monday(days[0].day)), el('span', {}, `${dated(week)} – ${dated(plus(week, 6))}`), turn(7, t.later, '›', plus(week, 7) > days.at(-1).day)),
      el('div', { class: 'days' }, [0, 1, 2, 3, 4, 5, 6].map((i) => cell(plus(week, i)))),
      found && el('h2', {}, t.time, el('small', {}, ` ${dated(day)}, ${t.weekdays[weekday(day)].toLowerCase()}`)),
      found && el('div', { class: 'clocks' }, found.times.map((c) => el('button', { type: 'button', class: 'clock', 'aria-pressed': String(c === time), onclick: () => { time = c; drawTimes(); last.scrollIntoView({ block: 'nearest' }); last.querySelector('h2')?.focus({ preventScroll: true }); } }, c))),
    );
    drawLast(found?.times.includes(time));
  }

  function drawLast(ready) {
    if (!ready) return last.replaceChildren();
    const email = el('input', { id: 'email', type: 'email', maxlength: 254, autocomplete: 'email', value: me.email || '' });
    const facts = el('dl', { class: 'facts' }, [[t.when, `${dated(day)} ${time}–${until(time, minutes)}`], [t.where, pick(o, 'name')]].map(([k, v]) => el('div', {}, el('dt', {}, k), el('dd', {}, v))));
    if (!me.signedIn) {
      last.replaceChildren(el('div', { class: 'sheet check' }, el('h2', { tabindex: '-1' }, t.confirm), facts, me.canSignIn ? [el('p', { class: 'hint' }, t.signInWhy), el('button', { type: 'button', onclick: () => (location.href = signInAt(`${officeKey}/${serviceKey}/${day}T${time}`)) }, t.toSignIn)] : el('p', {}, t.noSignIn)));
      return;
    }
    const send = guard(async () => {
      try {
        if (moving) await api(`/book/bookings/${moving.id}/move`, { start: `${day}T${time}` });
        else await api('/book/bookings', { office: officeKey, service: serviceKey, start: `${day}T${time}`, email: email.value.trim() });
      } catch (e) {
        if (e.code === 'TAKEN') await service(officeKey, serviceKey);
        throw e;
      }
      done = moving ? t.moved : t.booked;
      moving = null;
      location.hash = '#/mine';
    });
    last.replaceChildren(el('form', { class: 'sheet check', onsubmit: send }, el('h2', { tabindex: '-1' }, t.confirm), facts, !moving && el('div', { class: 'field' }, el('label', { for: 'email' }, t.email), email, el('p', { class: 'hint' }, t.emailHint)), el('button', { type: 'submit' }, moving ? t.move : t.book)));
  }

  show(
    el('p', { class: 'back' }, el('a', { href: '#/' }, `‹ ${t.back}`)),
    el('h1', {}, pick(s, 'name')),
    el('p', { class: 'hint' }, [pick(o, 'name'), pick(o, 'address'), t.minutes(minutes)].filter(Boolean).join(' · ')),
    trial(),
    moving && el('p', { class: 'moving' }, t.moving(moving.names[lang === 'en' ? 1 : 0]), ' ', el('a', { href: '#/mine' }, t.stay)),
    el('div', { class: 'choose' }, el('div', {}, day ? times : el('p', { class: 'sheet none' }, t.noTimes), last), el('aside', {}, pick(s, 'about') && el('p', {}, pick(s, 'about')), bring.length > 0 && [el('h2', {}, t.bring), el('ul', {}, bring.map((b) => el('li', {}, b)))])),
  );
  if (day) drawTimes();
}

// ---- Theirs ----

const tones = { confirmed: 'good', started: 'now', attended: 'good', 'no-show': 'bad' };

function ticket(b) {
  const ahead = b.status === 'confirmed';
  const acts = el('div', { class: 'acts' });
  const usual = () =>
    acts.replaceChildren(
      el('a', { class: 'button', href: `/book/bookings/${b.id}/calendar.ics?lang=${lang}` }, t.calendar),
      el('button', { type: 'button', class: 'quiet', onclick: () => { moving = b; location.hash = `#/${b.officeKey}/${b.serviceKey}`; } }, t.change),
      el('button', { type: 'button', class: 'quiet danger', onclick: () => { ask(); acts.querySelector('button').focus(); } }, t.cancel),
    );
  const ask = () =>
    acts.replaceChildren(
      el('p', {}, t.sure),
      el('button', { type: 'button', class: 'quiet', onclick: usual }, t.keep),
      el('button', { type: 'button', class: 'quiet danger', onclick: guard(async () => { await api(`/book/bookings/${b.id}/cancel`, {}); await draw(); say(t.cancelled); }) }, t.yes),
    );
  if (ahead) usual();
  const bring = pick(b, 'bring') || [];
  return el(
    'article',
    { class: `ticket${ahead || b.status === 'started' ? '' : ' past'}` },
    el('div', { class: 'stub' }, el('b', {}, clock(b.from)), el('span', {}, dated(dayOf(b.from))), el('span', {}, t.weekdays[weekday(dayOf(b.from))])),
    el(
      'div',
      { class: 'what' },
      el('p', {}, el('span', { class: `pill ${tones[b.status] || ''}` }, t.states[b.status])),
      el('h3', {}, b.names[lang === 'en' ? 1 : 0]),
      el('p', { class: 'hint' }, [pick(b, 'office'), pick(b, 'address'), b.phone].filter(Boolean).join(' · ')),
      ahead && bring.length > 0 && el('p', {}, `${t.bring}: ${bring.join(', ')}`),
      (ahead || b.status === 'started') && el('p', { class: 'code' }, el('small', {}, t.code), el('b', {}, b.code), el('small', {}, t.codeHint)),
      ahead && acts,
    ),
  );
}

async function mine() {
  moving = null;
  if (!me.signedIn) return show(el('h1', {}, t.mine), el('p', {}, t.errors.UNAUTHORIZED.split('. ').at(-1)), me.canSignIn ? el('button', { type: 'button', onclick: () => (location.href = signInAt('mine')) }, t.signIn) : el('p', {}, t.noSignIn));
  const { bookings } = await api('/book/bookings');
  const now = bookings.filter((b) => b.status === 'confirmed' || b.status === 'started').reverse();
  const past = bookings.filter((b) => !now.includes(b));
  show(
    el('h1', {}, t.mine),
    trial(),
    now.length ? now.map(ticket) : el('div', { class: 'sheet none' }, el('p', {}, t.nothing), el('a', { class: 'button', href: '#/' }, t.begin)),
    past.length > 0 && el('details', {}, el('summary', {}, `${t.past} (${past.length})`), past.map(ticket)),
  );
}

// ---- A link in a letter ----

function read(token) {
  const box = el('div', { class: 'sheet none' }, el('p', {}, t.readAsk));
  const button = el('button', { type: 'button', onclick: guard(async () => {
    try {
      await api('/v1/acknowledgements', { token });
      box.replaceChildren(el('p', { role: 'status' }, t.readDone));
    } catch {
      box.replaceChildren(el('p', { role: 'status' }, t.readGone));
    }
  }) }, t.readDo);
  box.append(button);
  show(el('h1', {}, t.read), box);
}

async function draw() {
  const [a, b, c] = location.hash.replace(/^#\//, '').split('/');
  drawHead(a);
  try {
    if (a === 'mine') await mine();
    else if (a === 'read') read(b);
    else if (a && b) await service(a, b, c);
    else await home();
  } catch (e) {
    show(el('h1', {}, t.failed), el('p', {}, el('a', { href: '#/' }, t.back)));
    if (!(e instanceof Refused)) console.error(e);
  }
}

async function refresh() {
  me = await api('/book/me');
  await draw();
}

addEventListener('hashchange', async () => {
  say(done);
  done = '';
  await draw();
  scrollTo(0, 0);
  $('main').focus({ preventScroll: true });
});

try {
  [me, { offices }] = await Promise.all([api('/book/me'), api('/book/offices')]);
} catch {
  // The page says below that something is wrong.
}
await draw();
const came = new URLSearchParams(location.search).get('signin');
if (came) {
  say(t.signin[came] || t.failed, true);
  history.replaceState(null, '', location.pathname + location.hash);
}
