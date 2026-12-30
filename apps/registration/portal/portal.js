// The portal where people apply: services, their applications and their papers.
import { button, day, fill, h, inLang, money, pill, when, whenWrong } from './dom.js';
import { answered, fields, wizard } from './form.js';
import { head, signInAt } from './head.js';
import { move, rings, scene, sceneOf } from './motion.js';
import { links, readLanguage, signInWith, words } from './words.js';

const lang = readLanguage();
const w = words(lang);
document.documentElement.lang = lang;
document.title = w.title;

const $ = (id) => document.getElementById(id);
const say = (text, failed = false) => {
  $('status').textContent = text;
  $('status').classList.toggle('failed', failed);
};
whenWrong((e) => say(e.message, true));

class Problem extends Error {
  constructor(message, code) {
    super(message);
    this.code = code;
  }
}

let me = { signedIn: false };
async function ask(method, path, body) {
  let res;
  try {
    res = await fetch(`/portal/api${path}${path.includes('?') ? '&' : '?'}lang=${lang}`, {
      method,
      headers: { 'Content-Type': 'application/json', 'X-Registration-Portal': '1' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new Problem(w.offline);
  }
  if (res.ok) return res;
  if (res.status === 401) {
    me.signedIn = false;
    top();
    throw new Problem(w.signedOut);
  }
  const said = await res.json().catch(() => ({}));
  throw new Problem(w.problems[said.code] || (res.status === 400 && said.error) || w.failed, said.code);
}
const api = async (method, path, body) => {
  const res = await ask(method, path, body);
  return res.status === 204 ? null : res.json();
};
async function download(path, name) {
  const url = URL.createObjectURL(await (await ask('GET', path)).blob());
  h('a', { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

const signIn = (service, to) => signInAt(lang, service, to);
const link = (href, text, current) => h('a', { href, 'aria-current': current ? 'page' : null }, text);

function top() {
  head({
    w,
    lang,
    me,
    at: location.hash,
    signOut: async () => {
      const out = await api('POST', '/signout');
      // Where people sign in remembers them too; it sends them back here.
      if (out?.goto) return location.assign(out.goto);
      me.signedIn = false;
      location.hash = '#/';
      await route();
    },
  });
}
let arriving = false; // a page that is opened comes in; one that is only drawn anew does not
function show(...what) {
  const view = $('view');
  document.querySelector('.foot')?.remove(); // only the front page has one
  fill(view, ...what);
  move(view);
  if (!arriving) return;
  arriving = false;
  view.classList.add('arrive');
  setTimeout(() => view.classList.remove('arrive'), 1200);
}

// band is the head of a page: what it is, across the whole width.
const band = (title, ...inside) => h('div', { className: 'band' }, rings(), h('div', {}, h('h1', {}, title), inside));
const sheet = (title, ...inside) => h('section', { className: 'sheet' }, h('h2', {}, title), inside);

const tones = { pending: 'going', open: 'going', payment: 'paused', sentBack: 'paused', approved: 'good', rejected: 'bad' };
const other = (a) => a.part && a.part !== 'applicant'; // somebody else's, which takes the reader too
const waits = (a) => a.turn || a.unread > 0 || (!other(a) && ['draft', 'payment', 'sentBack'].includes(a.state));
const applicationCard = (a) =>
  h(
    'li',
    { className: waits(a) && a.state !== 'draft' ? 'now' : '' },
    h('h2', {}, link(`#/${other(a) ? 'part' : 'application'}/${a.id}`, inLang(a.title, lang)), a.unread > 0 && h('span', { className: 'badge' }, `${w.messages}: ${a.unread}`)),
    h('p', {}, a.turn ? pill(w.yourTurn, 'paused') : pill(w.states[a.state], tones[a.state]), a.number && ` ${a.number}`),
    (a.for || a.by) && h('p', { className: 'hint' }, a.for ? `${w.forWhom}: ${a.for}` : `${w.actsFor}: ${a.by.name} (${w.kinds[a.by.kind]})`),
    h('p', { className: 'hint' }, [`${w.changedAt} ${day(a.changedAt)}`, a.dueAt && `${w.dueAt} ${day(a.dueAt)}`, ...a.at.map((p) => p.role)].filter(Boolean).join(' · ')), // prettier-ignore
  );
const serviceCard = (s) =>
  h(
    'li',
    {},
    sceneOf(s.key),
    h('h2', {}, link(`#/service/${s.key}`, inLang(s.name, lang))),
    h('p', { className: 'brief' }, inLang(s.description, lang)),
    h(
      'p',
      { className: 'tags' },
      [s.registrations?.length > 1 && s.registrations.map((r) => inLang(r, lang)).join(', '), s.documents > 0 && w.documentsOf(s.documents), s.fees ? w.paid : w.free]
        .filter(Boolean)
        .map((t) => h('span', {}, t)),
    ),
  );
// How it goes, for whoever has not begun.
const way = () => [
  h('h2', {}, w.how),
  h('ol', { className: 'scenes way' }, ['find', 'signIn', 'fill', 'answer'].map((s, i) => h('li', {}, scene(s), h('h3', {}, w.steps[i][0]), h('p', {}, w.steps[i][1])))),
];

// home is where people begin: a search, what of theirs is under way, and what
// they can apply for.
async function home() {
  const [{ services: all }, { applications: mine }] = await Promise.all([
    api('GET', '/services'),
    me.signedIn ? api('GET', '/applications?q=') : { applications: [] },
  ]);
  const find = h('input', { type: 'search', 'aria-label': w.findService, placeholder: w.findService });
  const under = mine.filter((a) => waits(a) || a.state === 'pending').sort((a, b) => waits(b) - waits(a));
  show(
    h('div', { className: 'band front' }, rings(true), h('div', {}, h('h1', {}, w.hello), h('p', {}, w.helloHint))),
    h(
      'form',
      { className: 'find', role: 'search', onsubmit: () => (location.hash = `#/services/${encodeURIComponent(find.value.trim())}`) },
      find,
      h('button', { type: 'submit' }, w.find),
    ),
    under.length > 0 && [
      h('div', { className: 'row' }, h('h2', {}, w.mine), link('#/applications', w.allMine)),
      h('ul', { className: 'cards' }, under.slice(0, 3).map(applicationCard)),
    ],
    h('div', { className: 'row' }, h('h2', {}, w.services), all.length > 6 && link('#/services', w.allServices)),
    all.length ? h('ul', { className: 'scenes' }, all.slice(0, 6).map(serviceCard)) : h('p', { className: 'hint' }, w.nothing),
    !mine.length && way(),
  );
  if (!me.signedIn) $('view').after(foot());
}

// foot is the foot of the front page, for whoever is not signed in.
const foot = () =>
  h(
    'footer',
    { className: 'foot' },
    h('i', { className: 'sun', ariaHidden: 'true' }),
    h(
      'div',
      {},
      h('p', {}, h('b', {}, w.foot), h('span', {}, w.footHint)),
      h('nav', { ariaLabel: w.menu }, link('#/services', w.services), link('/verify', w.check), links(lang).map((l) => link(l.href, l.text))),
    ),
  );

async function services(asked = '') {
  const { services: all } = await api('GET', '/services');
  const list = h('ul', { className: 'scenes' });
  const find = h('input', { type: 'search', value: asked, 'aria-label': w.findService, placeholder: w.findService, oninput: () => draw() });
  const draw = () => {
    const q = find.value.trim().toLowerCase();
    const some = all.filter((s) => [s.name, s.description, ...(s.registrations || [])].some((t) => inLang(t, lang).toLowerCase().includes(q)));
    list.replaceChildren(...some.map(serviceCard));
    if (!some.length) list.replaceChildren(h('li', { className: 'none' }, w.nothing));
    move($('view'));
  };
  show(band(w.services), find, list);
  draw();
}

async function service(key) {
  const [s, { held }] = await Promise.all([api('GET', `/services/${encodeURIComponent(key)}`), me.signedIn ? api('GET', '/mandates') : { held: [] }]);
  // One line for each of those that the person may apply for, whatever says so.
  const others = [...new Map(held.filter((m) => !m.services || m.services.includes(key)).map((m) => [m.person, m])).values()];
  const whom = h(
    'select',
    { id: 'whom' },
    h('option', { value: '' }, w.myself),
    others.map((m) => h('option', { value: m.person }, `${m.personName || m.person} (${w.kinds[m.kind]})`)),
  );
  show(
    band(inLang(s.name, lang), h('p', {}, inLang(s.description, lang))),
    h(
      'section',
      { className: 'sheet beside' },
      sceneOf(key),
      h(
        'div',
        {},
        h('h2', {}, w.about),
        h(
          'ul',
          { className: 'papers' },
          s.registrations.map((r) =>
            h(
              'li',
              {},
              h('strong', {}, inLang(r.name, lang)),
              h(
                'p',
                { className: 'hint' },
                [inLang(r.entity, lang), inLang(r.description, lang), r.basis && `${w.basis}: ${inLang(r.basis, lang)}`].filter(Boolean).join('. '),
              ),
            ),
          ),
        ),
        me.signedIn && others.length > 0 && h('p', { className: 'whom' }, h('label', { htmlFor: 'whom' }, w.forWhom), whom),
        me.signedIn
          ? button(
              w.apply,
              async () => {
                const a = await api('POST', '/applications', { service: key, for: whom.value || undefined });
                location.hash = `#/application/${a.application.id}`;
              },
              'main',
            )
          : me.signIn
            ? button(signInWith(w.signInToApply), () => signIn(key), 'main')
            : h('p', { className: 'hint' }, w.noSignIn),
      ),
    ),
  );
}

async function applications() {
  const list = h('ul', { className: 'cards' });
  const find = h('input', { type: 'search', 'aria-label': w.find, placeholder: w.find, onchange: () => draw() });
  const draw = async () => {
    const { applications: all } = await api('GET', `/applications?q=${encodeURIComponent(find.value)}`);
    list.replaceChildren(...all.map(applicationCard));
    if (!all.length) list.replaceChildren(h('li', {}, w.nothing));
  };
  await draw();
  show(band(w.mine), find, list);
}

let leaving = null; // what is still to be saved of the form that is open

async function application(id) {
  const at = `/applications/${id}`;
  const again = () => application(id);
  // Somebody who comes back from paying is told at once.
  const fresh = await api('GET', at);
  const a = fresh.payments.some((p) => p.state === 'waiting' && p.reference) ? await api('POST', `${at}/payments/check`).catch(() => fresh) : fresh;
  const get = (f) => download(`${at}/documents/${f.id}`, f.name);
  const facts = [
    [w.state, pill(w.states[a.application.state], tones[a.application.state])],
    [w.number, a.application.number],
    [w.sentAt, day(a.application.sentAt)],
    [w.dueAt, a.application.endedAt ? '' : day(a.application.dueAt)],
    [w.actsFor, a.application.by && `${a.application.by.name} (${w.kinds[a.application.by.kind]})`],
  ];
  const head = band(
    inLang(a.application.title, lang),
    h(
      'dl',
      { className: 'facts' },
      facts.map(([k, v]) => v && h('div', {}, h('dt', {}, k), h('dd', {}, v))),
    ),
  );
  const said = a.history.filter((p) => p.note);
  const notes =
    said.length > 0 &&
    a.application.state !== 'approved' &&
    h('div', { className: 'marked' }, h('p', {}, h('strong', {}, said.at(-1).role)), h('p', {}, said.at(-1).note));
  if (a.open) {
    const form = wizard(a, {
      lang,
      pays: me.pays,
      say,
      download: get,
      call: (method, path, body) => api(method, at + path, body),
      scan: async (image) => (await api('POST', '/scan', { image })).text,
      signIn: () => signIn(),
      done: async () => {
        leaving = null;
        await again();
        say(w.sent);
      },
    });
    leaving = form.flush;
    const drop = button(w.deleteDraft, async () => {
      if (!drop.dataset.sure) {
        drop.dataset.sure = '1';
        drop.textContent = w.sure;
        return;
      }
      leaving = null;
      await api('DELETE', at);
      location.hash = '#/applications';
    }, 'quiet danger'); // prettier-ignore
    show(head, notes, form.el, messages(a, at, again), a.application.state === 'draft' && drop);
    return;
  }
  const mine = a.application.part ? await api('GET', `/parts/${id}`) : null;
  const results = a.documents.filter((d) => d.result);
  const files = a.documents.filter((d) => !d.result);
  const names = new Map(a.form.documents.map((d) => [d.id, inLang(d.name, lang)]));
  const row = (d) =>
    h(
      'li',
      {},
      h('strong', {}, names.get(d.document) || d.name),
      ' ',
      d.number && `№ ${d.number} `,
      h('small', {}, d.revokedAt ? `${w.revoked} ${day(d.revokedAt)}${d.revokedWhy ? `: ${d.revokedWhy}` : ''}` : d.validUntil ? w.validUntil(day(d.validUntil)) : ''),
      ' ',
      button(w.download, () => get(d)),
    );
  show(
    head,
    mine && partOf(mine, again),
    a.complain && h('p', { className: 'marked' }, w.disagree, ' ', link(`#/service/${a.complain}`, w.complain)),
    results.length > 0 && sheet(w.results, h('ul', { className: 'papers' }, results.map(row))),
    a.due.amount > 0 && sheet(
      w.fees,
      h('p', { className: 'sum' }, `${w.total}: ${money(a.due.amount, a.due.currency)}`),
      me.pays
        ? h(
            'div',
            { className: 'row' },
            button(w.pay, async () => location.assign((await api('POST', `${at}/payments`, {})).url), 'main'),
            button(w.checkPaid, async () => {
              await api('POST', `${at}/payments/check`);
              await again();
            }),
          )
        : a.form.cash && h('p', {}, w.payLater),
    ), // prettier-ignore
    sheet(w.where, h(
      'ol',
      { className: 'history' },
      a.history.map((p) =>
        h(
          'li',
          { className: p.state },
          h('strong', {}, p.role),
          ' ',
          inLang(p.entity, lang),
          ` · ${w.decisions[p.state]} · ${day(p.closedAt || p.from)}`,
          p.note && h('p', {}, p.note),
        ),
      ),
    )), // prettier-ignore
    messages(a, at, again),
    files.length > 0 && sheet(w.files, h('ul', { className: 'papers' }, files.map(row))),
    h('details', { className: 'sheet' }, h('summary', {}, w.answers), answered(a, lang)),
  );
}

// invitation is where a link leads whom an applicant invites.
async function invitation(code) {
  const at = `/invitations/${code}`;
  const i = await api('GET', at);
  if (i.joined || i.own) return location.replace(`#/${i.own ? 'application' : 'part'}/${i.application}`);
  show(
    band(w.invitation),
    h('p', {}, h('strong', {}, i.from), ` ${w.invites}: `, h('strong', {}, inLang(i.title, lang))),
    i.over
      ? h('p', { className: 'failed' }, w.problems.OVER)
      : [
          h('p', { className: 'hint' }, w.joinHint),
          button(w.join, async () => (location.hash = `#/part/${(await api('POST', at)).application}`), 'main'),
        ],
  );
}

// part is an application of somebody else, that takes the reader too.
async function part(id) {
  const p = await api('GET', `/parts/${id}`);
  const names = new Map(p.names.map((d) => [d.id, inLang(d.name, lang)]));
  show(
    band(
      inLang(p.application.title, lang),
      h(
        'dl',
        { className: 'facts' },
        [[w.state, pill(w.states[p.application.state], tones[p.application.state])], [w.number, p.application.number]].map(([k, v]) => h('div', {}, h('dt', {}, k), h('dd', {}, v))), // prettier-ignore
      ),
    ),
    partOf(p, () => part(id)),
    p.documents.length > 0 &&
      sheet(
        w.papers,
        h(
          'ul',
          { className: 'papers' },
          p.documents.map((d) =>
            h('li', {}, h('strong', {}, names.get(d.document) || d.name), ' ', d.number && `№ ${d.number} `, button(w.download, () => download(`/parts/${id}/documents/${d.id}`, d.name))),
          ),
        ),
      ), // prettier-ignore
  );
}

// drawn is a QR code.
function drawn(rows, text) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', `-2 -2 ${rows.length + 4} ${rows.length + 4}`);
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', text);
  svg.classList.add('qr');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', rows.map((row, y) => [...row].map((c, x) => (c === '1' ? `M${x} ${y}h1v1h-1z` : '')).join('')).join(''));
  svg.append(path);
  return svg;
}

// partOf is what a party has to do now: pass on an invitation, or take their
// turn. again draws the page anew.
function partOf(p, again) {
  const at = `/parts/${p.application.id}`;
  const sent = (p.invitations || []).map((i) =>
    sheet(
      `${w.invite}: ${inLang(i.name, lang)}`,
      h('p', {}, w.inviteHint(when(i.until))),
      drawn(i.qr, w.invite),
      h(
        'div',
        { className: 'row' },
        navigator.share && button(w.share, () => navigator.share({ title: inLang(p.application.title, lang), url: i.link }).catch(() => {}), 'main'),
        button(w.copyLink, async () => {
          await navigator.clipboard.writeText(i.link);
          say(w.copied);
        }),
      ),
    ),
  );
  const no = p.mayRefuse && button(w.stop, async () => {
    if (!no.dataset.sure) {
      no.dataset.sure = '1';
      no.textContent = w.sureStop;
      return;
    }
    await api('POST', `${at}/refuse`, {});
    await again();
  }, 'quiet danger'); // prettier-ignore
  const stop = no && h('p', { className: 'stop' }, no);
  const t = p.turn;
  if (!t) return [sent, !p.application.endedAt && !sent.length && h('p', { className: 'marked' }, w.othersTurn), stop];
  const going = ['asking', 'waiting'].includes(t.signing?.state);
  if (going) {
    const here = location.hash;
    setTimeout(() => location.hash === here && again().catch((e) => say(e.message, true)), 2000);
    return [
      sheet(
        inLang(t.name, lang),
        h('p', {}, w.onPhone),
        t.signing.code && h('p', { className: 'code' }, t.signing.code),
        t.signing.code && h('p', { className: 'hint' }, w.sameCode),
      ),
      stop,
    ];
  }
  let answers = t.answers;
  const form = fields(t.elements, {
    lang,
    on: {
      change: async (id, value) => {
        answers = { ...answers, [id]: value };
        const next = (await api('PATCH', at, { values: { [id]: value } })).turn;
        if (next) form.update({ ...next, answers });
      },
    },
  });
  form.update(t);
  const { due } = t;
  return [
    sent,
    sheet(
      inLang(t.name, lang),
      h('p', { className: 'hint' }, w.untilWhen(when(t.until))),
      form.el,
      t.sign && h('p', {}, button(w.readPaper, () => download(`${at}/paper`, `${inLang(t.name, lang)}.pdf`))),
      due.amount > 0 && [
        h(
          'p',
          { className: 'sum' },
          due.fees.map((f) => inLang(t.feeNames[f.fee], lang)).join(', '),
          `: ${money(due.amount, due.currency)}`,
        ),
        me.pays
          ? h(
              'div',
              { className: 'row' },
              button(w.pay, async () => location.assign((await api('POST', `${at}/payments`, {})).url), 'main'),
              button(w.checkPaid, async () => {
                await api('POST', `${at}/payments/check`);
                await again();
              }),
            )
          : h('p', {}, w.problems.NO_ONLINE_PAYMENT),
      ],
      t.signing?.state === 'refused' && h('p', { className: 'failed' }, w.notSigned[t.signing.why] || w.notSigned.FAILED),
      due.amount === 0 &&
        h('p', { className: 'decide' }, button(
          t.sign ? w.agreeSign : w.agree,
          async () => {
            // The last answer may still be on its way.
            document.activeElement?.blur?.();
            form.showFaults();
            try {
              await api('POST', `${at}/agree`, { confirmed: true });
            } catch (e) {
              if (e.code === 'INCOMPLETE') {
                form.update({ ...(await api('GET', at)).turn, answers });
                form.toFault();
              }
              throw e;
            }
            await again();
          },
          'main',
        )),
    ),
    stop,
  ];
}

function messages(a, at, again) {
  if (!a.messages.length && !a.mayWrite) return null;
  const text = h('textarea', { rows: 3, 'aria-label': w.write, required: true, maxLength: 5000 });
  if (a.messages.some((m) => !m.fromApplicant && !m.readAt)) api('POST', `${at}/messages/read`).catch(() => {});
  return h(
    'section',
    { className: 'sheet' },
    h('h2', {}, w.messages),
    h(
      'ol',
      { className: 'messages' },
      a.messages.map((m) =>
        h(
          'li',
          { className: m.fromApplicant ? 'mine' : '' },
          h('p', { className: 'hint' }, `${m.fromApplicant ? w.you : m.author || w.office} · ${when(m.createdAt)}`),
          h('p', {}, m.text),
        ),
      ),
    ),
    a.mayWrite &&
      h(
        'form',
        {
          onsubmit: async () => {
            await leaving?.();
            await api('POST', `${at}/messages`, { text: text.value });
            await again();
          },
        },
        text,
        h('button', { type: 'submit', className: 'quiet' }, w.sendMessage),
      ),
  );
}

async function documents() {
  const { documents: all } = await api('GET', '/documents');
  const row = (d) =>
    h(
      'li',
      {},
      h('strong', {}, inLang(d.title, lang)),
      ' ',
      d.number && `№ ${d.number} `,
      h('small', {}, d.revokedAt ? `${w.revoked} ${day(d.revokedAt)}${d.revokedWhy ? `: ${d.revokedWhy}` : ''}` : d.validUntil ? w.validUntil(day(d.validUntil)) : ''),
      ' ',
      link(`#/${d.part ? 'part' : 'application'}/${d.application}`, d.applicationNumber || w.states.draft),
      ' ',
      button(w.download, () => download(`/${d.part ? 'parts' : 'applications'}/${d.application}/documents/${d.id}`, d.name)),
    );
  const results = all.filter((d) => d.result);
  const given = all.filter((d) => !d.result);
  show(
    band(w.papers),
    !all.length && h('p', {}, w.nothing),
    results.length > 0 && sheet(w.results, h('ul', { className: 'papers' }, results.map(row))),
    given.length > 0 && sheet(w.files, h('ul', { className: 'papers' }, given.map(row))),
  );
}

// mandates is who applies for whom: what the person may do for others, and
// whom they let act for themselves.
async function mandates() {
  const [{ number, held, given }, { services: all }] = await Promise.all([api('GET', '/mandates'), api('GET', '/services')]);
  // Whom the sign-in said no number of, nobody can name: they share it and come back.
  if (!number) return show(band(w.mandates, h('p', {}, w.mandatesHint)), h('p', {}, w.noNumber), button(signInWith(w.signInAgain), () => signIn(), 'main'));
  const names = new Map(all.map((s) => [s.key, inLang(s.name, lang)]));
  const about = (m) => [m.services ? m.services.map((k) => names.get(k) || k).join(', ') : w.allServices, m.until ? w.untilDay(day(m.until)) : w.noEnd].join(' · ');
  // What a register says ends there, and has no button here.
  const end = (m, text) =>
    m.given &&
    button(text, async () => {
      await api('DELETE', `/mandates/${m.id}`);
      await mandates();
      say(w.mandateEnded);
    });
  const row = (m, name, text) =>
    h('li', {}, h('strong', {}, name), ' ', h('small', {}, [w.kinds[m.kind], about(m), !m.given && w.fromRegister].filter(Boolean).join(' · ')), ' ', end(m, text));
  const holder = h('input', { id: 'holder', required: true, maxLength: 200, autocomplete: 'off', inputMode: 'numeric' });
  const which = h('select', { id: 'which' }, h('option', { value: '' }, w.allServices), all.map((s) => h('option', { value: s.key }, inLang(s.name, lang))));
  const year = new Date();
  year.setFullYear(year.getFullYear() + 1);
  const most = new Date();
  most.setFullYear(most.getFullYear() + 3);
  const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const today = new Date();
  today.setDate(today.getDate() + 1);
  const until = h('input', { id: 'until', type: 'date', required: true, value: iso(year), min: iso(today), max: iso(most) });
  show(
    band(w.mandates, h('p', {}, w.mandatesHint)),
    h('p', {}, `${w.yourNumber}: `, h('strong', {}, number), ' ', h('small', {}, w.yourNumberHint)),
    held.length > 0 && sheet(w.iActFor, h('ul', { className: 'papers' }, held.map((m) => row(m, m.personName || m.person, w.giveUp)))),
    sheet(
      w.actForMe,
      given.length > 0 && h('ul', { className: 'papers' }, given.map((m) => row(m, m.holderName ? `${m.holderName} (${m.holder})` : m.holder, w.takeBack))),
      h(
        'form',
        {
          className: 'give',
          onsubmit: async () => {
            // To the end of that day, where the person is.
            await api('POST', '/mandates', { holder: holder.value.trim(), services: which.value ? [which.value] : undefined, until: new Date(`${until.value}T23:59:59`).toISOString() });
            await mandates();
            say(w.mandateGiven);
          },
        },
        h('h3', {}, w.give),
        h('p', {}, h('label', { htmlFor: 'holder' }, w.holderNumber), holder),
        h('p', {}, h('label', { htmlFor: 'which' }, w.whichService), which),
        h('p', {}, h('label', { htmlFor: 'until' }, w.until), until),
        h('button', { type: 'submit', className: 'main' }, w.give),
      ),
    ),
  );
}

async function route() {
  const [, where = '', id = ''] = location.hash.split('/');
  try {
    await leaving?.();
  } catch (e) {
    say(e.message, true);
  }
  leaving = null;
  say('');
  top();
  arriving = true;
  if (!me.signedIn && ['applications', 'application', 'documents', 'mandates', 'invitation', 'part'].includes(where)) {
    const to = ['invitation', 'part'].includes(where) ? `${where}/${id}` : '';
    show(
      band(where === 'invitation' ? w.invitation : w.mine, where === 'invitation' && h('p', {}, w.invitationHint)),
      me.signIn ? button(signInWith(w.signIn), () => signIn('', to), 'main') : h('p', {}, w.noSignIn),
    );
    return;
  }
  try {
    if (where === 'service') await service(decodeURIComponent(id));
    else if (where === 'applications') await applications();
    else if (where === 'application') await application(id);
    else if (where === 'invitation') await invitation(id);
    else if (where === 'part') await part(id);
    else if (where === 'documents') await documents();
    else if (where === 'mandates') await mandates();
    else if (where === 'services') await services(decodeURIComponent(id));
    else await home();
  } catch (e) {
    show();
    say(e.message, true);
  }
}

addEventListener('hashchange', route);
say(w.loading);
me = await api('GET', '/me').catch(() => me);
await route();
const how = new URLSearchParams(location.search).get('signin');
if (how) {
  history.replaceState(null, '', '/portal');
  say(w.signin[how] || '', true);
}
