// The block's own page, for those who work on a site: its pages and what is in
// them, files, forms, settings and people. The shell hands it a launch token over
// the app bridge (/app-sdk.js, docs/APPS.md).
const $ = (id) => document.getElementById(id);
let token = '';
let config = {};
let me = {}; // who this is, and the sites they work on
let site = null; // the one that is open, with its settings
let pages = [];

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
const known = {
  CHANGED: (d) => `Та нээснээс хойш ${(d?.by && whoIs(d.by)) || 'өөр хүн'} энэ хуудсыг хадгалсан байна. Бичсэнээ хуулж аваад хуудсыг дахин нээнэ үү.`,
  FAULTS: () => 'Зочин бүрэн уншиж чадахгүй тул нийтэлсэнгүй. Доор тэмдэглэснийг засна уу.',
  ADDRESS_TAKEN: () => 'Ийм хаягтай хуудас байна. Өөр хаяг бичнэ үү.',
  HAS_PAGES: () => 'Дотор нь хуудас байна. Эхлээд тэдгээрийг зөөх эсвэл устгана уу.',
  IN_USE: (d) => `Үүнийг ${d?.pages ?? ''} газар хэрэглэж байна. Эхлээд тэндээс нь авна уу.`,
  CONTRAST: () => 'Энэ өнгөн дээр цагаан бичиг сайн уншигдахгүй. Илүү бараан өнгө сонгоно уу.',
  FILE_KIND: () => 'Ийм файл авахгүй. Зураг, PDF, видео, Word, Excel, PowerPoint, CSV, TXT байна, нэр нь агуулгатайгаа таарсан байна.',
  PICTURE: () => 'Зургийг уншиж чадсангүй, эсвэл хэт том байна.',
  TOO_LARGE: () => 'Хэт том байна.',
  KEY_TAKEN: () => 'Өөр сайт ийм түлхүүртэй агуулгатай байна.',
};

class Refused extends Error {
  constructor(status, said) {
    const text = known[said?.code]?.(said.details);
    super(text || (status === 401 ? 'Дахин нэвтэрнэ үү.' : status === 403 ? 'Танд ийм эрх алга. Сайтын удирдагчаас хүснэ үү.' : status === 400 ? `Бичсэнээ шалгана уу: ${said?.error || ''}` : 'Алдаа гарлаа, дахин оролдоно уу.'));
    this.code = said?.code;
    this.details = said?.details;
  }
}

