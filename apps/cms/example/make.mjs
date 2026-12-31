// Makes an example site: node example/make.mjs https://cms.example.mn KEY [site]
// Everything on it is invented. It does nothing when the site has pages.
import { readFile } from 'node:fs/promises';

const t = (mn, en) => ({ mn, en });
const text = (mn, en, more) => ({ type: 'text', text: t(mn, en), ...more });

export async function makeExample(address, key, site = 'jishee') {
  const call = async (method, path, body, kind = 'application/json') => {
    const res = await fetch(address + path, { method, headers: { Authorization: `Bearer ${key}`, ...(kind && { 'Content-Type': kind }) }, body: kind && body ? JSON.stringify(body) : body });
    if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
    return res.status === 204 ? null : res.json();
  };
  const at = `/v1/sites/${site}`;
  const settings = {
    name: t('Жишээ яам', 'Example Ministry'),
    languages: ['mn', 'en'],
    color: '#0a43e0',
    open: true,
    footer: t('Улаанбаатар хот, Жишээ гудамж 1\nУтас: [7000 0000](tel:70000000)', '1 Example Street, Ulaanbaatar\nPhone: [7000 0000](tel:70000000)'),
  };
  if ((await call('GET', '/v1/me')).sites.some((s) => s.key === site) && (await call('GET', `${at}/pages`)).pages.length) return false;
  await call('PUT', at, settings);
  const file = async (name, body, type) => {
    const form = new FormData();
    form.append('file', new Blob([body], { type }), name);
    return (await call('POST', `${at}/files`, form, null)).id;
  };
  const steppe = await file('tal.jpg', await readFile(new URL('steppe.jpg', import.meta.url)), 'image/jpeg');
  const town = await file('khot.jpg', await readFile(new URL('town.jpg', import.meta.url)), 'image/jpeg');
  const list = await file('barimtyn-jagsaalt.csv', '\ufeffБаримт,Хэнээс авах\nИргэний үнэмлэх,Өөрөө\nӨргөдөл,Энэ сайтаас\n', 'text/csv');
  await call('PUT', `${at}/shared/lavlakh`, {
    name: 'Лавлах утас',
    part: text('**Асуух зүйл байна уу?**\n\nАжлын өдөр 09:00–18:00 цагт [7000 0000](tel:70000000) дугаарт залгана уу.', '**Do you have a question?**\n\nCall [7000 0000](tel:70000000) on working days from 09:00 to 18:00.'),
  });
  const drafts = [];
  const page = async (slug, title, about, parts, more = {}) => {
    const { parent = null, kind = 'page', place = drafts.length, ...rest } = more;
    const { id } = await call('POST', `${at}/pages`, { slug, parent, kind, place, content: { title, about, parts, ...rest } });
    drafts.push(id);
    return id;
  };
  const services = await page('uilchilgee', t('Үйлчилгээ', 'Services'), t('Иргэн, байгууллагад үзүүлэх үйлчилгээ', 'What we do for people and organisations'), [
    text('Үйлчилгээгээ сонгоно уу. Хуудас бүрт юу бүрдүүлэх, хэд хоног болох, ямар төлбөртэйг бичсэн.', 'Choose a service. Each page says what to bring, how long it takes and what it costs.'),
  ]);
  const permit = await page('zuvshuurul', t('Зөвшөөрөл авах', 'Get a permit'), t('Юу бүрдүүлэх, хэд хоног болох', 'What to bring and how long it takes'), [
    text('## Хэн авах вэ\n\nЖишээ үйл ажиллагаа эрхлэх байгууллага.\n\n## Яаж авах вэ\n\n1. Баримтаа бүрдүүлнэ.\n2. Өргөдлөө илгээнэ.\n3. Ажлын 5 өдөрт хариу авна.', '## Who needs it\n\nAn organisation that does the example activity.\n\n## How to get it\n\n1. Collect the documents.\n2. Send the application.\n3. The answer comes in 5 working days.'),
    { type: 'table', title: t('Хугацаа ба төлбөр', 'Time and fee'), rows: [[t('Төрөл', 'Kind'), t('Хугацаа', 'Time'), t('Төлбөр', 'Fee')], [t('Шинээр авах', 'New'), t('Ажлын 5 өдөр', '5 working days'), t('Үнэгүй', 'Free')], [t('Сунгах', 'Renewal'), t('Ажлын 1 өдөр', '1 working day'), t('Үнэгүй', 'Free')]] },
    { type: 'files', title: t('Татах файл', 'Downloads'), items: [{ type: 'text', title: t('Бүрдүүлэх баримтын жагсаалт', 'List of documents'), file: list }] },
    { type: 'shared', shared: 'lavlakh' },
  ], { parent: services });
  const register = await page('burtgel', t('Бүртгүүлэх', 'Register'), t('Байгууллагаа бүртгүүлэх', 'Register an organisation'), [
    { type: 'accordion', title: t('Түгээмэл асуулт', 'Common questions'), items: [text('Нэг удаа бүртгүүлнэ. Мэдээлэл өөрчлөгдвөл шинэчилнэ.', 'Once. Update it when something changes.', { title: t('Хэдэн удаа бүртгүүлэх вэ?', 'How often do I register?') }), text('Үгүй. Бүртгэл үнэгүй.', 'No. It is free.', { title: t('Төлбөртэй юу?', 'Is there a fee?') })] },
    { type: 'shared', shared: 'lavlakh' },
  ], { parent: services });
  const news = await page('medee', t('Мэдээ', 'News'), t('Яамны мэдээ, мэдээлэл', 'News of the ministry'), [{ type: 'news', count: 5 }]);
  await page('shine-sait', t('Шинэ сайт нээгдлээ', 'The new site is open'), t('Мэдээллээ эндээс олно уу.', 'Find what you need here.'), [text('Энэ бол жишээ мэдээ.', 'This is an example of news.')], { parent: news, kind: 'news', date: '2026-12-31', image: town });
  await page('kheleltsuuleg', t('Нээлттэй хэлэлцүүлэг зарлалаа', 'An open discussion is announced'), t('Саналаа 14 хоногийн дотор ирүүлнэ үү.', 'Send your comments within 14 days.'), [text('Энэ бол жишээ мэдээ. Саналаа «Холбоо барих» хуудаснаас илгээнэ үү.', 'This is an example of news. Send your comments from the Contact page.')], { parent: news, kind: 'news', date: '2026-12-28', image: steppe });
  await page('tsagiin-khuvaari', t('Баярын өдрийн цагийн хуваарь', 'Opening hours on holidays'), t('Баярын өдөр ажиллахгүй.', 'Closed on holidays.'), [text('Энэ бол жишээ мэдээ.', 'This is an example of news.')], { parent: news, kind: 'news', date: '2026-12-20' });
  const about = await page('bidnii-tukhai', t('Бидний тухай', 'About us'), t('Чиг үүрэг, бүтэц', 'What we do and who we are'), [
    { type: 'image', image: steppe, alt: t('Наран мандаж буй талд хоёр гэр. Зурмал зураг.', 'Two gers on the steppe at sunrise. A drawing.') },
    { type: 'tabs', items: [text('Жишээ салбарын бодлогыг боловсруулж, хэрэгжилтийг зохион байгуулна.', 'We make the policy of the example sector and see that it is carried out.', { title: t('Чиг үүрэг', 'Mission') }), text('- Бодлогын газар\n- Хэрэгжилтийн газар\n- Төрийн захиргааны удирдлагын газар', '- Policy department\n- Implementation department\n- Administration department', { title: t('Бүтэц', 'Structure') })] },
  ]);
  const contact = await page('kholboo-barikh', t('Холбоо барих', 'Contact'), t('Санал, хүсэлтээ илгээх', 'Send us your comments'), [
    { type: 'grid', columns: 2, items: [{ type: 'shared', shared: 'lavlakh' }, text('**Хаяг**\n\nУлаанбаатар хот, Жишээ гудамж 1', '**Address**\n\n1 Example Street, Ulaanbaatar')] },
    { type: 'form', title: t('Санал илгээх', 'Send a comment'), fields: [
      { name: 'name', type: 'text', label: t('Нэр', 'Name') }, { name: 'email', type: 'email', label: t('И-мэйл', 'E-mail'), required: true },
      { name: 'about', type: 'choice', label: t('Юуны тухай', 'What it is about'), choices: [t('Санал', 'Suggestion'), t('Гомдол', 'Complaint'), t('Асуулт', 'Question')], required: true },
      { name: 'what', type: 'long', label: t('Таны санал', 'Your comment'), required: true }] },
  ]);
  const home = await page('nuur', t('Танд юу хэрэгтэй вэ?', 'What do you need?'), t('Жишээ яамны албан ёсны бус, туршилтын сайт', 'A trial site of an invented ministry'), [
    { type: 'banner', title: t('Зөвшөөрлөө сайтаас ойлгож ав', 'All about permits in one place'), text: t('Юу бүрдүүлэх, хэд хоног болох, ямар төлбөртэйг нэг хуудсанд бичсэн.', 'What to bring, how long it takes and what it costs, on one page.'), button: t('Зөвшөөрөл авах', 'Get a permit'), to: `page:${permit}`, image: town, decorative: true },
    { type: 'cards', title: t('Түгээмэл үйлчилгээ', 'Popular services'), items: [
      { type: 'text', title: t('Зөвшөөрөл авах', 'Get a permit'), text: t('Ажлын 5 өдөр', '5 working days'), to: `page:${permit}` },
      { type: 'text', title: t('Бүртгүүлэх', 'Register'), text: t('Үнэгүй', 'Free'), to: `page:${register}` },
      { type: 'text', title: t('Санал илгээх', 'Send a comment'), text: t('Хуудсан дээрх маягтаар', 'With a form'), to: `page:${contact}` }] },
    { type: 'news', title: t('Сүүлийн мэдээ', 'Latest news'), from: news, count: 3 },
  ]);
  for (const id of drafts) await call('POST', `/v1/pages/${id}/publish`, { version: 1 });
  await call('PUT', at, { ...settings, home, menu: [{ page: services, children: [{ page: permit }, { page: register }] }, { page: news }, { page: about }, { page: contact }] });
  return true;
}

if (process.argv[1] && import.meta.url.endsWith(process.argv[1].split('/').pop()) && process.argv[3]) {
  console.log((await makeExample(process.argv[2], process.argv[3], process.argv[4])) ? 'made' : 'the site has pages already');
}
