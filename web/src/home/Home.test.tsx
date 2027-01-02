import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { App } from '../App';
import { json, renderWith, sse } from '../test/render';

const me = {
  id: '1',
  name: 'Дорж',
  email: 'd@example.mn',
  workspace_id: 'w',
  workspace_name: 'Жишээ газар',
  workspace_type: 'team',
  is_admin: true,
  administers: false,
};
const block = (slug: string, name: string, installed: boolean) => ({
  id: slug,
  slug,
  name,
  description: 'Тайлбар',
  icon_url: '',
  installed,
  enabled: installed,
  manifest: { block: true, external: { launch_url: `https://${slug}.example.mn/`, embed: 'new_tab' } },
});

const message = { parent_id: null, content: 'Сайн уу', tools: [], created_at: '2026-12-20T10:00:00Z' };
const said = [
  { ...message, id: 'q', role: 'user' },
  { ...message, id: 'a', role: 'assistant', parent_id: 'q', content: 'Хариу' },
];

let asked: string[];
function serve(over: Record<string, unknown> = {}) {
  asked = [];
  const answers: Record<string, unknown> = {
    '/auth/sso/config': { enabled: true, places: ['assistant', 'apps'] },
    '/me': me,
    '/me/apps': [],
    '/catalog/apps': [block('payments', 'Payments', true), block('gate', 'Gate', false)],
    '/workspace/members': { members: [{ member_id: 'm', user_id: '1', name: 'Дорж', email: 'd@example.mn', role: 'owner', joined_at: '' }] },
    '/workspace/plan': { hard: true, limits: [{ metric: 'ai_calls', max: 200, used: 50 }], actions_this_month: 0 },
    '/conversations': { conversations: [{ id: 'c9', title: 'Хурлын тэмдэглэл', pinned: false, created_at: '', updated_at: '2026-12-20T10:00:00Z' }] },
    ...over,
  };
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
    const path = String(input).replace('/api/v1', '');
    if (init?.method === 'POST' && path === '/conversations') return Promise.resolve(json({ id: 'c1', title: '', messages: [] }));
    if (init?.method === 'POST' && path.startsWith('/conversations/c1/messages')) {
      asked.push(JSON.parse(String(init.body)).text);
      return Promise.resolve(sse(['question', { question: said[0] }], ['answer', { answer: said[1] }]));
    }
    if (path === '/conversations/c1') return Promise.resolve(json({ id: 'c1', title: '', messages: asked.length ? said : [] }));
    return Promise.resolve(json(answers[path] ?? {}));
  });
}
afterEach(() => vi.restoreAllMocks());