async function api(path, init = {}, again = true) {
  const res = await fetch(path, { ...init, headers: { Authorization: `Bearer ${token}`, ...(init.kind !== null && { 'Content-Type': init.kind || 'application/json' }) } });
  // The launch token is short-lived: ask the shell for a fresh one, once.
  if (res.status === 401 && again) {
    token = await window.NexusApp.refreshToken();
    return api(path, init, false);
  }
  if (!res.ok) throw new Refused(res.status, await res.json().catch(() => null));
  return res.status === 204 ? null : init.file ? res.blob() : res.json();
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

// ---- What a page is made of ----

const kindsOfPart = {
  text: 'Бичвэр', image: 'Зураг', banner: 'Онцлох хэсэг', slider: 'Зургийн цуваа', cards: 'Холбоосын хавтан', grid: 'Зэрэгцээ багана', table: 'Хүснэгт',
  accordion: 'Нээгддэг жагсаалт', tabs: 'Таб', files: 'Татах файлууд', news: 'Мэдээний жагсаалт', form: 'Маягт', video: 'Видео', shared: 'Дундын агуулга', custom: 'Тусгай агуулга',
};
const partFields = {
  text: ['title', 'text', 'button', 'to'], image: ['title', 'image', 'text'], banner: ['title', 'text', 'image', 'button', 'to'], slider: ['title', 'items'], cards: ['title', 'text', 'items'],
  grid: ['title', 'columns', 'items'], table: ['title', 'rows'], accordion: ['title', 'items'], tabs: ['title', 'items'], files: ['title', 'text', 'items'], news: ['title', 'from', 'count'],
  form: ['title', 'text', 'fields', 'button'], video: ['title', 'file', 'captions', 'image', 'text'], shared: ['shared'], custom: ['title', 'custom'],
};
// What the items of a part may be, and what of them is asked.
const inside = { slider: ['banner', 'image'], cards: { type: 'text', ask: ['title', 'text', 'image', 'to'] }, files: { type: 'text', ask: ['title', 'file'] }, grid: ['text', 'image', 'files', 'table', 'shared'], accordion: ['text', 'files', 'table', 'image'], tabs: ['text', 'files', 'table', 'accordion', 'image'] };
const faultText = {
  NO_TITLE: () => 'Үндсэн хэл дээрх гарчиг алга.', NO_ALT: () => 'Зурагт юу байгааг бичнэ үү: хараагүй хүн үүнийг сонсоно.', NO_CAPTIONS: () => 'Видеод хадмал (.vtt) эсвэл агуулгыг нь бичсэн тайлбар хэрэгтэй.',
  NO_LABEL: () => 'Үндсэн хэл дээрх нэр дутуу байна.', NO_FIELDS: () => 'Маягтад талбар алга.', BAD_LINK: (w) => `Холбоос буруу: ${w}`, NO_PAGE: () => 'Холбоос устсан хуудас руу заасан байна.',
  NO_FILE: () => 'Файл сонгоогүй эсвэл устсан байна.', NO_SHARED: () => 'Дундын агуулга сонгоогүй эсвэл устсан байна.', NO_KIND: () => 'Тусгай агуулгын төрөл сонгоогүй эсвэл устсан байна.',
};
const tongue = (code) => ({ mn: 'Монгол', en: 'Англи', ru: 'Орос', kk: 'Казах', zh: 'Хятад', ko: 'Солонгос', ja: 'Япон' })[code] || code.toUpperCase();
const inFirst = (w) => w?.[site?.languages[0]] || Object.values(w || {}).find(Boolean) || '';

let lang = ''; // the language that is being written
let changed = false;
let shared = [];
let kinds = [];
const touch = () => (changed = true);

// words is a box for a text in the language that is being written. Below it
// stands what the first language has.
function words(owner, key, label, { long, hint, required } = {}) {
  owner[key] ||= {};
  const first = site.languages[0];
  const box = long ? area(owner[key][lang] || '', { rows: long, maxlength: 100000 }) : input(owner[key][lang] || '', { required: required && lang === first });
  box.lang = lang;
  box.addEventListener('input', () => {
    owner[key][lang] = box.value;
    touch();
  });
  const f = field(label, box, lang !== first && owner[key][first] ? `${tongue(first)}: ${owner[key][first].slice(0, 160)}` : hint);
  if (long > 2) box.before(marks(box));
  return f;
}

// marks are the buttons that put the signs into a text.
function marks(box) {
  const put = (before, after = '', line = false) => {
    const { selectionStart: a, selectionEnd: b, value } = box;
    const chosen = value.slice(a, b) || 'текст';
    const start = line && a > 0 && value[a - 1] !== '\n' ? '\n\n' : '';
    box.setRangeText(start + before + (line ? chosen.split('\n').join(`\n${before.startsWith('#') ? '' : before}`) : chosen) + after, a, b, 'end');
    box.dispatchEvent(new Event('input'));
    box.focus();
  };
  const plain = (text, fn) => el('button', { type: 'button', class: 'quiet', onclick: fn }, text);
  const row = el('div', { class: 'marks' }, plain('Гарчиг', () => put('## ', '', true)), plain('Тод', () => put('**', '**')), plain('Жагсаалт', () => put('- ', '', true)), plain('Холбоос', () => {
    const owner = {};
    dialog('Холбоос', [linkTo(owner, 'to', 'Хаашаа')], 'Тавих', () => owner.to && put('[', `](${owner.to})`));
  }));
  return row;
}

function dialog(title, inside, done, fn) {
  const d = el('dialog', { 'aria-label': title }, el('form', { onsubmit: guard(async () => { await fn(); d.close(); }) }, el('h2', {}, title), inside, el('div', { class: 'row' }, el('button', { type: 'submit' }, done), button('Болих', () => d.close()))));
  d.addEventListener('close', () => d.remove());
  document.body.append(d);
  d.showModal();
  return d;
}

const pageOptions = (value, empty, only = () => true) => [el('option', { value: '' }, empty), ...inTree().filter(([p]) => only(p)).map(([p, depth]) => el('option', { value: p.id, selected: p.id === value }, `${'  '.repeat(depth)}${inFirst(p.content.title) || p.slug}`))];

// inTree are the pages with how deep they are, parents first.
function inTree() {
  const out = [];
  const walk = (parent, depth) => pages.filter((p) => (p.parent || null) === parent).forEach((p) => { out.push([p, depth]); walk(p.id, depth + 1); });
  walk(null, 0);
  return out;
}

function linkTo(owner, key, label) {
  const [kind, id] = (owner[key] || '').match(/^(page|file):(.*)$/)?.slice(1) || [owner[key] ? 'out' : '', owner[key] || ''];
  const where = el('select', {}, [['', 'Холбоосгүй'], ['page', 'Энэ сайтын хуудас'], ['file', 'Файл'], ['out', 'Гадна хаяг']].map(([v, t]) => el('option', { value: v, selected: v === kind }, t)));
  const rest = el('div');
  const set = (v) => { owner[key] = v; touch(); };
  const draw = (value) => {
    if (where.value === 'page') {
      const s = el('select', { 'aria-label': 'Хуудас', onchange: () => set(s.value && `page:${s.value}`) }, pageOptions(value, 'Хуудас сонгох'));
      rest.replaceChildren(s);
    } else if (where.value === 'file') {
      const holder = { file: value };
      rest.replaceChildren(fileBox(holder, 'file', 'Файл', () => set(holder.file && `file:${holder.file}`)));
    } else if (where.value === 'out') {
      const i = input(value, { type: 'url', placeholder: 'https://', 'aria-label': 'Гадна хаяг', maxlength: 2000, oninput: () => set(i.value.trim()) });
      rest.replaceChildren(i);
    } else rest.replaceChildren();
  };
  where.addEventListener('change', () => { set(''); draw(''); });
  draw(id);
  const f = field(label, where);
  f.append(rest);
  return f;
}

// ---- Files ----

const fileAt = (f, w) => `/s/${site.key}/_/files/${f.id}/${encodeURIComponent(f.name)}${w && f.width > w ? `?w=${w}` : ''}`;
const sizeOf = (n) => (n >= 1e6 ? `${(n / 1e6).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1000))} KB`);
const seen = new Map(); // files by their id

async function loadFiles(q = '') {
  const { files } = await api(`/v1/sites/${site.key}/files?q=${encodeURIComponent(q)}`);
  files.forEach((f) => seen.set(f.id, f));
  return files;
}

async function upload(list) {
  let last;
  for (const f of list) {
    const body = new FormData();
    body.append('file', f);
    last = await api(`/v1/sites/${site.key}/files`, { method: 'POST', body, kind: null });
    seen.set(last.id, last);
  }
  return last;
}

const thumb = (f) => (f?.kind.startsWith('image/') ? el('img', { src: fileAt(f, 640), alt: '', loading: 'lazy' }) : el('span', { class: 'ext' }, f ? f.name.split('.').pop().toUpperCase() : '—'));

function fileBox(owner, key, label, after = () => {}, only = '') {
  const box = el('div', { class: 'chosen' });
  const draw = () => {
    const f = seen.get(owner[key]);
    box.replaceChildren(owner[key] ? thumb(f) : '', el('span', {}, owner[key] ? f?.name || 'Өөр сайтын файл' : 'Сонгоогүй'), button(owner[key] ? 'Солих' : 'Сонгох', choose), owner[key] ? button('Авах', () => { owner[key] = ''; touch(); after(null); draw(); }) : '');
  };
  const choose = async () => {
    const list = el('div', { class: 'library' });
    const take = (f) => { owner[key] = f.id; touch(); after(f); draw(); d.close(); };
    const show = async (q) => list.replaceChildren(...(await loadFiles(q)).filter((f) => f.kind.startsWith(only)).map((f) => el('button', { type: 'button', class: 'quiet file', onclick: () => take(f) }, thumb(f), el('span', {}, f.name))));
    const add = el('input', { type: 'file', accept: only && `${only}*`, onchange: guard(async () => add.files.length && take(await upload(add.files))) });
    const find = input('', { type: 'search', oninput: guard(() => show(find.value)) });
    const d = dialog(label, [field('Компьютероос нэмэх', add), field('Файлаас хайх', find), list], 'Хаах', () => {});
    await show('');
  };
  draw();
  return el('div', { class: 'field' }, el('span', { class: 'name' }, label), box);
}

// ---- The parts in the editor ----

const fresh = (type) => ({ type, ...(type === 'grid' && { columns: 2, items: [{ type: 'text' }, { type: 'text' }] }), ...(type === 'table' && { rows: [[{}, {}], [{}, {}]] }), ...(type === 'news' && { count: 6 }), ...(type === 'form' && { fields: [] }) });
const withoutIds = (p) => { const { id, ...rest } = structuredClone(p); return { ...rest, ...(rest.items && { items: rest.items.map(withoutIds) }) }; };

// listOf draws things of which somebody changes the order, with one that adds.
function listOf(items, one, { add, name }) {
  const box = el('div', { class: 'many' });
  const draw = () => {
    box.replaceChildren(
      ...items.map((x, i) => {
        const move = (to) => { items.splice(to, 0, ...items.splice(i, 1)); touch(); draw(); };
        return el('fieldset', {}, el('legend', {}, name(x, i)), one(x), el('div', { class: 'acts' }, i > 0 && button('Дээш', () => move(i - 1)), i < items.length - 1 && button('Доош', () => move(i + 1)), x.type && kindsOfPart[x.type] && button('Хуулах', () => { localStorage.setItem('cms-part', JSON.stringify(withoutIds(x))); say('Хууллаа. Энэ эсвэл өөр хуудсанд «Хуулсныг тавих» гэж тавина.'); draw(); }), twice('Хасах', () => { items.splice(i, 1); touch(); draw(); })));
      }),
      add((x) => { items.push(x); touch(); draw(); }),
    );
  };
  draw();
  return box;
}

function partList(items, types = Object.keys(kindsOfPart), faults = []) {
  return listOf(items, (p) => partBox(p, partFields[p.type], faults), {
    name: (p) => kindsOfPart[p.type],
    add: (put) => {
      const which = el('select', { 'aria-label': 'Хэсгийн төрөл' }, types.filter((t) => (t !== 'shared' || shared.length) && (t !== 'custom' || kinds.length)).map((t) => el('option', { value: t }, kindsOfPart[t])));
      let held = null;
      try { held = JSON.parse(localStorage.getItem('cms-part')); } catch { /* nothing was copied */ }
      return el('div', { class: 'bar' }, which, button('Хэсэг нэмэх', () => put(fresh(which.value))), held && types.includes(held.type) && button('Хуулсныг тавих', () => put(structuredClone(held))));
    },
  });
}

function partBox(p, ask, faults = []) {
  const wrong = faults.filter((f) => f.part && f.part === p.id);
  return el('div', { class: 'part' }, wrong.map((f) => el('p', { class: 'failed' }, faultText[f.code]?.(f.what) || f.code)), ask.map((k) => fieldsOf[k](p, faults)));
}

const fieldsOf = {
  title: (p) => words(p, 'title', 'Гарчиг'),
  text: (p) => words(p, 'text', p.type === 'image' ? 'Зургийн доорх тайлбар' : p.type === 'video' ? 'Видеоны агуулга бичвэрээр' : 'Бичвэр', { long: p.type === 'image' ? 2 : 7 }),
  button: (p) => words(p, 'button', p.type === 'form' ? 'Илгээх товчны нэр' : 'Товчны нэр'),
  to: (p) => linkTo(p, 'to', 'Хаашаа хүргэх'),
  image: (p) => {
    const alt = el('div');
    const draw = () => {
      if (!p.image) return alt.replaceChildren();
      const none = el('input', { type: 'checkbox', checked: p.decorative, onchange: () => { p.decorative = none.checked; touch(); draw(); } });
      alt.replaceChildren(p.decorative ? '' : words(p, 'alt', 'Зурагт юу байна', { hint: 'Хараагүй хүн үүнийг сонсоно.' }), el('label', { class: 'tick' }, none, 'Зөвхөн чимэглэл'));
    };
    const box = fileBox(p, 'image', p.type === 'video' ? 'Нүүр зураг' : 'Зураг', (f) => {
      if (f && !Object.values(p.alt || {}).some(Boolean)) p.alt = { ...f.alt };
      draw();
    }, 'image/');
    draw();
    return el('div', {}, box, alt);
  },
  file: (p) => fileBox(p, 'file', p.type === 'video' ? 'Видео файл' : 'Файл', undefined, p.type === 'video' ? 'video/' : ''),
  captions: (p) => fileBox(p, 'captions', 'Хадмал (.vtt)', undefined, 'text/vtt'),
  columns: (p) => { const s = el('select', { onchange: () => { p.columns = Number(s.value); touch(); } }, [2, 3, 4].map((n) => el('option', { value: n, selected: n === p.columns }, String(n)))); return field('Хэдэн багана', s); },
  items: (p, faults) => {
    p.items ||= [];
    const has = inside[p.type];
    if (Array.isArray(has)) {
      return partList(p.items, has, faults);
    }
    return listOf(p.items, (x) => partBox(x, has.ask, faults), { name: (_, i) => String(i + 1), add: (put) => button('Нэмэх', () => put({ type: has.type })) });
  },
  from: (p) => { const s = el('select', { onchange: () => { p.from = s.value; touch(); } }, pageOptions(p.from, 'Сайтын бүх мэдээ')); return field('Аль хуудсан доторх мэдээ', s); },
  count: (p) => { const i = input(String(p.count || 6), { type: 'number', min: 1, max: 50, oninput: () => { p.count = Number(i.value); touch(); } }); return field('Нэг дор хэдийг харуулах', i); },
  shared: (p) => { const s = el('select', { onchange: () => { p.shared = s.value; touch(); } }, el('option', { value: '' }, 'Сонгох'), shared.map((x) => el('option', { value: x.key, selected: x.key === p.shared }, x.name))); return field('Дундын агуулга', s, 'Нэг газар засахад бүх хуудсанд өөрчлөгдөнө.'); },
  rows: (p) => {
    const box = el('div', { class: 'field' });
    const draw = () => {
      const wide = p.rows[0]?.length || 1;
      const cell = (w, r, c) => { const i = area(w[lang] || '', { rows: 1, 'aria-label': `${r + 1}-р мөр, ${c + 1}-р багана`, oninput: () => { w[lang] = i.value; touch(); } }); return el(r ? 'td' : 'th', {}, i); };
      const go = (fn) => () => { fn(); touch(); draw(); };
      box.replaceChildren(el('span', { class: 'name' }, 'Хүснэгт: эхний мөр нь толгой'), el('div', { class: 'cells' }, el('table', {}, p.rows.map((r, i) => el('tr', {}, r.map((w, j) => cell(w, i, j)))))),
        el('div', { class: 'acts' }, button('Мөр нэмэх', go(() => p.rows.push(Array.from({ length: wide }, () => ({}))))), button('Багана нэмэх', go(() => p.rows.forEach((r) => r.push({})))), p.rows.length > 2 && twice('Сүүлийн мөрийг хасах', go(() => p.rows.pop())), wide > 1 && twice('Сүүлийн баганыг хасах', go(() => p.rows.forEach((r) => r.pop())))));
    };
    draw();
    return box;
  },
  fields: (p) => {
    p.fields ||= [];
    const types = { text: 'Богино бичвэр', long: 'Урт бичвэр', email: 'И-мэйл', tel: 'Утас', number: 'Тоо', date: 'Огноо', choice: 'Сонголт', yes: 'Зөвшөөрөл (тэмдэглэнэ)' };
    return listOf(p.fields, (f) => {
      const choices = el('div');
      const draw = () => {
        if (f.type !== 'choice') return choices.replaceChildren();
        f.choices ||= [];
        const box = area(f.choices.map((c) => c[lang] || '').join('\n'), { oninput: () => { box.value.split('\n').forEach((t, i) => ((f.choices[i] ||= {})[lang] = t.trim())); if (lang === site.languages[0]) f.choices.length = box.value.split('\n').filter((t) => t.trim()).length; touch(); } });
        choices.replaceChildren(field('Сонголтууд, мөр бүрт нэг', box));
      };
      const type = el('select', { onchange: () => { f.type = type.value; touch(); draw(); } }, Object.entries(types).map(([k, t]) => el('option', { value: k, selected: k === f.type }, t)));
      const must = el('input', { type: 'checkbox', checked: f.required, onchange: () => { f.required = must.checked; touch(); } });
      draw();
      return el('div', { class: 'part' }, words(f, 'label', 'Асуулт', { required: true }), field('Хариулт', type), choices, el('label', { class: 'tick' }, must, 'Заавал бөглөнө'));
    }, { name: (_, i) => `${i + 1}-р талбар`, add: (put) => button('Талбар нэмэх', () => put({ name: `f${Date.now().toString(36)}`, type: 'text', label: {} })) });
  },
  custom: (p) => {
    p.values ||= {};
    const box = el('div', { class: 'part' });
    const s = el('select', { onchange: () => { p.kind = s.value; touch(); draw(); } }, el('option', { value: '' }, 'Сонгох'), kinds.map((k) => el('option', { value: k.key, selected: k.key === p.kind }, k.name)));
    const draw = () => box.replaceChildren(...(kinds.find((k) => k.key === p.kind)?.fields || []).map((f) => {
      if (f.type !== 'image' && f.type !== 'link') return words(p.values, f.name, f.label, { long: f.type === 'rich' ? 6 : 0 });
      const first = site.languages[0];
      const v = (p.values[f.name] ||= {});
      return f.type === 'image' ? fileBox(v, first, f.label) : linkTo(v, first, f.label);
    }));
    draw();
    return el('div', {}, field('Төрөл', s), box);
  },
};

// ---- The pages ----

const whoIs = (by) => (by.startsWith('client:') ? 'Систем' : by);
const states = { draft: ['Ноорог', 'paused'], review: ['Хянуулж байна', 'now'], published: ['Нийтэлсэн', 'good'] };
const rank = { reader: 1, editor: 2, publisher: 3, manager: 4 };
const can = (role) => rank[site.role] >= rank[role];

async function loadPages() {
  ({ pages } = await api(`/v1/sites/${site.key}/pages`));
}

const stateOf = (p) => {
  const [word, tone] = states[p.state];
  return [el('span', { class: `pill ${tone}` }, p.publishOn ? `Нийтлэх: ${when(p.publishOn)}` : word), p.live && p.state !== 'published' && el('small', {}, ' өмнөх хувилбар нь сайтад байна')];
};

async function showPages() {
  await loadPages();
  view(
    el('div', { class: 'row' }, el('h2', {}, 'Хуудас'), can('editor') && button('Хуудас нэмэх', () => showPage(null), ''), can('editor') && button('Мэдээ нэмэх', () => showPage(null, 'news'))),
    el('div', { class: 'tree' }, table('Хуудаснууд', ['Гарчиг', 'Төлөв', 'Зассан'], inTree().map(([p, depth]) => [
      el('div', { class: `in${Math.min(depth, 4)}` }, el('button', { type: 'button', class: 'link', onclick: guard(() => showPage(p.id)) }, inFirst(p.content.title) || p.slug), p.kind === 'news' && el('small', {}, ` мэдээ ${(p.content.date || '').replaceAll('-', '.')}`)),
      stateOf(p), el('span', {}, `${when(p.updatedAt)} `, el('small', {}, whoIs(p.updatedBy))),
    ]), 'Хуудас алга. Эхний хуудас нь сайтын нүүр болно.')),
  );
}

const slugFrom = (t) => {
  const letters = { а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'yo', ж: 'j', з: 'z', и: 'i', й: 'i', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', ө: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ү: 'u', ф: 'f', х: 'kh', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sh', ъ: '', ы: 'y', ь: 'i', э: 'e', ю: 'yu', я: 'ya' };
  return [...t.toLowerCase()].map((c) => letters[c] ?? c).join('').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80).replace(/-+$/, '');
};

