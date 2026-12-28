// The page on which a person pays: it shows the way to pay and waits until the
// block says that the money came.
const bill = document.querySelector('#bill');
const el = (id) => document.getElementById(id);

// A screen reader hears the status when it changes, not every time.
const say = (what) => {
  if (el('status').textContent !== bill.dataset[what]) el('status').textContent = bill.dataset[what];
};

async function call(what) {
  const response = await fetch(`/pay/${bill.dataset.id}/${what}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
  if (!response.ok) throw new Error(response.status);
  return response.json();
}

function show({ state, way }) {
  bill.dataset.state = state;
  for (const part of bill.querySelectorAll('[data-while-open]')) part.hidden = state !== 'open';
  const page = el('press') || el('scan'); // without either, people pay at a bank
  say(state === 'open' && page && !way ? 'making' : state);
  if (el('press')) el('press').disabled = !way;
  if (way?.qr && el('scan').hidden) {
    el('qr').src = `data:image/png;base64,${way.qr}`;
    el('scan').hidden = false;
  }
  if (way?.links && el('banks').hidden) {
    el('banks').lastElementChild.replaceChildren(
      ...way.links.map(({ name, url }) => {
        const item = document.createElement('li');
        const link = document.createElement('a');
        link.href = url;
        link.textContent = name;
        item.append(link);
        return item;
      }),
    );
    el('banks').hidden = false;
  }
  return state === 'open';
}

let missed = 0;
async function look() {
  let wait = 3000;
  try {
    if (!show(await call('status'))) return;
    missed = 0;
  } catch {
    if (++missed > 20) {
      say('lost');
      return;
    }
    say('broken');
    wait = Math.min(3000 * missed, 30000);
  }
  setTimeout(look, wait);
}

if (bill) {
  el('press')?.addEventListener('click', async () => {
    el('press').disabled = true;
    try {
      show(await call('simulate'));
    } catch {
      say('broken'); // the next look puts it right
    }
  });
  look();
}
