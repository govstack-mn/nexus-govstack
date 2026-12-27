// The staff's own page, outside of the platform: they sign in where applicants
// do, and see the tasks of their groups.
import { head } from '/look/head.js';
import { signInWith } from '/portal/files/words.js';
import { $, api, button, fill, guard, h, leave, say, useDoor } from './ui.js';
import { desk, task } from './desk.js';

const show = (...what) => fill($('view'), ...what);
const signIn = () => location.assign('/desk/signin?lang=mn');
const signInButton = () => button(signInWith('Нэвтрэх'), signIn, 'main');

let me = { signedIn: false };
const words = { menu: 'Цэс', language: 'Хэл', account: 'Миний бүртгэл', search: 'Хайх' };
const top = () =>
  head($('top'), {
    words,
    name: { href: '/desk', text: 'Ажилтны дэлгэц', logo: document.documentElement.dataset.logo },
    places: me.staff ? [{ href: '/desk', text: 'Ажил', current: true }] : [],
    person: me.signedIn && {
      name: me.name || words.account,
      links: [],
      leave: guard(async () => location.assign((await api('/desk/api/signout', 'POST'))?.goto || '/desk')),
      leaveText: 'Гарах',
    },
    atEnd: !me.signedIn && me.signIn && signInButton(),
  });

const go = {
  desk: async (was) => {
    await leave();
    say('');
    return desk(show, go, was);
  },
  task: async (id) => {
    await leave();
    say('');
    return task(show, go, id);
  },
};

const sentence = { again: 'Нэвтрэлт дуусаагүй байна. Дахин нэвтэрнэ үү.', refused: 'Та нэвтрэхээ болилоо.', failed: 'Нэвтэрч чадсангүй. Дахин оролдоно уу.' };

const front = () =>
  show(
    h('h1', {}, 'Ажилтны дэлгэц'),
    h('p', {}, 'Иргэдийн өргөдлийг өөрийн нэрээр шийдвэрлэнэ. Байгууллага тань таныг ажилтнаар бүртгэсэн байх шаардлагатай.'),
    me.signIn ? signInButton() : h('p', {}, 'Нэвтрэлтийг хараахан тохируулаагүй байна.'),
  );

const stranger = () =>
  show(
    h('h1', {}, 'Та ажилтнаар бүртгэгдээгүй байна'),
    h('p', {}, 'Байгууллагынхаа админд энэ дугаарыг өгч, бүртгүүлнэ үү.'),
    h('p', { className: 'key' }, me.userName || 'Нэвтрэлтээс дугаар ирсэнгүй.'),
  );

guard(async () => {
  useDoor(() => {
    me = { signedIn: false, signIn: true };
    top();
    front();
  });
  me = await api('/desk/api/me');
  top();
  const how = sentence[new URLSearchParams(location.search).get('signin')];
  history.replaceState(null, '', '/desk');
  if (!me.signedIn) front();
  else if (!me.staff) stranger();
  else await go.desk();
  if (how && !me.signedIn) say(how, true);
})();
