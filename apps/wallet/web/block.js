// The block's own page, for those who run it: what is issued by whom, who may
// ask for what, how much of it goes on, and the keys. The shell hands it a
// launch token over the app bridge (/app-sdk.js, docs/APPS.md).
const $ = (id) => document.getElementById(id);
let token = '';
let config = {};
let types = [];
let clients = [];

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

class Refused extends Error {
  constructor(status, said) {
    super(status === 401 ? 'Дахин нэвтэрнэ үү.' : status === 403 ? 'Зөвхөн энэ блокийг ажиллуулдаг байгууллагын админ нээнэ.' : status === 400 ? `Бичсэнээ шалгана уу: ${said?.error || ''}` : 'Алдаа гарлаа, дахин оролдоно уу.');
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

// ---- What is issued ----

const key = (value, more) => input(value, { pattern: '[a-z][a-z0-9-]{1,40}', required: true, ...more });
const whose = (id) => el('select', {}, el('option', { value: '' }, 'Зөвхөн админ'), clients.map((c) => el('option', { value: c.id, selected: c.id === id }, c.name)));
const nameOf = (id) => clients.find((c) => c.id === id)?.name || 'Зөвхөн админ';
const tick = (text, on) => { const box = el('input', { type: 'checkbox', checked: on }); return { box, line: el('label', { class: 'tick' }, box, text) }; };

async function load() {
  const [a, b] = await Promise.all([api('/v1/types'), api('/admin/keys')]);
  types = a.types;
  clients = b.keys.filter((k) => !k.revoked_at);
}

async function showTypes() {
  await load();
  const { types: counts } = await api('/v1/report');
  const n = (t, k) => String(counts.find((c) => c.key === t.key)?.[k] ?? 0);
  view(
    el('h2', {}, 'Баримтын төрөл'), el('p', { class: 'hint' }, 'Ямар баримтыг хэн олгохыг эндээс бүртгэнэ. Хэтэвч бүртгэлгүй олгогчийн баримтыг авахгүй.'),
    table('Баримтын төрлүүд', ['Нэр', 'Байгууллага', 'Олгох систем', 'Олгосон', 'Цуцалсан', 'Төлөв', ''], types.map((t) => [t.name, t.organization, t.signIn ? 'Иргэн өөрөө авна' : nameOf(t.client), n(t, 'issued'), n(t, 'revoked'), el('span', { class: `pill ${t.open ? 'good' : ''}` }, t.open ? 'Олгож байна' : 'Хаасан'), button('Засах', () => showType(t))]), 'Төрөл алга.'),
    button('Төрөл нэмэх', () => showType(null), ''),
  );
}

function showType(was) {
  const t = was || { key: '', client: '', name: '', nameEn: '', organization: '', organizationEn: '', claims: [{ name: '', label: '', labelEn: '' }], validDays: 365, signIn: false, open: true };
  const f = { key: key(t.key, { readonly: Boolean(was) }), name: input(t.name, { required: true }), nameEn: input(t.nameEn), organization: input(t.organization, { required: true }), organizationEn: input(t.organizationEn), client: whose(t.client), validDays: input(String(t.validDays), { type: 'number', min: 1, max: 3660, required: true }) };
  const own = tick('Иргэн нэвтэрч, өөрөө авна', t.signIn);
  const on = tick('Олгож байна', t.open);
  const list = el('div', { class: 'many' });
  const row = (c) => {
    const i = [input(c.name, { required: true, pattern: '[a-z][a-z0-9_]{0,40}' }), input(c.label, { required: true }), input(c.labelEn)];
    const box = el('fieldset', {}, el('div', { class: 'cells' }, field('Код', i[0], 'Латин жижиг үсэг, тоо, _'), field('Нэр', i[1]), field('Англи нэр', i[2])), button('Хасах', () => box.remove()));
    box.read = () => ({ name: i[0].value.trim(), label: i[1].value.trim(), labelEn: i[2].value.trim() });
    return box;
  };
  list.append(...t.claims.map(row));
  view(el('h2', {}, was ? t.name : 'Шинэ төрөл'), el('form', { class: 'wide', onsubmit: guard(async () => {
    const claims = [...list.children].map((b) => b.read());
    await send('PUT', `/v1/types/${f.key.value}`, { client: f.client.value, name: f.name.value.trim(), nameEn: f.nameEn.value.trim(), organization: f.organization.value.trim(), organizationEn: f.organizationEn.value.trim(), validDays: Number(f.validDays.value), signIn: own.box.checked, open: on.box.checked, claims });
    await showTypes();
    say('Хадгаллаа.');
  }) },
    el('div', { class: 'cells' }, field('Нэр', f.name), field('Англи нэр', f.nameEn), field('Байгууллага', f.organization), field('Байгууллагын англи нэр', f.organizationEn), field('Түлхүүр үг', f.key, 'Хаягт орно, дараа нь өөрчлөхгүй'), field('Олгох систем', f.client), field('Хүчинтэй хоног', f.validDays)),
    own.line, el('p', { class: 'hint' }, 'Иргэн өөрөө авах баримтад зөвхөн family_name, given_name, birthdate, age_over_18 орно.'), on.line,
    el('h3', {}, 'Дотор нь байх мэдээлэл'), list, button('Мэдээлэл нэмэх', () => list.append(row({ name: '', label: '', labelEn: '' }))),
    el('div', { class: 'acts' }, el('button', { type: 'submit' }, 'Хадгалах'), button('Болих', showTypes))));
}

// ---- Who asks ----

async function showVerifiers() {
  await load();
  const [{ verifiers }, { verifiers: counts }] = await Promise.all([api('/v1/verifiers'), api('/v1/report')]);
  const n = (v, k) => String(counts.find((c) => c.key === v.key)?.[k] ?? 0);
  view(
    el('h2', {}, 'Шалгагч'), el('p', { class: 'hint' }, 'Байгууллага иргэнээс зөвхөн энд зөвшөөрсөн мэдээллийг асууж чадна. Тоо нь сүүлийн 30 хоногийнх.'),
    table('Шалгагчид', ['Нэр', 'Асуух систем', 'Асуусан', 'Үзүүлсэн', 'Татгалзсан', 'Тэнцээгүй', 'Төлөв', ''], verifiers.map((v) => [v.name, nameOf(v.client), n(v, 'asked'), n(v, 'shown'), n(v, 'refused'), n(v, 'failed'), el('span', { class: `pill ${v.open ? 'good' : ''}` }, v.open ? 'Нээлттэй' : 'Хаасан'), button('Засах', () => showVerifier(v))]), 'Шалгагч алга.'),
    types.length ? button('Шалгагч нэмэх', () => showVerifier(null), '') : el('p', { class: 'hint' }, 'Эхлээд баримтын төрөл нэмнэ үү.'),
  );
}

function showVerifier(was) {
  const v = was || { key: '', client: '', name: '', nameEn: '', allowed: {}, demo: false, open: true };
  const f = { key: key(v.key, { readonly: Boolean(was) }), name: input(v.name, { required: true }), nameEn: input(v.nameEn), client: whose(v.client) };
  const demo = tick('Хэн ч хуудсан дээр туршиж болно', v.demo);
  const on = tick('Нээлттэй', v.open);
  const asks = types.map((t) => {
    const use = tick('Энэ баримтыг асууж болно', t.key in v.allowed);
    const claims = t.claims.map((c) => ({ name: c.name, ...tick(c.label, v.allowed[t.key]?.includes(c.name)) }));
    return { t, use, claims, box: el('fieldset', {}, el('legend', {}, t.name), use.line, claims.map((c) => c.line)) };
  });
  view(el('h2', {}, was ? v.name : 'Шинэ шалгагч'), el('form', { class: 'wide', onsubmit: guard(async () => {
    const allowed = Object.fromEntries(asks.filter((a) => a.use.box.checked).map((a) => [a.t.key, a.claims.filter((c) => c.box.checked).map((c) => c.name)]));
    if (!Object.keys(allowed).length) return say('Дор хаяж нэг баримт сонгоно уу.', true);
    await send('PUT', `/v1/verifiers/${f.key.value}`, { client: f.client.value, name: f.name.value.trim(), nameEn: f.nameEn.value.trim(), demo: demo.box.checked, open: on.box.checked, allowed });
    await showVerifiers();
    say('Хадгаллаа.');
  }) },
    el('div', { class: 'cells' }, field('Нэр', f.name, 'Иргэнд ингэж харагдана'), field('Англи нэр', f.nameEn), field('Түлхүүр үг', f.key, 'Дараа нь өөрчлөхгүй'), field('Асуух систем', f.client)),
    demo.line, on.line, el('h3', {}, 'Юу асууж болох'), el('p', { class: 'hint' }, 'Мэдээлэл сонгоогүй бол зөвхөн нэргүй тэмдэг очно.'), el('div', { class: 'many' }, asks.map((a) => a.box)),
    el('div', { class: 'acts' }, el('button', { type: 'submit' }, 'Хадгалах'), button('Болих', showVerifiers))));
}

// ---- Keys and the audit log ----

async function showKeys(made) {
  const [{ keys }, { entries }] = await Promise.all([api('/admin/keys'), api('/admin/audit')]);
  const name = input('', { required: true, maxlength: 200 });
  const can = config.permissions.map((p) => el('label', { class: 'tick' }, el('input', { type: 'checkbox', value: p }), p));
  view(
    el('h2', {}, 'Түлхүүр'), el('p', { class: 'hint' }, 'Энэ блокийг дуудах систем бүр өөрийн түлхүүртэй байна.'),
    made && el('p', { class: 'key', role: 'alert' }, `Түлхүүрийг одоо хуулж авна уу, дахин харагдахгүй: ${made}`),
    table('Түлхүүрүүд', ['Систем', 'Эрх', 'Төлөв', ''], keys.map((k) => [k.name, k.permissions.join(', '), k.revoked_at ? `Хүчингүй болсон ${when(k.revoked_at)}` : `Гаргасан ${when(k.created_at)}`, !k.revoked_at && twice('Хүчингүй болгох', async () => { await api(`/admin/keys/${encodeURIComponent(k.id)}`, { method: 'DELETE' }); await showKeys(); })]), 'Түлхүүр алга.'),
    el('form', { onsubmit: guard(async () => {
      const permissions = can.map((l) => l.querySelector('input')).filter((i) => i.checked).map((i) => i.value);
      if (!permissions.length) return say('Дор хаяж нэг эрх сонгоно уу.', true);
      await showKeys((await send('POST', '/admin/keys', { name: name.value, permissions })).key);
    }) }, el('h3', {}, 'Шинэ түлхүүр'), field('Системийн нэр', name), el('fieldset', {}, el('legend', {}, 'Эрх'), can), el('button', { type: 'submit' }, 'Түлхүүр гаргах')),
    el('h3', {}, 'Аудит'),
    table('Аудит', ['Хэзээ', 'Үйлдэл', 'Юунд', 'Хэн'], entries.map((e) => [when(e.at), e.action, e.target, e.actor]), 'Бичлэг алга.'),
  );
}

const parts = [['Баримт', showTypes], ['Шалгагч', showVerifiers], ['Удирдлага', () => showKeys()]];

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
    $('top').replaceChildren(...parts.map(([name], i) => el('button', { type: 'button', class: 'link', onclick: guard(() => open(i)) }, name)));
    $('top').hidden = false;
    await open(0);
  })();
}
start();