async function showPage(id, kind = 'page', keep = null) {
  [{ shared }, { kinds }] = await Promise.all([api('/v1/shared'), api('/v1/kinds'), pages.length ? null : loadPages(), loadFiles()]);
  const page = keep || (id ? await api(`/v1/pages/${id}`) : { kind, slug: '', parent: null, version: 0, state: 'draft', content: { title: {}, parts: [], ...(kind === 'news' && { date: new Date().toLocaleDateString('sv') }) }, faults: [] });
  const c = page.content;
  c.parts ||= [];
  if (!site.languages.includes(lang)) lang = site.languages[0];
  if (!keep) changed = false;
  const again = () => showPage(id, kind, page);
  const slug = input(page.slug, { required: true, pattern: '[a-z0-9]+(-[a-z0-9]+)*', maxlength: 100, oninput: () => { page.slug = slug.value; slug.dataset.own = '1'; touch(); } });
  const under = (p) => { for (let at = p; at; at = pages.find((x) => x.id === at.parent)) if (at.id === id) return true; return false; };
  const parent = el('select', { onchange: () => { page.parent = parent.value || null; touch(); } }, pageOptions(page.parent, 'Дээд түвшинд', (p) => !under(p)));
  const place = input(String(page.place || 0), { type: 'number', oninput: () => { page.place = Number(place.value); touch(); } });
  const date = el('input', { type: 'date', value: c.date || '', onchange: () => { c.date = date.value; touch(); } });
  const hidden = el('input', { type: 'checkbox', checked: c.hidden, onchange: () => { c.hidden = hidden.checked; touch(); } });
  const title = words(c, 'title', 'Гарчиг', { required: true });
  title.querySelector('input').addEventListener('input', () => { if (!id && !slug.dataset.own && lang === site.languages[0]) page.slug = slug.value = slugFrom(c.title[lang]); });

  const save = async () => {
    const body = { version: page.version, parent: page.parent, kind: page.kind, slug: page.slug, place: page.place || 0, content: c };
    const saved = id ? await send('PUT', `/v1/pages/${id}`, body) : await send('POST', `/v1/sites/${site.key}/pages`, body);
    changed = false;
    await loadPages();
    return saved;
  };
  // What is done with a page is done with what is on the screen.
  const act = (path, body, said) => async () => {
    const at = changed || !id ? await save() : page;
    try {
      const after = await send('POST', `/v1/pages/${at.id}/${path}`, body?.(at) || {});
      await loadPages();
      await showPage(at.id, kind, after);
      say(said);
    } catch (e) {
      if (e.code === 'FAULTS') await showPage(at.id, kind, await api(`/v1/pages/${at.id}`));
      throw e;
    }
  };
  const back = button('Бүх хуудас', async () => {
    if (changed && !back.dataset.sure) {
      back.dataset.sure = '1';
      back.textContent = 'Хадгалахгүй гарах уу?';
      return;
    }
    await showPages();
  });
  const later = () => {
    const at = el('input', { type: 'datetime-local', required: true });
    dialog('Хэзээ нийтлэх', [field('Өдөр, цаг', at)], 'Товлох', act('publish', (p) => ({ version: p.version, on: new Date(at.value).toISOString() }), 'Товлолоо.'));
  };
  const why = area('', { required: true });
  const look = async () => {
    const at = changed || !id ? await save() : page;
    const { link } = await send('POST', `/v1/pages/${at.id}/preview`, {});
    if (at !== page) await showPage(at.id, kind, at);
    say('');
    $('status').replaceChildren(el('a', { href: link, target: '_blank', rel: 'noopener' }, 'Урьдчилж харах хуудсыг нээх'), ' Холбоос нэг цаг ажиллана. Нэвтрээгүй хүн ч нээнэ.');
  };
  const edits = can('editor');
  view(
    el('div', { class: 'row' }, back, el('span', {}, id && stateOf(page))),
    el('h2', {}, id ? inFirst(c.title) || page.slug : page.kind === 'news' ? 'Шинэ мэдээ' : 'Шинэ хуудас'),
    page.comment && el('p', { class: 'returned' }, el('strong', {}, 'Буцаасан: '), page.comment),
    page.faults?.length > 0 && el('div', { class: 'faults' }, el('p', {}, el('strong', {}, `Нийтлэхээс өмнө засах: ${page.faults.length}`)), el('ul', {}, page.faults.map((f) => el('li', {}, faultText[f.code]?.(f.what) || f.code)))),
    site.languages.length > 1 && el('div', { class: 'tongues', role: 'group', 'aria-label': 'Аль хэл дээр бичих' }, site.languages.map((l) => el('button', { type: 'button', class: 'quiet', 'aria-pressed': String(l === lang), onclick: guard(async () => { lang = l; await again(); }) }, tongue(l), !c.title?.[l] && el('small', {}, ' бичээгүй')))),
    el('form', { class: 'editor', onsubmit: guard(async () => { const saved = await save(); await showPage(saved.id, kind, saved); say('Ноорог хадгаллаа.'); }) },
      el('fieldset', { class: 'plain', disabled: !edits },
        title,
        words(c, 'about', 'Товч агуулга', { long: 2, hint: 'Хайлтын систем болон жагсаалтад харагдана.' }),
        page.kind === 'news' && field('Мэдээний огноо', date),
        fileBox(c, 'image', page.kind === 'news' ? 'Жагсаалтад харагдах зураг' : 'Хуваалцахад харагдах зураг', undefined, 'image/'),
        partList(c.parts, undefined, page.faults),
        el('details', {}, el('summary', {}, 'Хаяг ба байрлал'), el('div', { class: 'part' }, field('Хаяг', slug, 'Жижиг латин үсэг, тоо, зураас. Хаяг солигдвол хуучин холбоос хэвээр ажиллана.'), field('Аль хуудсан дотор', parent), field('Дараалал', place, 'Бага тоотой нь түрүүнд байна.'), el('label', { class: 'tick' }, hidden, 'Хайлтад гаргахгүй')))),
      edits && el('div', { class: 'row dock' },
        el('button', { type: 'submit' }, 'Ноорог хадгалах'), button('Урьдчилж харах', look),
        !can('publisher') && page.state !== 'review' && button('Хянуулахаар илгээх', act('submit', null, 'Илгээлээ. Нийтлэгч хянана.')),
        can('publisher') && button('Нийтлэх', act('publish', (p) => ({ version: p.version }), 'Нийтэллээ.')), can('publisher') && button('Товлох', later)),
    ),
    id && can('publisher') && page.state === 'review' && el('form', { onsubmit: guard(act('return', () => ({ comment: why.value }), 'Буцаалаа.')) }, el('h3', {}, 'Буцаах'), field('Юуг засах', why), el('button', { type: 'submit', class: 'quiet' }, 'Засуулахаар буцаах')),
    id && el('details', { ontoggle: guard(async (e) => { if (e.target.open) await history(id, e.target.lastChild, kind); }) }, el('summary', {}, 'Түүх'), el('div')),
    id && edits && el('details', {}, el('summary', {}, 'Бусад үйлдэл'), el('div', { class: 'acts' },
      button('Хувилах', () => copy(page)),
      page.live && can('publisher') && twice('Сайтаас авах', act('unpublish', null, 'Сайтаас авлаа. Ноорог нь үлдсэн.')),
      twice('Устгах', async () => { await api(`/v1/pages/${id}`, { method: 'DELETE' }); await showPages(); say('Устгалаа.'); }))),
  );
}