describe('Home', () => {
  it('is the assistant, with one field that searches and asks, and what waits beside it', async () => {
    serve();
    renderWith(<App />);
    const field = await screen.findByRole('textbox', { name: 'Хайх эсвэл AI-аас асуух' });
    const action = within(screen.getByRole('complementary', { name: 'Үйлдэл' }));
    expect(await action.findByRole('link', { name: 'Блокууд: дахиад 1-г нэмж болно' })).toHaveAttribute('href', '/blocks');
    expect(action.queryByRole('link', { name: 'Үйлчилгээ нэмэх' })).toBeNull(); // it waits above
    const talks = within(screen.getByRole('navigation', { name: 'Яриа' }));
    expect(talks.getByRole('link', { name: 'Хурлын тэмдэглэл' })).toHaveAttribute('href', '/c/c9');
    expect(screen.queryByRole('navigation', { name: 'Хэсгүүд' })).toBeNull();
    await userEvent.type(field, 'tulbur');
    const found = within(await screen.findByRole('list', { name: 'Олдсон зүйл' }));
    expect(found.getByRole('link', { name: /Төлбөр/ })).toHaveAttribute('href', 'https://payments.example.mn/');
    await userEvent.keyboard('{ArrowDown}');
    expect(found.getByRole('link', { name: /Төлбөр/ })).toHaveFocus();
    await userEvent.keyboard('{ArrowUp}');
    expect(field).toHaveFocus();
    await userEvent.clear(field);
    await userEvent.type(field, 'hurl');
    await userEvent.click(await screen.findByRole('link', { name: /Хурлын тэмдэглэл.*Сүүлийн яриа/ }));
    expect(screen.queryByRole('list', { name: 'Олдсон зүйл' })).toBeNull();
  });

  it('has Action out on a wide window each time one comes home, and its ear turns it', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
    serve();
    renderWith(<App />);
    const ear = await screen.findByRole('button', { name: /^Үйлдэл/ });
    expect(ear).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(ear);
    expect(ear).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(screen.getByRole('link', { name: /^Nexus/ }));
    expect(ear).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(await screen.findByRole('link', { name: 'Хурлын тэмдэглэл' }));
    expect(screen.getByRole('button', { name: /^Үйлдэл/ })).toHaveAttribute('aria-expanded', 'false');
    vi.unstubAllGlobals();
  });

  it('has an Action of its own beside every page of the platform, out by itself while something waits that was not seen', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
    serve();
    renderWith(<App />, '/work');
    const ear = await screen.findByRole('button', { name: 'Үйлдэл: 2' });
    expect(ear).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(ear);
    expect(ear).toHaveAttribute('aria-expanded', 'false');
    // Another page has its own, and nothing of this one.
    await userEvent.click(screen.getByRole('link', { name: 'Тохиргоо' }));
    const action = within(screen.getByRole('complementary', { name: 'Үйлдэл' }));
    expect(await action.findByRole('button', { name: /^(Цайвар|Бараан) болгох$/ })).toBeInTheDocument();
    expect(action.queryByRole('link', { name: 'Үйлчилгээ нэмэх' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Үйлдэл' })).toHaveAttribute('aria-expanded', 'false');
    // Put away it stays, until something new waits.
    await userEvent.click(screen.getByRole('link', { name: 'Нүүр' }));
    expect(await screen.findByRole('button', { name: 'Үйлдэл: 2' })).toHaveAttribute('aria-expanded', 'false');
    vi.unstubAllGlobals();
  });

  it('stays out on every page for who chose so in the settings', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
    serve({ '/catalog/apps': [] });
    renderWith(<App />, '/settings/look');
    await userEvent.click(await screen.findByRole('radio', { name: 'Байнга гарах' }));
    const ear = () => screen.getByRole('button', { name: /^Үйлдэл/ });
    expect(ear()).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(ear());
    expect(ear()).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(screen.getByRole('link', { name: 'Үйлчилгээ' }));
    expect(ear()).toHaveAttribute('aria-expanded', 'true');
    expect(localStorage.getItem('nexus.action-stays')).toBe('true');
    await userEvent.click(screen.getByRole('link', { name: 'Тохиргоо' }));
    await userEvent.click(await screen.findByRole('radio', { name: 'Анхаарах зүйлтэй үед' }));
    expect(ear()).toHaveAttribute('aria-expanded', 'false');
    vi.unstubAllGlobals();
  });

  it('says that nothing waits, and stays away until it is called', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
    serve({ '/catalog/apps': [], '/me': { ...me, is_admin: false } });
    renderWith(<App />, '/work');
    const ear = await screen.findByRole('button', { name: 'Үйлдэл' });
    expect(ear).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(ear);
    expect(ear).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Анхаарах зүйл алга')).toBeVisible();
    vi.unstubAllGlobals();
  });

  it('asks the assistant what was typed, once', async () => {
    serve();
    renderWith(<App />);
    await userEvent.type(await screen.findByRole('textbox', { name: 'Хайх эсвэл AI-аас асуух' }), 'Сайн уу{Enter}');
    expect(await screen.findByText('Хариу')).toBeInTheDocument();
    expect(asked).toEqual(['Сайн уу']);
    expect(screen.getByRole('button', { name: 'Шинэ яриа' })).toBeInTheDocument();
  });

  it('has the systems of the person among their work', async () => {
    serve();
    renderWith(<App />, '/work');
    expect(await screen.findByRole('heading', { name: 'Жишээ газар' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Төлбөр' })).toHaveAttribute('href', 'https://payments.example.mn/');
    expect(screen.queryByRole('link', { name: /Гадаад хандалт/ })).not.toBeInTheDocument();
    expect(within(screen.getByRole('main')).queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('has the figures under the systems, each the way to what it counts, also from the old address of the dashboard', async () => {
    serve();
    renderWith(<App />, '/board');
    expect(await screen.findByRole('link', { name: 'Төлбөр' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: /Блокууд.*1.*Дахиад 1-г нэмж болно/ })).toHaveAttribute('href', '/blocks');
    expect(within(screen.getByRole('main')).queryByRole('link', { name: /Аппууд/ })).not.toBeInTheDocument();
    expect(await screen.findByRole('link', { name: /AI хэрэглээ.*25%/ })).toHaveAttribute('href', '/settings/usage');
  });

  it('shows all kinds of chart with made-up data only where the platform says so, and says what they are', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    Object.defineProperty(document, 'fonts', { configurable: true, value: Object.assign(new EventTarget(), { ready: Promise.resolve() }) });
    serve({ '/conversations': { conversations: [] } });
    const { unmount } = renderWith(<App />, '/work');
    await screen.findByRole('link', { name: /Блокууд/ });
    expect(screen.queryByText('Жишээ өгөгдөл')).toBeNull();
    unmount();
    serve({ '/auth/sso/config': { enabled: true, places: ['assistant', 'apps'], samples: true }, '/conversations': { conversations: [] } });
    renderWith(<App />, '/work');
    const charts = within(await screen.findByRole('region', { name: 'Үзүүлэлт' }, { timeout: 5000 }));
    expect(charts.getByText('Жишээ өгөгдөл')).toBeInTheDocument();
    expect(screen.getAllByText('Өдөр бүрийн яриа (жишээ)').length).toBeGreaterThan(0);
    for (const [tab, chart] of [
      ['Харьцуулалт', 'Хоёр долоо хоног'],
      ['Бүтэц, хувь', 'Сувгийн хувь'],
      ['Ажиллагаа', 'Ачаалалтай цаг'],
      ['Хугацаагаар', 'Жилийн явц'],
    ] as const) {
      await userEvent.click(charts.getByRole('button', { name: tab }));
      expect(charts.getAllByText(chart).length).toBeGreaterThan(0);
    }
    vi.unstubAllGlobals();
    Reflect.deleteProperty(document, 'fonts');
  });

  it('tells a person outside a team where the systems are', async () => {
    serve({ '/me': { ...me, workspace_type: 'personal' }, '/me/workspaces': { current: 'w', workspaces: [] } });
    renderWith(<App />, '/work');
    expect(await screen.findByText(/системийг багаар ашиглана/)).toBeInTheDocument();
    expect(within(screen.getByRole('main')).queryByRole('link', { name: 'Үйлчилгээ нэмэх' })).not.toBeInTheDocument();
  });
});
