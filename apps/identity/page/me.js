// The person's own page: the menu, the clock, adding a passkey, which only a script can
// ask for, and accounts at other providers.
// It stands beside the page where there is room, and needs no button there; on a
// phone the button opens it under the head, wherever on the page the person is.
const menu = document.getElementById('menu');
const opener = document.getElementById('open-menu');
const wide = matchMedia('(min-width: 64rem)');
const showMenu = (open) => {
  menu.classList.toggle('open', open);
  opener.setAttribute('aria-expanded', open);
};
if (opener) {
  const fit = () => showMenu(wide.matches);
  fit();
  wide.addEventListener('change', fit);
  opener.addEventListener('click', () => showMenu(!menu.classList.contains('open')));
  document.addEventListener('click', (event) => {
    if (!wide.matches && menu.classList.contains('open') && !event.target.closest('#menu, .site-head')) showMenu(false);
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || wide.matches || !menu.classList.contains('open')) return;
    showMenu(false);
    opener.focus();
  });
  addEventListener('pageshow', fit); // back to a page that was left through its menu
}

// How long this sign-in lasts yet. When it is over the page says so itself.
const left = document.getElementById('left');
if (left) {
  const ends = Date.parse(left.dateTime);
  const tick = () => {
    const s = Math.round((ends - Date.now()) / 1000);
    if (s < 0) {
      clearInterval(clock);
      location.reload();
      return;
    }
    left.textContent = [s / 3600, (s / 60) % 60, s % 60].map((n) => String(Math.floor(n)).padStart(2, '0')).join(':');
  };
  const clock = setInterval(tick, 1000);
  if (ends > Date.now()) tick();
  else clearInterval(clock); // this device's own clock is wrong
}

const button = document.getElementById('add-passkey');

async function call(body) {
  const response = await fetch('/me/passkey', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw response.status;
  return response.status === 204 ? null : response.json();
}

if (button && window.PublicKeyCredential?.parseCreationOptionsFromJSON) {
  button.hidden = false;
  button.addEventListener('click', async () => {
    button.disabled = true;
    try {
      const { publicKey } = await call({});
      const credential = await navigator.credentials.create({
        publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(publicKey),
      });
      await call({ credential: credential.toJSON() });
      location.reload();
    } catch {
      document.getElementById('passkey-status').textContent = button.dataset.failed;
      button.disabled = false;
    }
  });
}

const status = document.getElementById('account-status');
if (status) {
  if (location.hash === '#account') status.textContent = status.dataset.failed;
  if (location.hash === '#account-taken') status.textContent = status.dataset.taken;
}
for (const button of document.querySelectorAll('[data-provider]')) {
  button.addEventListener('click', async () => {
    button.disabled = true;
    try {
      const response = await fetch(`/me/accounts/${button.dataset.provider}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      });
      if (!response.ok) throw response.status;
      const { goto } = await response.json();
      // The page that the provider comes back to reads this (page.js).
      localStorage.setItem('identity.sign-in', JSON.stringify({ link: true, lang: document.documentElement.lang, site: `${location.origin}/me/ways` }));
      location.assign(goto);
    } catch {
      status.textContent = status.dataset.failed;
      button.disabled = false;
    }
  });
}