async function history(id, box, kind) {
  const acts = { make: 'Үүсгэсэн', save: 'Хадгалсан', publish: 'Нийтэлсэн', restore: 'Сэргээсэн', copy: 'Хувилсан', import: 'Оруулсан' };
  const { versions } = await api(`/v1/pages/${id}/versions`);
  box.replaceChildren(table('Хувилбарууд', ['Хэзээ', 'Юу', 'Хэн', ''], versions.map((v, i) => [when(v.at), acts[v.action] || v.action, whoIs(v.by), i > 0 && can('editor') && twice('Энэ хувилбарыг ноорог болгох', async () => { const p = await send('POST', `/v1/pages/${id}/restore`, { version: v.version }); await showPage(id, kind, p); say('Ноорог болголоо. Сайтад хараахан гараагүй.'); })]), ''));
}

function copy(page) {
  const where = el('select', {}, me.sites.filter((s) => rank[s.role] >= rank.editor).map((s) => el('option', { value: s.key, selected: s.key === site.key }, s.name.mn || Object.values(s.name)[0])));
  const slug = input(`${page.slug}-2`, { required: true, pattern: '[a-z0-9]+(-[a-z0-9]+)*' });
  dialog('Хуудсыг хувилах', [el('p', { class: 'hint' }, 'Доторх хуудаснууд нь хамт хувилагдаж, бүгд ноорог болно.'), field('Аль сайтад', where), field('Шинэ хаяг', slug)], 'Хувилах', async () => {
    const made = await send('POST', `/v1/pages/${page.id}/copy`, { site: where.value, parent: where.value === site.key ? page.parent : null, slug: slug.value });
    if (where.value === site.key) { await loadPages(); await showPage(made.id, page.kind, made); }
    say('Хувиллаа.');
  });
}

