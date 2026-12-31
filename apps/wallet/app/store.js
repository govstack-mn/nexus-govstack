// What the wallet has is only in this browser: private keys that no script can
// read out, and credentials that are encrypted with such a key.
const text = new TextEncoder();
const EC = { name: 'ECDSA', namedCurve: 'P-256' };
const SIGN = { name: 'ECDSA', hash: 'SHA-256' };

export const b64 = (bytes) => btoa(Array.from(new Uint8Array(bytes), (b) => String.fromCharCode(b)).join('')).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
export const bytes = (s) => Uint8Array.from(atob(s.replaceAll('-', '+').replaceAll('_', '/')), (c) => c.charCodeAt(0));
const parse = (s) => JSON.parse(new TextDecoder().decode(bytes(s)));
const digest = async (s) => b64(await crypto.subtle.digest('SHA-256', text.encode(s)));

let opened;
function database() {
  opened ||= new Promise((ok, fail) => {
    const r = indexedDB.open('wallet', 1);
    r.onupgradeneeded = () => ['keys', 'sealed'].forEach((name) => r.result.createObjectStore(name));
    r.onsuccess = () => ok(r.result);
    r.onerror = () => fail(r.error);
  });
  return opened;
}
async function run(store, mode, act) {
  const t = (await database()).transaction(store, mode);
  const r = act(t.objectStore(store));
  return new Promise((ok, fail) => {
    t.oncomplete = () => ok(r?.result);
    t.onerror = t.onabort = () => fail(t.error);
  });
}
const get = (store, id) => run(store, 'readonly', (s) => s.get(id));
const put = (store, id, value) => run(store, 'readwrite', (s) => s.put(value, id));
const remove = (store, id) => run(store, 'readwrite', (s) => s.delete(id));

async function sealing() {
  let k = await get('keys', 'seal');
  if (!k) {
    const made = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
    // Two tabs may do this at once: the first one stays.
    await run('keys', 'readwrite', (s) => {
      const r = s.get('seal');
      r.onsuccess = () => r.result || s.put(made, 'seal');
    });
    k = await get('keys', 'seal');
  }
  return k;
}
async function seal(id, value) {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData: text.encode(id) }, await sealing(), text.encode(JSON.stringify(value)));
  await put('sealed', id, { iv, data });
}
async function unseal(id) {
  const x = await get('sealed', id);
  return x && JSON.parse(new TextDecoder().decode(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: x.iv, additionalData: text.encode(id) }, await sealing(), x.data)));
}

export async function cards() {
  const ids = await run('sealed', 'readonly', (s) => s.getAllKeys());
  const all = await Promise.all(ids.filter((i) => i.startsWith('card:')).map(unseal));
  return all.sort((a, b) => b.got.localeCompare(a.got));
}
export const keep = (card) => seal('card:' + card.id, card);
export async function forget(card) {
  await remove('sealed', 'card:' + card.id);
  for (const c of card.copies) await remove('keys', c.key);
}
export const history = async () => (await unseal('history')) || [];
export const remember = async (entry) => seal('history', [entry, ...(await history())].slice(0, 100));
export const forgetHistory = () => remove('sealed', 'history');

// ---- Tokens ----

const jwkOf = ({ kty, crv, x, y }) => ({ kty, crv, x, y });

async function sign(key, header, claims) {
  const body = `${b64(text.encode(JSON.stringify({ alg: 'ES256', ...header })))}.${b64(text.encode(JSON.stringify(claims)))}`;
  return `${body}.${b64(await crypto.subtle.sign(SIGN, key, text.encode(body)))}`;
}

// read is what a token of the block says, once its signature is checked.
export async function read(token, jwks, kind) {
  const [h, p, s] = token.trim().split('.');
  const header = parse(h);
  const jwk = jwks.keys.find((k) => k.kid === header.kid);
  if (header.alg !== 'ES256' || header.typ !== kind || !jwk) throw new Error('not a token of ' + kind);
  const key = await crypto.subtle.importKey('jwk', jwkOf(jwk), EC, false, ['verify']);
  if (!(await crypto.subtle.verify(SIGN, key, bytes(s), text.encode(`${h}.${p}`)))) throw new Error('the signature is wrong');
  const claims = parse(p);
  if (claims.exp && claims.exp * 1000 < Date.now()) throw new Error('the token is over');
  return claims;
}

// newKeys are for the copies of one credential, each with a proof that this
// wallet has it.
export async function newKeys(n, issuer, nonce) {
  const made = await Promise.all(Array.from({ length: n }, () => crypto.subtle.generateKey(EC, false, ['sign', 'verify'])));
  return Promise.all(
    made.map(async (pair) => {
      const jwk = jwkOf(await crypto.subtle.exportKey('jwk', pair.publicKey));
      const proof = await sign(pair.privateKey, { typ: 'openid4vci-proof+jwt', jwk }, { aud: issuer, iat: Math.floor(Date.now() / 1000), nonce });
      return { id: 'key:' + crypto.randomUUID(), pair, jwk, proof };
    }),
  );
}

// take checks a credential before it is kept: signed by the issuer, of the kind
// that was offered, bound to our key, and each claim in the signed part.
export async function take(raw, key, { jwks, issuer, vct }) {
  const [token, ...shown] = raw.split('~').slice(0, -1);
  const c = await read(token, jwks, 'dc+sd-jwt');
  if (c.iss !== issuer || c.vct !== vct || c._sd_alg !== 'sha-256' || !c.exp || c.cnf?.jwk?.x !== key.jwk.x || c.cnf.jwk.y !== key.jwk.y) throw new Error('not the credential that was offered');
  const claims = {};
  for (const d of shown) {
    const [, name, value] = parse(d);
    if (!c._sd.includes(await digest(d)) || name in claims) throw new Error('a claim is not signed');
    claims[name] = value;
  }
  await put('keys', key.id, key.pair.privateKey);
  return { claims, until: c.exp, copy: { raw, key: key.id, status: c.status.status_list, usedBy: '' } };
}

// present shows only the claims that names has.
export async function present(copy, names, audience, nonce) {
  const [token, ...shown] = copy.raw.split('~').slice(0, -1);
  const out = [token, ...shown.filter((d) => names.includes(parse(d)[1])), ''].join('~');
  const key = await get('keys', copy.key);
  return out + (await sign(key, { typ: 'kb+jwt' }, { aud: audience, nonce, iat: Math.floor(Date.now() / 1000), sd_hash: await digest(out) }));
}

// revoked looks a copy up in the list that everybody gets whole.
export async function revoked(copy, jwks) {
  const res = await fetch(copy.status.uri, { cache: 'no-cache' }); // others may keep the list for five minutes
  if (!res.ok) throw new Error('no list');
  const { status_list: list } = await read(await res.text(), jwks, 'statuslist+jwt');
  const bits = new Uint8Array(await new Response(new Blob([bytes(list.lst)]).stream().pipeThrough(new DecompressionStream('deflate'))).arrayBuffer());
  return ((bits[copy.status.idx >> 3] >> (copy.status.idx & 7)) & 1) === 1;
}
