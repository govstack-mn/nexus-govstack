// The block's own page: which addresses are open to the internet, and who
// changed that. The shell hands it a launch token over the app bridge
// (/app-sdk.js, docs/APPS.md).
const $ = (id) => document.getElementById(id);
let token = '';

function el(tag, attributes = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attributes)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, '');
    else if (v !== false && v != null) e.setAttribute(k, v);
  }
  e.append(...children.flat(3).filter((c) => c != null && c !== false && c !== ''));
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

const words = { 401: 'Дахин нэвтэрнэ үү.', 403: 'Зөвхөн энэ блокийг ажиллуулдаг байгууллагын админ нээнэ.', 400: 'Шалтгаанаа бичнэ үү.' };

async function api(path, init = {}, again = true) {
  const res = await fetch(path, { ...init, headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' } });
  // The launch token is short-lived: ask the shell for a fresh one, once.
  if (res.status === 401 && again) {
    token = await window.NexusApp.refreshToken();
    return api(path, init, false);
  }
  if (!res.ok) throw new Error(words[res.status] || 'Алдаа гарлаа, дахин оролдоно уу.');
  return res.status === 204 ? null : res.json();
}

const guard = (fn) => async (event) => {
  event?.preventDefault();
  const button = event?.submitter;
  if (button) button.disabled = true;
  try {
    await fn(event);
  } catch (e) {
    say(e.message, true);
  } finally {
    if (button) button.disabled = false;
  }
};

const stateOf = (open) => el('span', { class: `pill ${open ? 'good' : ''}` }, open ? 'Интернэтэд нээлттэй' : 'Зөвхөн дотоодод');

function door(d) {
  const item = el('li');
  const verb = d.open ? 'Хаах' : 'Нээх';
  const ask = el('button', { type: 'button', class: d.open ? 'quiet danger' : 'quiet', 'aria-label': `${verb}: ${d.name}`, onclick: () => edit() }, verb);
  item.append(
    el(
      'div',
      {},
      el('h2', {}, d.name),
      el('p', {}, el('a', { href: `https://${d.host}/`, target: '_blank', rel: 'noopener' }, d.host)),
      el('p', {}, stateOf(d.open)),
      d.changedAt && el('p', { class: 'hint' }, `${when(d.changedAt)}, ${d.changedBy}: ${d.note}`),
    ),
    ask,
  );
  function edit() {
    const note = el('input', { id: `why-${d.host}`, maxlength: 300, required: true });
    const form = el(
      'form',
      {
        onsubmit: guard(async () => {
          await api(`/v1/doors/${d.host}`, { method: 'PUT', body: JSON.stringify({ open: !d.open, note: note.value }) });
          await load();
          say(d.open ? `${d.name} хаагдлаа.` : `${d.name} нээгдлээ.`);
        }),
      },
      !d.open && d.risk && el('p', {}, d.risk),
      el('div', { class: 'field' }, el('label', { for: note.id }, d.open ? 'Яагаад хааж байна вэ?' : 'Яагаад нээж байна вэ?'), note),
      el(
        'div',
        { class: 'acts' },
        el('button', { type: 'submit' }, d.open ? 'Интернэтээс хаах' : 'Интернэтэд нээх'),
        el('button', { type: 'button', class: 'quiet', onclick: () => (form.remove(), (ask.hidden = false), ask.focus()) }, 'Болих'),
      ),
    );
    ask.hidden = true;
    item.append(form);
    note.focus();
  }
  return item;
}

async function load() {
  const [{ doors }, { entries }] = await Promise.all([api('/v1/doors'), api('/admin/audit')]);
  const changes = entries.filter((e) => e.action.startsWith('door.'));
  $('view').replaceChildren(
    el('ul', { class: 'doors' }, doors.map(door)),
    el('h2', {}, 'Түүх'),
    changes.length
      ? el(
          'div',
          { class: 'scroll' },
          el(
            'table',
            {},
            el(
              'thead',
              {},
              el(
                'tr',
                {},
                ['Хэзээ', 'Хаяг', 'Юу', 'Шалтгаан'].map((t) => el('th', { scope: 'col' }, t)),
              ),
            ),
            el(
              'tbody',
              {},
              changes.map((e) =>
                el(
                  'tr',
                  {},
                  [when(e.at), e.target, e.action === 'door.open' ? 'Нээсэн' : 'Хаасан', e.detail.note || ''].map((t) => el('td', {}, t)),
                ),
              ),
            ),
          ),
        )
      : el('p', { class: 'hint' }, 'Одоогоор өөрчлөлт алга.'),
  );
  say('');
}

async function start() {
  try {
    const config = await (await fetch('/config.json')).json();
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
  await guard(load)();
}
start();