// ---- Files, shared content and forms ----

async function showFiles(q = '') {
  const files = await loadFiles(q);
  const add = el('input', { type: 'file', multiple: true, onchange: guard(async () => { if (!add.files.length) return; await upload(add.files); await showFiles(); say('Нэмлээ.'); }) });
  const find = input(q, { type: 'search' });
  lang = site.languages[0];
  view(el('h2', {}, 'Файл'), can('editor') && field('Файл нэмэх', add, 'Нэг файл 20 MB хүртэл. Файлын хаягийг мэдсэн хүн нийтлээгүй байхад ч нээж чадна.'),
    el('form', { class: 'bar', onsubmit: guard(() => showFiles(find.value)) }, field('Нэрээр хайх', find), el('button', { type: 'submit', class: 'quiet' }, 'Хайх')),
    files.length ? el('div', { class: 'library' }, files.map((f) => el('div', { class: 'file' }, thumb(f), el('a', { href: fileAt(f), target: '_blank', rel: 'noopener' }, f.name), el('small', {}, `${sizeOf(f.size)}${f.width ? `, ${f.width}×${f.height}` : ''}`),
      can('editor') && el('div', { class: 'acts' }, f.width > 0 && button('Тайлбар', () => { const alt = { alt: { ...f.alt } }; dialog('Зурагт юу байна', site.languages.map((l) => { lang = l; const w = words(alt, 'alt', tongue(l)); lang = site.languages[0]; return w; }), 'Хадгалах', async () => { await send('PUT', `/v1/files/${f.id}`, alt); await showFiles(q); }); }), twice('Устгах', async () => { await api(`/v1/files/${f.id}`, { method: 'DELETE' }); await showFiles(q); }))))) : el('p', { class: 'hint' }, 'Файл алга.'));
}

