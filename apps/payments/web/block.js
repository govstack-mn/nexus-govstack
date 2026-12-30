// The administrators' tab: the keys of the systems that call the block, and its
// audit log. The shell hands it a launch token over the app bridge
// (/app-sdk.js, docs/APPS.md), and every call carries it.
const $ = (id) => document.getElementById(id);
let token = '';

const say = (text, failed = false) => {
  $('status').textContent = text;
  $('status').classList.toggle('failed', failed);
};

const when = (iso) => {
  const d = new Date(iso);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}.${p(d.getMonth() + 1)}.${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
};

async function api(path, init = {}, again = true) {
  const res = await fetch(path, { ...init, headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' } });
  // The launch token is short-lived: ask the shell for a fresh one, once.
  if (res.status === 401 && again) {
    token = await window.NexusApp.refreshToken();
    return api(path, init, false);
  }
  if (res.status === 401) throw new Error('Дахин нэвтэрнэ үү.');
  if (res.status === 403 && path.endsWith('/decision')) throw new Error('Хүсэлт гаргасан хүн өөрөө шийдэхгүй.');
  if (res.status === 403) throw new Error('Зөвхөн энэ блокийг ажиллуулдаг байгууллагын админ нээнэ.');
  if (res.status === 409) throw new Error((await res.json()).code === 'REGISTERED' ? 'Энэ мерчант бүртгэлтэй байна.' : 'Төлөв нь өөрчлөгдсөн эсвэл данс нь алга.');
  if (res.status === 400) throw new Error(`Бичсэнээ шалгана уу: ${(await res.json()).error}`);
  if (!res.ok) throw new Error('Алдаа гарлаа, дахин оролдоно уу.');
  return res.status === 204 ? null : res.json();
}

// row is a line of a list: a title, what is under it, and maybe a button.
function row(title, under, action) {
  const li = document.createElement('li');
  const text = document.createElement('div');
  const p = document.createElement('p');
  p.textContent = title;
  const small = document.createElement('time');
  small.textContent = under;
  text.append(p, small);
  li.append(text);
  if (action) li.append(action);
  return li;
}

const guard = (fn) => async (event) => {
  event?.preventDefault();
  try {
    await fn();
  } catch (e) {
    say(e.message, true);
  }
};

async function loadKeys() {
  const { keys } = await api('/admin/keys');
  $('keys').replaceChildren(
    ...keys.map((k) => {
      let revoke = null;
      if (!k.revoked_at) {
        revoke = document.createElement('button');
        revoke.className = 'quiet danger';
        revoke.textContent = 'Хүчингүй болгох';
        revoke.setAttribute('aria-label', `Хүчингүй болгох: ${k.name}`);
        // A second press confirms: the system stops at once.
        revoke.onclick = guard(async () => {
          if (!revoke.dataset.sure) {
            revoke.dataset.sure = '1';
            revoke.textContent = 'Итгэлтэй байна уу?';
            return;
          }
          await api(`/admin/keys/${encodeURIComponent(k.id)}`, { method: 'DELETE' });
          await load();
        });
      }
      const state = k.revoked_at ? `хүчингүй болсон ${when(k.revoked_at)}` : `гаргасан ${when(k.created_at)}`;
      return row(k.name, `${k.permissions.join(', ')} · ${state}`, revoke);
    }),
  );
  const billing = keys.filter((k) => !k.revoked_at && k.permissions.includes('bills.manage'));
  $('m-client').replaceChildren(...billing.map((k) => option(k.id, k.name)));
  say(keys.length ? '' : 'Түлхүүр алга. Эхнийхээ гаргана уу.');
}

let oldest = 0;
async function loadAudit(before = 0) {
  const { entries } = await api(`/admin/audit${before ? `?before=${before}` : ''}`);
  const rows = entries.map((e) => row(`${e.action} · ${e.target}`, `${when(e.at)} · ${e.actor}`));
  if (before) $('audit').append(...rows);
  else $('audit').replaceChildren(...rows);
  if (entries.length) oldest = entries.at(-1).id;
  $('older').hidden = entries.length < 100;
}

const states = { pending: 'Хүлээгдэж байна', active: 'Идэвхтэй', refused: 'Татгалзсан', suspended: 'Түдгэлзсэн' };

const button = (text, act, danger) => {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = danger ? 'quiet danger' : 'quiet';
  b.textContent = text;
  b.onclick = act;
  return b;
};

// decision asks why under the merchant itself, and approves at the second press.
function decisions(m) {
  const box = document.createElement('div');
  box.className = 'decide';
  const send = (state, reason = '') =>
    guard(async () => {
      await api(`/v1/treasury/merchants/${m.number}/decision`, { method: 'POST', body: JSON.stringify({ state, reason }) });
      await load();
    })();
  const yes = (text) => {
    const b = button(text, () => {
      if (b.dataset.sure) return send('active');
      b.dataset.sure = '1';
      b.textContent = 'Итгэлтэй байна уу?';
    });
    return b;
  };
  const why = (text, state) =>
    button(
      text,
      () => {
        const form = document.createElement('form');
        const reason = document.createElement('input');
        reason.required = true;
        reason.maxLength = 500;
        reason.placeholder = 'Шалтгаан';
        reason.setAttribute('aria-label', 'Шалтгаан');
        const go = button(text, null, true);
        go.type = 'submit';
        form.append(reason, go);
        form.onsubmit = (event) => {
          event.preventDefault();
          send(state, reason.value);
        };
        box.replaceChildren(form);
        reason.focus();
      },
      true,
    );
  if (m.state === 'pending') box.append(yes('Батлах'), why('Татгалзах', 'refused'));
  if (m.state === 'suspended') box.append(yes('Сэргээх'));
  if (m.state === 'active') {
    const code = document.createElement('a');
    code.href = m.pageUrl;
    code.target = '_blank';
    code.rel = 'noopener';
    code.textContent = 'QR код';
    box.append(code, why('Түдгэлзүүлэх', 'suspended'));
  }
  return box;
}

async function loadMerchants() {
  const { merchants } = await api('/v1/treasury/merchants');
  $('merchants').replaceChildren(
    ...merchants.map((m) => row(`${m.name} · ${states[m.state]}`, [m.number, m.latinName, m.category, m.city, m.account, m.contact, m.reason].filter(Boolean).join(' · '), decisions(m))),
  );
  if (!merchants.length) $('merchants').append(row('Мерчант алга', 'Доорх маягтаар эхнийхээ бүртгэнэ үү.'));
}

const option = (value, text) => new Option(text, value);

async function loadLists() {
  const { categories, cities } = await api('/merchants/lists.json');
  // What the state does is at the top.
  const own = ['9399', '9222', '9311', '9211'];
  const all = [...categories.filter((c) => own.includes(c.code)).sort((a, b) => own.indexOf(a.code) - own.indexOf(b.code)), ...categories.filter((c) => !own.includes(c.code))];
  $('m-category').replaceChildren(...all.map((c) => option(c.code, `${c.code} · ${c.name}`)));
  $('m-city').replaceChildren(...cities.map((c) => option(c, c)));
}

$('merchant').onsubmit = guard(async () => {
  const value = (id) => $(id).value.trim();
  await api('/v1/treasury/merchants', {
    method: 'POST',
    body: JSON.stringify({ client: value('m-client'), register: value('m-register'), name: value('m-name'), latinName: value('m-latin'), category: value('m-category'), city: value('m-city'), contact: value('m-contact') }),
  });
  $('merchant').reset();
  $('enrol').open = false;
  await load();
});

const load = () => Promise.all([loadKeys(), loadMerchants(), loadAudit()]);

$('older').onclick = guard(() => loadAudit(oldest));
$('add').onsubmit = guard(async () => {
  const permissions = [...document.querySelectorAll('#permissions input:checked')].map((i) => i.value);
  if (!permissions.length) throw new Error('Дор хаяж нэг эрх сонгоно уу.');
  const made = await api('/admin/keys', { method: 'POST', body: JSON.stringify({ name: $('name').value, permissions }) });
  $('add').reset();
  $('new-key').textContent = `Түлхүүрийг одоо хуулж авна уу, дахин харагдахгүй: ${made.key}`;
  $('new-key').hidden = false;
  await load();
});

async function start() {
  let config;
  try {
    config = await (await fetch('/config.json')).json();
    await new Promise((ok, fail) => {
      const s = document.createElement('script');
      s.src = config.sdk;
      s.onload = ok;
      s.onerror = fail;
      document.head.append(s);
    });
    // The SDK takes its host from the address, which whoever frames this page
    // writes: only this block's own platform is believed.
    if (!window.NexusApp.inHost || window.NexusApp.hostOrigin !== config.host) throw new Error('outside');
    token = window.NexusApp.launchToken || (await window.NexusApp.refreshToken());
  } catch {
    say('Энэ блокийг Nexus дотроос нээнэ үү.', true);
    return;
  }
  window.NexusApp.ready().catch(() => {});
  for (const p of config.permissions) {
    const label = document.createElement('label');
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.value = p;
    label.append(box, ` ${p}`);
    $('permissions').append(label);
  }
  await guard(async () => {
    await Promise.all([load(), loadLists()]);
    $('signed-in').hidden = false;
  })();
}
start();
