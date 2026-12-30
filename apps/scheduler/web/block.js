// The block's own page, for those who run it: who comes today, the offices with
// their windows and services, how it goes, and the keys. The shell hands it a
// launch token over the app bridge (/app-sdk.js, docs/APPS.md).
const $ = (id) => document.getElementById(id);
let token = '';
let config = {};
let offices = [];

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

const say = (text, failed = false) => {
  $('status').textContent = text;
  $('status').classList.toggle('failed', failed);
};
const p2 = (n) => String(n).padStart(2, '0');
const when = (iso) => {
  const d = new Date(iso);
  return `${d.getFullYear()}.${p2(d.getMonth() + 1)}.${p2(d.getDate())} ${p2(d.getHours())}:${p2(d.getMinutes())}`;
};
const today = () => new Date().toLocaleDateString('sv');

const known = {
  AFFECTED: (d) => `Энэ өөрчлөлтөөр ${d?.bookings ?? ''} захиалгын цаг үлдэхгүй болно.`,
  NOT_NOW: () => 'Ирсэн эсэхийг тухайн өдрөөс нь маргааш хүртэл тэмдэглэнэ.',
  OVER: () => 'Энэ цаг өнгөрсөн эсвэл цуцлагдсан байна.',
  REGISTERED: () => 'Ийм нэртэй байгууллага бүртгэлтэй байна.',
  HOURS: () => 'Энэ цонх өөр газарт яг энэ цагт ажиллаж байна.',
};

class Refused extends Error {
  constructor(status, said) {
    const text = known[said?.code]?.(said.details);
    super(text || (status === 401 ? 'Дахин нэвтэрнэ үү.' : status === 403 ? 'Зөвхөн энэ блокийг ажиллуулдаг байгууллагын админ нээнэ.' : status === 400 ? `Бичсэнээ шалгана уу: ${said?.error || ''}` : 'Алдаа гарлаа, дахин оролдоно уу.'));
    this.code = said?.code;
  }
}