async function showShared() {
  [{ shared }, { kinds }] = await Promise.all([api('/v1/shared'), api('/v1/kinds'), loadPages(), loadFiles()]);
  view(el('div', { class: 'row' }, el('h2', {}, 'Дундын агуулга'), can('publisher') && button('Нэмэх', () => editShared(null), '')), el('p', { class: 'hint' }, 'Олон хуудас, олон сайт хэрэглэх хэсэг. Нэг засахад бүгдэд нь шууд өөрчлөгдөнө.'),
    table('Дундын агуулга', ['Нэр', 'Төрөл', 'Сайт', 'Зассан', ''], shared.map((s) => [s.name, kindsOfPart[s.part.type], me.sites.find((x) => x.key === s.site)?.name.mn || s.site, `${when(s.updatedAt)} ${whoIs(s.updatedBy)}`, s.site === site.key && can('publisher') && el('div', { class: 'acts' }, button('Засах', () => editShared(s)), twice('Устгах', async () => { await api(`/v1/sites/${site.key}/shared/${s.key}`, { method: 'DELETE' }); await showShared(); }))]), 'Дундын агуулга алга.'));
}

function editShared(s) {
  const of = s || { key: '', name: '', part: fresh('text') };
  if (!site.languages.includes(lang)) lang = site.languages[0];
  const name = input(of.name, { required: true, oninput: () => (of.name = name.value) });
  const type = el('select', { onchange: () => { of.part = fresh(type.value); editShared(of); } }, ['text', 'banner', 'image', 'table', 'cards', 'files', 'accordion'].map((t) => el('option', { value: t, selected: t === of.part.type }, kindsOfPart[t])));
  view(button('Бүх дундын агуулга', showShared), el('h2', {}, of.name || 'Шинэ дундын агуулга'),
    el('div', { class: 'tongues', role: 'group', 'aria-label': 'Аль хэл дээр бичих' }, site.languages.map((l) => el('button', { type: 'button', class: 'quiet', 'aria-pressed': String(l === lang), onclick: () => { lang = l; editShared(of); } }, tongue(l)))),
    el('form', { class: 'editor', onsubmit: guard(async () => { of.key ||= slugFrom(of.name).slice(0, 40).replace(/^[^a-z]+/, '') || `s${Date.now().toString(36)}`; await send('PUT', `/v1/sites/${site.key}/shared/${of.key}`, { name: of.name, part: of.part }); changed = false; await showShared(); say('Хадгаллаа. Бүх хуудсанд шинэчлэгдсэн.'); }) },
      field('Нэр', name, 'Зөвхөн редакторт харагдана.'), !of.key && field('Төрөл', type), partBox(of.part, partFields[of.part.type]), el('button', { type: 'submit' }, 'Хадгалж, бүх хуудсанд шинэчлэх')));
}

