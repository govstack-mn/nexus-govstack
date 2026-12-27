// The sign-in page. e-ID Mongolia's own button and dialog (eid-login.js) find
// out who the person is; then the page asks what the service may have.
const el = (id) => document.getElementById(id);
const main = el('sign-in');
const NOTE = 'identity.sign-in';
let timer;

// What this browser remembers of the sign-in it began last. Storage may be off:
// a code or a number still works then.
function kept() {
  try {
    return JSON.parse(localStorage.getItem(NOTE));
  } catch {
    return null;
  }
}
function keep(note) {
  try {
    localStorage.setItem(NOTE, JSON.stringify(note));
  } catch {
    // As above.
  }
}

// wayBack shows the link to the site where the sign-in began.
function wayBack() {
  const site = kept()?.site;
  if (!/^https?:/.test(site ?? '')) return;
  el('back').firstElementChild.href = site;
  el('back').hidden = false;
}

let dialog;

async function call(path, body, transactionId = main.dataset.transaction) {
  const response = await fetch(`/authorize/${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Accept-Language': document.documentElement.lang },
    body: JSON.stringify({ transactionId, ...body }),
  });
  if (!response.ok) throw response.status;
  return response.status === 204 ? null : response.json();
}

// turn shows some parts of the page under another heading. The heading gets the
// focus, so that a screen reader says it and the keyboard goes on from there.
function turn(parts, heading, status = '') {
  clearTimeout(timer);
  for (const id of ['ways', 'qr', 'again', 'consent']) el(id).hidden = !parts.includes(id);
  el('language').hidden = !parts.includes('ways');
  el('back').hidden = true;
  el('status').textContent = status;
  if (el('heading').textContent === heading) return;
  el('heading').textContent = heading;
  el('heading').focus();
}

function wrong(error) {
  dialog?.close();
  if (error === 404) {
    turn([], main.dataset.hOver, main.dataset.over);
    el('back').hidden = false;
  } else turn(['ways'], main.dataset.hStart, { 403: main.dataset.refused, 429: main.dataset.many }[error] ?? main.dataset.broken);
}

function show(s) {
  if (s.status === 'done') {
    turn([], main.dataset.hDone, main.dataset.done);
    location.replace(s.goto);
  } else if (s.status === 'consent') {
    dialog?.close();
    turn(['consent'], main.dataset.hConsent);
  } else if (s.status === 'waiting') {
    // Another wallet, or a return from the application on this phone.
    if (s.qr) el('qr').src = s.qr;
    turn(el('qr').src ? ['qr', 'again'] : ['again'], el('qr').src ? main.dataset.hWallet : main.dataset.hStart, main.dataset.waiting);
    timer = setTimeout(look, 1000);
  } else {
    turn(['ways'], main.dataset.hStart, s.status === 'none' ? '' : main.dataset.broken);
  }
}

let missed = 0;
async function look() {
  try {
    const s = await call('status');
    missed = 0;
    show(s);
  } catch (error) {
    // The network may be away for a moment.
    if (typeof error === 'number' || ++missed > 5) wrong(error);
    else timer = setTimeout(look, 2000);
  }
}

async function answer(body) {
  const buttons = el('consent').querySelectorAll('button');
  for (const b of buttons) b.disabled = true;
  try {
    show(await call('consent', body));
  } catch (error) {
    for (const b of buttons) b.disabled = false;
    wrong(error);
  }
}

function signIn() {
  dialog = window.EIDLogin?.mount(el('eid'), {
    lang: document.documentElement.lang,
    label: main.dataset.button,
    startPath: '/authorize/start',
    startIdPath: '/authorize/start',
    pollPath: '/authorize/status',
    qrPath: '/authorize/qr',
    body: { transactionId: main.dataset.transaction },
    // On a phone the application comes back in a new tab, which has to find this sign-in.
    onStart: () => {
      keep({ transaction: main.dataset.transaction, lang: document.documentElement.lang, site: el('back').firstElementChild.href });
    },
    onSuccess: show,
  });
  // A passkey is this device's or another's; the browser asks which.
  if (el('passkey')) el('passkey').hidden = !window.PublicKeyCredential?.parseRequestOptionsFromJSON;
  el('passkey')?.addEventListener('click', async () => {
    try {
      const { publicKey } = await call('passkey');
      const credential = await navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey) });
      await call('passkey', { credential: credential.toJSON() });
      look();
    } catch (error) {
      wrong(typeof error === 'number' ? error : 403); // or the person closed the browser's question
    }
  });
  el('code-open')?.addEventListener('click', () => {
    const closed = el('code').toggleAttribute('hidden');
    el('code-open').setAttribute('aria-expanded', String(!closed));
    if (!closed) el('code').elements.individualId.focus();
  });
  // The provider's page comes back to comeBack, below, which needs to know of this sign-in.
  for (const button of document.querySelectorAll('[data-provider]')) {
    button.addEventListener('click', async () => {
      try {
        const { goto } = await call(`accounts/${button.dataset.provider}`);
        keep({ transaction: main.dataset.transaction, lang: document.documentElement.lang, site: el('back').firstElementChild.href });
        location.assign(goto);
      } catch (error) {
        wrong(error);
      }
    });
  }
  // An account that is used for the first time is linked to its person's e-ID.
  el('link')?.addEventListener('click', async () => {
    try {
      await call('link', { accept: true });
      el('link-ask').hidden = true;
      el('link-prove').hidden = false;
      el('heading').focus();
    } catch (error) {
      wrong(error);
    }
  });
  el('link-no')?.addEventListener('click', async () => {
    try {
      await call('link', { accept: false });
      const at = { transaction: main.dataset.transaction, ui_locales: document.documentElement.lang };
      location.replace(`/authorize/continue?${new URLSearchParams(at)}`);
    } catch (error) {
      wrong(error);
    }
  });
  el('code')?.addEventListener('submit', async (event) => {
    event.preventDefault();
    const { individualId, code } = event.target.elements;
    try {
      await call('code', { individualId: individualId.value, code: code.value });
      look();
    } catch (error) {
      code.value = '';
      wrong(error);
    }
  });
  el('wallet')?.addEventListener('click', async () => {
    try {
      show(await call('start', { wallet: true }));
    } catch (error) {
      wrong(error);
    }
  });
  el('again').addEventListener('click', () => {
    el('qr').removeAttribute('src');
    turn(['ways'], main.dataset.hStart);
  });
  el('consent').addEventListener('submit', (event) => {
    event.preventDefault();
    const claims = [...el('consent').querySelectorAll('[name=claim]:checked')].map((box) => box.value);
    answer({ accept: true, claims });
  });
  el('refuse').addEventListener('click', () => answer({ accept: false, claims: [] }));
  // The application came back to another tab, which goes on from there.
  const left = () => {
    const note = kept();
    if (!note?.moved || note.transaction !== main.dataset.transaction || dialog?.left) return;
    dialog.left = true;
    dialog.close();
    turn([], main.dataset.hMoved, main.dataset.moved);
    el('back').hidden = false;
  };
  if (!location.pathname.endsWith('/continue')) {
    addEventListener('storage', left);
    document.addEventListener('visibilitychange', left);
  }
  // somebody may be signed in already
  look().then(() => {
    if (location.hash === '#account' && !el('ways').hidden) el('status').textContent = main.dataset.account;
  });
}

// fromProvider goes on with what the person asked a provider for: a sign-in, or
// on their own page an account to link.
async function fromProvider(provider, query) {
  const answer = { state: query.get('state') ?? '', code: query.get('code') ?? '' };
  const note = kept();
  const link = note.link === true;
  let failed = '';
  try {
    if (answer.code && link) {
      const response = await fetch(`/me/accounts/${provider}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(answer),
      });
      if (!response.ok) throw response.status;
    } else if (answer.code) await call(`accounts/${provider}`, answer, note.transaction);
    else failed = '#account';
  } catch (error) {
    if (error === 404) throw error;
    failed = error === 409 ? '#account-taken' : '#account';
  }
  const ui_locales = note.lang;
  location.replace(
    (link ? `/me/ways?${new URLSearchParams({ ui_locales })}` : `/authorize/continue?${new URLSearchParams({ transaction: note.transaction, ui_locales })}`) +
      failed,
  );
}

// comeBack goes on with the sign-in that this browser began, and with no other:
// a link that somebody sent has nothing to go on with.
async function comeBack() {
  const query = new URLSearchParams(location.search);
  const session = query.get('sessionId') ?? query.get('session_id') ?? '';
  const proof = query.get('userChallengeVerifier') ?? '';
  history.replaceState(null, '', location.pathname);
  try {
    const provider = location.pathname.split('/')[2];
    if (provider !== 'eid') {
      await fromProvider(provider, query);
      return;
    }
    const note = kept();
    await call('return', { session, proof }, note.transaction);
    keep({ ...note, moved: true });
    location.replace(`/authorize/continue?${new URLSearchParams({ transaction: note.transaction, ui_locales: note.lang })}`);
  } catch {
    el('wait').hidden = true;
    el('elsewhere').hidden = false;
    wayBack();
  }
}

if (main) signIn();
else if (el('over')) wayBack();
else comeBack();