async function api(path, init = {}, again = true) {
  const res = await fetch(path, { ...init, headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' } });
  // The launch token is short-lived: ask the shell for a fresh one, once.
  if (res.status === 401 && again) {
    token = await window.NexusApp.refreshToken();
    return api(path, init, false);
  }
  if (!res.ok) throw new Refused(res.status, await res.json().catch(() => null));
  return res.status === 204 ? null : res.json();
}

const send = (method, path, body) => api(path, { method, body: JSON.stringify(body) });

const guard = (fn) => async (event) => {
  event?.preventDefault();
  const button = event?.submitter || (event?.currentTarget instanceof HTMLButtonElement && event.currentTarget);
  if (button) button.disabled = true;
  try {
    await fn(event);
  } catch (e) {
    say(e instanceof Refused ? e.message : 'Алдаа гарлаа, дахин оролдоно уу.', true);
    if (!(e instanceof Refused)) console.error(e);
  } finally {
    if (button) button.disabled = false;
  }
};

const button = (text, fn, kind = 'quiet') => el('button', { type: 'button', class: kind, onclick: guard(fn) }, text);
// A second press confirms what cannot be taken back.
const twice = (text, fn) => {
  const b = button(text, async () => {
    if (b.dataset.sure) return fn();
    b.dataset.sure = '1';
    b.textContent = 'Итгэлтэй байна уу?';
  }, 'quiet danger');
  return b;
};
const view = (...what) => $('view').replaceChildren(...what.flat(3).filter(Boolean));
let last = 0;
const field = (label, input, hint) => {
  input.id ||= `f${++last}`;
  return el('div', { class: 'field' }, el('label', { for: input.id }, label), input, hint && el('p', { class: 'hint' }, hint));
};
const input = (value = '', more = {}) => el('input', { value, maxlength: 300, ...more });
const area = (value = '', more = {}) => el('textarea', { rows: 3, maxlength: 1000, ...more }, value);
const table = (name, heads, rows, empty) =>
  rows.length ? el('div', { class: 'scroll' }, el('table', {}, el('caption', {}, name), el('thead', {}, el('tr', {}, heads.map((h) => el('th', { scope: 'col' }, h)))), el('tbody', {}, rows.map((r) => el('tr', {}, r.map((c) => el('td', {}, c))))))) : el('p', { class: 'hint' }, empty);

// ---- Who comes ----

const states = { confirmed: ['Баталгаажсан', ''], started: ['Одоо', 'now'], completed: ['Тэмдэглээгүй', 'paused'], attended: ['Ирсэн', 'good'], 'no-show': ['Ирээгүй', 'bad'], cancelled: ['Цуцалсан', ''] };
let chosen = '';
let day = '';

async function showDay() {
  if (!offices.length) return view(el('h2', {}, 'Захиалга'), el('p', { class: 'hint' }, 'Төв бүртгээгүй байна.'), button('Төв нэмэх', () => showOffice(null), ''));
  chosen ||= offices[0].key;
  day ||= today();
  const { bookings } = await api(`/v1/offices/${chosen}/bookings?from=${day}&to=${day}`);
  const which = el('select', { onchange: guard(async () => { chosen = which.value; await showDay(); }) }, offices.map((o) => el('option', { value: o.key, selected: o.key === chosen }, o.name)));
  const date = el('input', { type: 'date', value: day, onchange: guard(async () => { day = date.value || today(); await showDay(); }) });
  const live = bookings.filter((b) => b.status !== 'cancelled');
  const count = (s) => live.filter((b) => b.status === s).length;
  const mark = async (b, status) => { await send('POST', `/v1/bookings/${b.id}/attendance`, { status }); await showDay(); say('Тэмдэглэлээ.'); };
  const cancel = (b, cell) => {
    const why = input('', { required: true, placeholder: 'Шалтгаан', 'aria-label': 'Цуцлах шалтгаан' });
    cell.replaceChildren(el('form', { class: 'why', onsubmit: guard(async () => { await send('POST', `/v1/bookings/${b.id}/cancel`, { reason: why.value }); await showDay(); say('Цуцалж, иргэнд мэдэгдлээ.'); }) }, why, el('button', { type: 'submit', class: 'danger' }, 'Цуцлах')));
    why.focus();
  };
  view(
    el('h2', {}, 'Захиалга'),
    el('form', { class: 'bar', onsubmit: (e) => e.preventDefault() }, field('Төв', which), field('Өдөр', date)),
    el('dl', { class: 'numbers' }, [['Захиалга', live.length], ['Ирсэн', count('attended')], ['Ирээгүй', count('no-show')], ['Тэмдэглээгүй', count('completed')]].map(([k, n]) => el('div', { class: k === 'Тэмдэглээгүй' && n ? 'now' : null }, el('dt', {}, k), el('dd', {}, String(n))))),
    el('div', { class: 'daily' }, table('Өдрийн захиалга', ['Цаг', 'Код', 'Хүн', 'Үйлчилгээ', 'Цонх', 'Төлөв', ''], bookings.map((b) => {
      const acts = el('div', { class: 'acts' });
      if (b.status !== 'cancelled' && b.from.slice(0, 10) <= today()) {
        if (b.status !== 'attended') acts.append(button('Ирсэн', () => mark(b, 'attended')));
        if (b.status !== 'no-show') acts.append(button('Ирээгүй', () => mark(b, 'no-show')));
      }
      if (b.status === 'confirmed') acts.append(button('Цуцлах', () => cancel(b, acts), 'quiet danger'));
      const [word, tone] = states[b.status];
      return [`${b.from.slice(11, 16)}–${b.to.slice(11, 16)}`, b.code, b.person, b.service, b.window, el('span', { class: `pill ${tone}` }, word), acts];
    }), 'Энэ өдөр захиалга алга.')),
  );
}

// ---- Offices ----

const week = ['Даваа', 'Мягмар', 'Лхагва', 'Пүрэв', 'Баасан', 'Бямба', 'Ням'];

function showOffices() {
  view(
    el('div', { class: 'row' }, el('h2', {}, 'Төвүүд'), button('Төв нэмэх', () => showOffice(null), '')),
    table('Төвүүд', ['Нэр', 'Хаяг', 'Цонх', 'Үйлчилгээ', 'Захиалга', ''], offices.map((o) => [o.name, o.address, String(o.windows.length), String(o.services.length), el('span', { class: `pill ${o.open ? 'good' : ''}` }, o.open ? 'Нээлттэй' : 'Хаалттай'), button('Засах', () => showOffice(o))]), 'Төв бүртгээгүй байна.'),
  );
}

const hoursOf = (w, d) => w.hours.filter((h) => h.day === d).map((h) => `${h.from}-${h.to}`).join(', ');
const lines = (text) => text.split('\n').map((s) => s.trim()).filter(Boolean);

// many is a list of parts that can be added to and taken from.
function many(name, items, blank, draw) {
  const box = el('div', { class: 'many' });
  const all = [];
  const add = (item) => {
    const part = draw(item);
    const sheet = el('fieldset', {}, part.fields, twice('Хасах', () => { all.splice(all.indexOf(part), 1); sheet.remove(); }));
    all.push(part);
    box.append(sheet);
    return sheet;
  };
  items.forEach(add);
  return { box: el('section', {}, el('h3', {}, name), box, button('Нэмэх', () => add(blank()).querySelector('input').focus())), read: () => all.map((p) => p.read()) };
}

function showOffice(o) {
  const fresh = !o;
  o ||= { key: '', name: '', open: false, organizer: { name: '', email: '', phone: '' }, windows: [], services: [], closures: [] };
  const f = {
    key: input(o.key, { required: true, pattern: '[a-z0-9]([a-z0-9\\-]*[a-z0-9])?', maxlength: 50, title: 'Латин жижиг үсэг, тоо, зураас', disabled: !fresh }),
    name: input(o.name, { required: true }), nameEn: input(o.nameEn), address: input(o.address), addressEn: input(o.addressEn), phone: input(o.phone, { type: 'tel' }),
    email: input(o.email, { type: 'email' }), who: input(o.organizer.name, { required: true }), mail: input(o.organizer.email, { type: 'email', required: true }), open: el('input', { type: 'checkbox', checked: o.open }),
  };
  const windows = many('Цонх', o.windows, () => ({ key: '', name: '', hours: [1, 2, 3, 4, 5].flatMap((d) => [{ day: d, from: '09:00', to: '13:00' }, { day: d, from: '14:00', to: '18:00' }]) }), (w) => {
    const key = input(w.key, { required: true, pattern: '[a-z0-9\\-]+', maxlength: 50, title: 'Латин жижиг үсэг, тоо' });
    const name = input(w.name, { required: true, maxlength: 100 });
    const nameEn = input(w.nameEn, { maxlength: 100 });
    const hours = week.map((_, i) => input(hoursOf(w, i + 1), { placeholder: 'амарна', pattern: '\\s*(\\d\\d:\\d\\d\\s*-\\s*\\d\\d:\\d\\d\\s*(,\\s*|$))*', title: '09:00-13:00, 14:00-18:00' }));
    return {
      fields: [el('div', { class: 'cells' }, field('Нэр', name), field('Англи нэр', nameEn), field('Түлхүүр', key)), el('div', { class: 'cells hours' }, hours.map((h, i) => field(week[i], h)))],
      read: () => ({ key: key.value.trim(), name: name.value, nameEn: nameEn.value, hours: hours.flatMap((h, i) => h.value.split(',').filter((s) => s.trim()).map((s) => { const [from, to] = s.split('-'); return { day: i + 1, from: from.trim(), to: to.trim() }; })) }),
    };
  });
  const services = many('Үйлчилгээ', o.services, () => ({ key: '', name: '', minutes: 20, noticeHours: 2, daysAhead: 30, perPerson: 1 }), (s) => {
    const n = (v, min, max) => input(String(v), { type: 'number', min, max, required: true });
    const v = {
      key: input(s.key, { required: true, pattern: '[a-z0-9\\-]+', maxlength: 50, title: 'Латин жижиг үсэг, тоо' }), name: input(s.name, { required: true, maxlength: 200 }), nameEn: input(s.nameEn, { maxlength: 200 }), about: area(s.about), aboutEn: area(s.aboutEn),
      bring: area((s.bring || []).join('\n')), bringEn: area((s.bringEn || []).join('\n')), minutes: n(s.minutes, 5, 480), notice: n(s.noticeHours, 0, 720), ahead: n(s.daysAhead, 1, 180), per: n(s.perPerson, 1, 10), windows: input((s.windows || []).join(', '), { placeholder: 'бүх цонх' }),
    };
    return {
      fields: [
        el('div', { class: 'cells' }, field('Нэр', v.name), field('Англи нэр', v.nameEn), field('Түлхүүр', v.key)),
        el('div', { class: 'cells' }, field('Тайлбар', v.about), field('Англи тайлбар', v.aboutEn), field('Авч очих зүйл', v.bring, 'Мөр бүрд нэг'), field('Англиар', v.bringEn, 'Мөр бүрд нэг')),
        el('div', { class: 'cells' }, field('Үргэлжлэх минут', v.minutes), field('Хамгийн орой хэдэн цагийн өмнө', v.notice), field('Хэдэн өдрийн өмнөөс', v.ahead), field('Нэг хүн хэдэн цаг авах', v.per), field('Аль цонхонд', v.windows, 'Цонхны түлхүүр, таслалаар')),
      ],
      read: () => ({ key: v.key.value.trim(), name: v.name.value, nameEn: v.nameEn.value, about: v.about.value, aboutEn: v.aboutEn.value, bring: lines(v.bring.value), bringEn: lines(v.bringEn.value), minutes: Number(v.minutes.value), noticeHours: Number(v.notice.value), daysAhead: Number(v.ahead.value), perPerson: Number(v.per.value), windows: v.windows.value.split(',').map((x) => x.trim()).filter(Boolean) }),
    };
  });
  const closures = many('Амрах өдөр', o.closures, () => ({ day: '', reason: '' }), (c) => {
    const d = el('input', { type: 'date', value: c.day, required: true });
    const why = input(c.reason, { maxlength: 200 });
    return { fields: el('div', { class: 'cells' }, field('Өдөр', d), field('Шалтгаан', why, 'Цаг нь цуцлагдсан хүн уншина')), read: () => ({ day: d.value, reason: why.value }) };
  });
  const warn = el('div', { class: 'key', role: 'alert', hidden: true });
  const save = async (cancelAffected) => {
    const v = (x) => x.value.trim();
    await send('PUT', `/v1/offices/${encodeURIComponent(v(f.key))}`, {
      name: v(f.name), nameEn: v(f.nameEn), category: o.category || 'office', address: v(f.address), addressEn: v(f.addressEn), phone: v(f.phone), email: v(f.email), website: o.website || '', open: f.open.checked,
      organizer: { name: v(f.who), email: v(f.mail), phone: o.organizer.phone }, windows: windows.read(), services: services.read(), closures: closures.read(), cancelAffected,
    });
    await loadOffices();
    showOffices();
    say('Хадгаллаа.');
  };
  view(
    button('‹ Төвүүд', showOffices, 'link'),
    el('h2', {}, fresh ? 'Шинэ төв' : o.name),
    el('form', {
      class: 'office',
      onsubmit: guard(async () => {
        try {
          await save(false);
        } catch (e) {
          if (e.code !== 'AFFECTED') throw e;
          warn.hidden = false;
          warn.replaceChildren(el('p', {}, `${e.message} Хадгалбал тэдгээрийг цуцалж, хүмүүст мэдэгдэнэ.`), button('Цуцалж хадгалах', () => save(true), 'danger'));
          warn.scrollIntoView({ block: 'center' });
        }
      }),
    },
      el('div', { class: 'cells' }, field('Нэр', f.name), field('Англи нэр', f.nameEn), field('Түлхүүр', f.key, 'Хаягт орно, дараа нь өөрчлөхгүй'), field('Хаяг', f.address), field('Англи хаяг', f.addressEn), field('Утас', f.phone), field('Имэйл', f.email)),
      el('div', { class: 'cells' }, field('Хариуцсан хүн', f.who), field('Түүний имэйл', f.mail, 'Цуцлалтын мэдэгдэл энд очно')),
      (f.open.id = 'open') && el('div', { class: 'check' }, f.open, el('label', { for: 'open' }, 'Иргэд харж, цаг захиална')),
      windows.box, services.box, closures.box, warn, el('button', { type: 'submit' }, 'Хадгалах')),
  );
}

// ---- How it goes ----

async function showReport() {
  const r = await api('/v1/report');
  const kinds = { booked: 'Баталгаажуулалт', reminder: 'Сануулга', moved: 'Цаг шилжсэн', cancelled: 'Цуцлалт', alert: 'Товлосон мэдэгдэл', registered: 'Бүртгэл', alarm: 'Дохио' };
  const how = { waiting: 'Хүлээж байна', sent: 'Илгээсэн', failed: 'Илгээгээгүй', cancelled: 'Цуцалсан' };
  view(
    el('h2', {}, 'Тайлан'), el('p', { class: 'hint' }, `${r.from.replaceAll('-', '.')} – ${r.to.replaceAll('-', '.')}`),
    r.now && el('dl', { class: 'numbers' }, [['Хүлээгдэж буй мэдэгдэл', r.now.waiting], ['Хамгийн их хоцорсон, минут', r.now.lateMinutes], ['Сүүлийн цагт илгээсэн', r.now.sentLastHour], ['Сүүлийн цагт илгээж чадаагүй', r.now.failedLastHour]].map(([k, n]) => el('div', {}, el('dt', {}, k), el('dd', {}, String(n))))),
    el('h3', {}, 'Байгууллага, ангиллаар'),
    table('Байгууллага, ангиллаар', ['Байгууллага', 'Ангилал', 'Нийт', 'Цуцалсан', 'Хүн', 'Ирсэн', 'Ирээгүй', 'Тэмдэглээгүй'], r.entities.map((e) => [e.entity, e.category, ...[e.events, e.cancelled, e.subscribers, e.attended, e.noShow, e.unknown].map(String)]), 'Энэ хугацаанд юм алга.'),
    el('h3', {}, 'Мэдэгдэл'),
    table('Мэдэгдэл', ['Төрөл', 'Төлөв', 'Тоо', 'Уншсан'], r.alerts.map((a) => [kinds[a.kind] || a.kind, how[a.state], String(a.alerts), String(a.acknowledged)]), 'Мэдэгдэл алга.'),
  );
}

// ---- Keys, connections and the audit log ----

async function showKeys(made) {
  const [{ keys }, { entries }, { connections }, set] = await Promise.all([api('/admin/keys'), api('/admin/audit'), api('/v1/connections'), api('/v1/settings')]);
  const name = input('', { required: true, maxlength: 200 });
  const can = config.permissions.map((p) => el('label', { class: 'tick' }, el('input', { type: 'checkbox', value: p }), p));
  const alarm = input(set.alarmEmail, { type: 'email' });
  const numbers = { mostWaiting: 'Хүлээгдэх мэдэгдлийн дээд тоо', mostLate: 'Хоцрох дээд хугацаа, минут', mostFailed: 'Цагт илгээж чадаагүйн дээд тоо', attempts: 'Хэдэн удаа оролдох' };
  const limits = Object.keys(numbers).map((k) => input(String(set[k]), { type: 'number', min: 1, required: true }));
  view(
    el('h2', {}, 'Түлхүүр'), el('p', { class: 'hint' }, 'Энэ блокийг дуудах систем бүр өөрийн түлхүүртэй байна.'),
    made && el('p', { class: 'key', role: 'alert' }, `Түлхүүрийг одоо хуулж авна уу, дахин харагдахгүй: ${made}`),
    table('Түлхүүрүүд', ['Систем', 'Эрх', 'Төлөв', ''], keys.map((k) => [k.name, k.permissions.join(', '), k.revoked_at ? `Хүчингүй болсон ${when(k.revoked_at)}` : `Гаргасан ${when(k.created_at)}`, !k.revoked_at && twice('Хүчингүй болгох', async () => { await api(`/admin/keys/${encodeURIComponent(k.id)}`, { method: 'DELETE' }); await showKeys(); })]), 'Түлхүүр алга.'),
    el('form', { onsubmit: guard(async () => {
      const permissions = can.map((l) => l.querySelector('input')).filter((i) => i.checked).map((i) => i.value);
      if (!permissions.length) return say('Дор хаяж нэг эрх сонгоно уу.', true);
      await showKeys((await send('POST', '/admin/keys', { name: name.value, permissions })).key);
    }) }, el('h3', {}, 'Шинэ түлхүүр'), field('Системийн нэр', name), el('fieldset', {}, el('legend', {}, 'Эрх'), can), el('button', { type: 'submit' }, 'Түлхүүр гаргах')),
    el('form', { onsubmit: guard(async () => { await send('PUT', '/v1/settings', { alarmEmail: alarm.value.trim(), ...Object.fromEntries(Object.keys(numbers).map((k, i) => [k, Number(limits[i].value)])) }); say('Хадгаллаа.'); }) },
      el('h3', {}, 'Анхааруулга'), field('Хэнд мэдэгдэх имэйл', alarm), Object.values(numbers).map((n, i) => field(n, limits[i])), el('button', { type: 'submit' }, 'Хадгалах')),
    el('h3', {}, 'Холболт'), el('p', { class: 'hint' }, 'Мэдэгдэл messaging нэртэй холболтоор явна.'),
    table('Холболтууд', ['Нэр', 'Тайлбар', 'Хаяг'], connections.map((c) => [c.name, c.description, c.url]), 'Холболт алга: имэйл явахгүй.'),
    el('h3', {}, 'Аудит'),
    table('Аудит', ['Хэзээ', 'Үйлдэл', 'Юунд', 'Хэн'], entries.map((e) => [when(e.at), e.action, e.target, e.actor]), 'Бичлэг алга.'),
  );
}

async function loadOffices() {
  ({ offices } = await api('/v1/offices'));
}

const parts = [['Захиалга', showDay], ['Төвүүд', async () => { await loadOffices(); showOffices(); }], ['Тайлан', showReport], ['Удирдлага', () => showKeys()]];

async function open(i) {
  for (const [n, b] of [...$('top').children].entries()) n === i ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current');
  say('');
  await parts[i][1]();
}

async function start() {
  try {
    config = await (await fetch('/config.json')).json();
    await new Promise((ok, fail) => document.head.append(el('script', { src: config.sdk, onload: ok, onerror: fail })));
    // The SDK takes its host from the address, which whoever frames this page
    // writes: only this block's own platform is believed.
    if (!window.NexusApp.inHost || window.NexusApp.hostOrigin !== config.host) throw new Error('outside');
    token = window.NexusApp.launchToken || (await window.NexusApp.refreshToken());
  } catch {
    say('Энэ блокийг Nexus дотроос нээнэ үү.', true);
    return;
  }
  window.NexusApp.ready().catch(() => {});
  await guard(async () => {
    await loadOffices();
    $('top').replaceChildren(...parts.map(([name], i) => el('button', { type: 'button', class: 'link', onclick: guard(() => open(i)) }, name)));
    $('top').hidden = false;
    await open(0);
  })();
}
start();