async function showAnswers() {
  await loadPages();
  const { answers } = await api(`/v1/sites/${site.key}/answers`);
  view(el('h2', {}, 'Ирсэн маягт'), el('p', { class: 'hint' }, `${site.keepAnswers} хоногийн дараа устгана. Хэн уншсан нь бүртгэгдэнэ.`),
    answers.length ? answers.map((a) => el('section', { class: 'answer' }, el('h3', {}, inFirst(pages.find((p) => p.id === a.page)?.content.title) || 'Устсан хуудас', ' ', el('small', {}, when(a.at))), el('dl', {}, a.answers.map((x) => el('div', {}, el('dt', {}, x.label), el('dd', {}, x.value === 'yes' ? 'Тийм' : x.value || '—')))))) : el('p', { class: 'hint' }, 'Ирсэн маягт алга.'));
}

// ---- The site itself ----

function menuBox(items, deep = false) {
  return listOf(items, (e) => {
    const holder = { to: e.page ? `page:${e.page}` : e.to || '' };
    const link = linkTo(holder, 'to', 'Хаашаа');
    const keep = () => { const id = holder.to?.match(/^page:(.*)$/)?.[1]; e.page = id || ''; e.to = id ? '' : holder.to || ''; };
    link.addEventListener('change', keep);
    link.addEventListener('input', keep);
    link.addEventListener('click', keep);
    e.children ||= [];
    return el('div', { class: 'part' }, link, words(e, 'label', 'Нэр', { hint: 'Хоосон бол хуудасны гарчиг.' }), !deep && el('details', { open: e.children.length > 0 }, el('summary', {}, 'Доторх цэс'), menuBox(e.children, true)));
  }, { name: (_, i) => String(i + 1), add: (put) => button('Нэмэх', () => put({ label: {}, children: [] })) });
}

async function showSettings(keep) {
  await Promise.all([loadPages(), loadFiles()]);
  const s = keep || (await api(`/v1/sites/${site.key}`));
  s.menu ||= [];
  s.footerMenu ||= [];
  if (!site.languages.includes(lang)) lang = site.languages[0];
  const bind = (key, i, get = (x) => x.value.trim()) => { i.addEventListener('input', () => (s[key] = get(i))); return i; };
  const home = el('select', { onchange: () => (s.home = home.value) }, pageOptions(s.home, 'Эхний хуудас'));
  const color = bind('color', el('input', { type: 'color', value: s.color }));
  const tongues = input(s.languages.join(', '), { required: true });
  const hidden = bind('hidden', el('input', { type: 'checkbox', checked: s.hidden }), (i) => i.checked);
  const open = bind('open', el('input', { type: 'checkbox', checked: s.open }), (i) => i.checked);
  view(el('h2', {}, 'Сайтын тохиргоо'),
    s.languages.length > 1 && el('div', { class: 'tongues', role: 'group', 'aria-label': 'Аль хэл дээр бичих' }, s.languages.map((l) => el('button', { type: 'button', class: 'quiet', 'aria-pressed': String(l === lang), onclick: guard(() => { lang = l; return showSettings(s); }) }, tongue(l)))),
    el('form', { class: 'editor', onsubmit: guard(async () => { s.languages = tongues.value.split(/[\s,]+/).filter(Boolean); Object.assign(site, await send('PUT', `/v1/sites/${site.key}`, s)); changed = false; await showSettings(); say('Хадгаллаа.'); }) },
      words(s, 'name', 'Сайтын нэр', { required: true }), fileBox(s, 'logo', 'Лого', undefined, 'image/'), field('Өнгө', color, 'Дээр нь цагаан бичиг уншигдах бараан өнгө.'), field('Нүүр хуудас', home), field('Хэл', tongues, 'Кодоор: mn, en, kk. Эхнийх нь үндсэн хэл.'),
      el('h3', {}, 'Цэс'), menuBox(s.menu), el('h3', {}, 'Хөл хэсэг'), words(s, 'footer', 'Бичвэр', { long: 4 }), menuBox(s.footerMenu, true),
      el('h3', {}, 'Бусад'), field('Өөрийн домэйн', bind('address', input(s.address, { type: 'url', placeholder: 'https://' })), 'Домэйныг эхлээд энэ блок руу чиглүүлсэн байх ёстой.'), field('Маягтын хариуг хэдэн хоног хадгалах', bind('keepAnswers', input(String(s.keepAnswers), { type: 'number', min: 1, max: 3650 }), (i) => Number(i.value))),
      el('label', { class: 'tick' }, open, 'Сайт нээлттэй'), el('label', { class: 'tick' }, hidden, 'Хайлтын системээс нуух'), el('button', { type: 'submit' }, 'Хадгалах')),
    el('h3', {}, 'Гаргах, оруулах'), el('div', { class: 'acts' }, button('Сайтыг бүхэлд нь татах', async () => {
      const url = URL.createObjectURL(await api(`/v1/sites/${site.key}/export`, { file: true }));
      el('a', { href: url, download: `${site.key}.zip` }).click();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    }), !pages.length && button('Zip-ээс оруулах', () => { const f = el('input', { type: 'file', accept: '.zip', required: true }); dialog('Сайт оруулах', [field('Энэ блокоос татсан zip', f)], 'Оруулах', async () => { await api(`/v1/sites/${site.key}/import`, { method: 'POST', body: f.files[0], kind: 'application/zip' }); await showPages(); say('Орууллаа. Бүх хуудас ноорог байна.'); }); })));
}

async function showStaff() {
  await loadPages();
  const { staff } = await api(`/v1/sites/${site.key}/staff`);
  const roles = { reader: 'Уншигч: ноорог харна', editor: 'Редактор: бичиж, хянуулахаар илгээнэ', publisher: 'Нийтлэгч: хянаж, нийтэлнэ', manager: 'Удирдагч: тохиргоо, хүмүүс, маягт' };
  view(el('h2', {}, 'Хүмүүс'), el('p', { class: 'hint' }, 'Nexus-ийн гишүүнийг имэйлээр нь нэмнэ. Нэвтрэлт, хоёр шаттай баталгаажуулалт нь Nexus-ийнх.'),
    el('form', { class: 'editor', onsubmit: guard(async () => { await send('PUT', `/v1/sites/${site.key}/staff`, { staff }); changed = false; await showStaff(); say('Хадгаллаа.'); }) }, listOf(staff, (x) => {
      const person = input(x.person, { type: 'email', required: true, oninput: () => (x.person = person.value) });
      const section = el('select', { onchange: () => (x.section = section.value || null) }, pageOptions(x.section, 'Бүх сайт'));
      const role = el('select', { onchange: () => (x.role = role.value) }, Object.entries(roles).map(([k, t]) => el('option', { value: k, selected: k === x.role }, t)));
      return el('div', { class: 'part' }, field('Имэйл', person), field('Эрх', role), field('Аль хэсэгт', section, 'Удирдагч бүх сайтад байна.'));
    }, { name: (x) => x.person || 'Шинэ хүн', add: (put) => button('Хүн нэмэх', () => put({ person: '', role: 'editor', section: null })) }), el('button', { type: 'submit' }, 'Хадгалах')));
}

