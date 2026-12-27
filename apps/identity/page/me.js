// The person's own page: the menu, the clock, adding a passkey, which only a script can
// ask for, and a Google account.
// The menu folds away on a phone.
const menu = document.getElementById('menu');
const opener = document.getElementById('open-menu');
opener?.addEventListener('click', () => {
  opener.setAttribute('aria-expanded', menu.classList.toggle('open'));
});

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

const google = document.getElementById('add-google');
if (google) {
  const say = (text) => (document.getElementById('google-status').textContent = text);
  if (location.hash === '#google') say(google.dataset.failed);
  if (location.hash === '#google-taken') say(google.dataset.taken);
  google.addEventListener('click', async () => {
    google.disabled = true;
    try {
      const response = await fetch('/me/google', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      });
      if (!response.ok) throw response.status;
      const { goto } = await response.json();
      // The page that Google comes back to reads this (page.js).
      localStorage.setItem(
        'identity.sign-in',
        JSON.stringify({
          google: 'link',
          lang: document.documentElement.lang,
          site: location.origin + '/me/ways',
        }),
      );
      location.assign(goto);
    } catch {
      say(google.dataset.failed);
      google.disabled = false;
    }
  });
}