// ---- For the administrators ----

async function showBlock(made) {
  site = null;
  $('top').hidden = true;
  const [{ keys }, { entries }, all] = await Promise.all([api('/admin/keys'), api('/admin/audit'), api('/v1/kinds')]);
  const name = input('', { required: true, maxlength: 200 });
  const own = area(JSON.stringify(all.kinds[0] || { key: 'person', name: 'Хүн', fields: [{ name: 'name', label: 'Нэр', type: 'text' }], template: '<p>{{.name}}</p>' }, null, 2), { rows: 10, maxlength: 60000, spellcheck: 'false' });
  view(button('Бүх сайт', pickSite), el('h2', {}, 'Блокийн удирдлага'),
    made && el('p', { class: 'key', role: 'alert' }, `Түлхүүрийг одоо хуулж авна уу, дахин харагдахгүй: ${made}`),
    table('Түлхүүр', ['Систем', 'Төлөв', ''], keys.map((k) => [k.name, k.revoked_at ? `Хүчингүй болсон ${when(k.revoked_at)}` : `Гаргасан ${when(k.created_at)}`, !k.revoked_at && twice('Хүчингүй болгох', async () => { await api(`/admin/keys/${encodeURIComponent(k.id)}`, { method: 'DELETE' }); await showBlock(); })]), 'Түлхүүр алга.'),
    el('form', { onsubmit: guard(async () => showBlock((await send('POST', '/admin/keys', { name: name.value, permissions: ['cms.manage'] })).key)) }, el('h3', {}, 'Шинэ түлхүүр'), el('p', { class: 'hint' }, 'Түлхүүртэй систем бүх сайтыг өөрчилж чадна.'), field('Системийн нэр', name), el('button', { type: 'submit' }, 'Түлхүүр гаргах')),
    el('h3', {}, 'Тусгай агуулгын төрөл'), table('Төрлүүд', ['Нэр', 'Талбар', ''], all.kinds.map((k) => [k.name, k.fields.map((f) => f.label).join(', '), button('Засах', () => { own.value = JSON.stringify(k, null, 2); own.focus(); })]), 'Нэмсэн төрөл алга.'),
    el('form', { class: 'editor', onsubmit: guard(async () => { let k; try { k = JSON.parse(own.value); } catch { return say('JSON буруу байна.', true); } await send('PUT', `/v1/kinds/${k.key}`, k); await showBlock(); say('Хадгаллаа.'); }) }, field('Төрөл, JSON-оор', own, 'template нь Go-гийн html/template. Талбарт бичсэн нь код болохгүй.'), el('button', { type: 'submit' }, 'Хадгалах')),
    el('h3', {}, 'Аудит'), table('Аудит', ['Хэзээ', 'Үйлдэл', 'Юунд', 'Хэн'], entries.map((e) => [when(e.at), e.action, e.target, e.actor]), 'Бичлэг алга.'));
}

const parts = [['Хуудас', () => showPages(), 'reader'], ['Файл', () => showFiles(), 'reader'], ['Дундын агуулга', () => showShared(), 'reader'], ['Маягт', () => showAnswers(), 'manager'], ['Тохиргоо', () => showSettings(), 'manager'], ['Хүмүүс', () => showStaff(), 'manager']];

async function openSite(key) {
  const mine = me.sites.find((s) => s.key === key);
  site = { ...(await api(`/v1/sites/${key}`)), key, role: mine.role };
  pages = [];
  seen.clear();
  lang = site.languages[0];
  const shown = parts.filter(([, , role]) => can(role));
  const buttons = shown.map(([name, fn]) => {
    const b = el('button', { type: 'button', class: 'link', onclick: guard(async () => {
      if (changed && !b.dataset.sure) { b.dataset.sure = '1'; return say('Хадгалаагүй өөрчлөлт байна. Гарах бол дахин дарна уу.', true); }
      delete b.dataset.sure;
      changed = false;
      buttons.forEach((x) => (x === b ? x.setAttribute('aria-current', 'page') : x.removeAttribute('aria-current')));
      say('');
      await fn();
    }) }, name);
    return b;
  });
  $('top').replaceChildren(...(me.sites.length > 1 || me.admin ? [button('Бүх сайт', pickSite, 'link')] : []), ...buttons);
  $('top').hidden = false;
  document.querySelector('h1').textContent = inFirst(site.name);
  buttons[0].click();
}

async function pickSite() {
  me = await api('/v1/me');
  if (me.sites.length === 1 && !me.admin) return openSite(me.sites[0].key);
  site = null;
  changed = false;
  $('top').hidden = true;
  document.querySelector('h1').textContent = 'Вэб сайт';
  say('');
  const nameOf = (s) => s.name[s.languages[0]] || s.key;
  const add = () => {
    const key = input('', { required: true, pattern: '[a-z][a-z0-9-]{1,40}' });
    const name = input('', { required: true });
    dialog('Шинэ сайт', [field('Нэр', name), field('Түлхүүр', key, 'Хаягт орно: жижиг латин үсэг, тоо, зураас.')], 'Үүсгэх', async () => {
      if (me.sites.some((s) => s.key === key.value)) return say('Ийм түлхүүртэй сайт байна.', true);
      await send('PUT', `/v1/sites/${key.value}`, { name: { mn: name.value }, languages: ['mn', 'en'], open: true });
      me = await api('/v1/me');
      await openSite(key.value);
    });
  };
  view(el('div', { class: 'row' }, el('h2', {}, 'Сайтууд'), me.admin && button('Сайт нэмэх', add, ''), me.admin && button('Блокийн удирдлага', () => showBlock())),
    table('Сайтууд', ['Нэр', 'Хэл', ''], me.sites.map((s) => [button(nameOf(s), () => openSite(s.key), 'link'), s.languages.map(tongue).join(', '), el('a', { href: `${me.address}/s/${s.key}`, target: '_blank', rel: 'noopener' }, 'Сайтыг нээх')]), me.admin ? 'Сайт алга.' : 'Танд нээсэн сайт алга. Сайтын удирдагчаас эрх хүснэ үү.'));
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
    me = await api('/v1/me');
    await pickSite();
  })();
}
start();
