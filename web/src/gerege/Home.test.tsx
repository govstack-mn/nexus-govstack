import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { App } from '../App';
import { json, renderWith } from '../test/render';
import { dayAt, on } from './days';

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

function serve(over: Record<string, unknown> = {}) {
  const now = new Date().toISOString();
  const answers: Record<string, unknown> = {
    '/auth/sso/config': { enabled: true, places: ['assistant', 'apps'] },
    '/me': me,
    '/me/workspaces': { current: 'w', workspaces: [{ id: 'w', name: 'Жишээ газар', slug: 'w', type: 'team' }] },
    '/me/apps': [],
    '/catalog/apps': [block('payments', 'Payments', true), block('gate', 'Gate', false)],
    '/workspace/members': { members: [{ member_id: 'm', user_id: '1', name: 'Дорж', email: 'd@example.mn', role: 'owner', joined_at: '' }] },
    '/workspace/plan': { hard: true, limits: [{ metric: 'ai_calls', max: 200, used: 50 }], actions_this_month: 0 },
    '/conversations': { conversations: [{ id: 'c9', title: 'Хурлын тэмдэглэл', pinned: false, created_at: now, updated_at: now }] },
    ...over,
  };
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => Promise.resolve(json(answers[String(input).replace('/api/v1', '')] ?? {})));
}
beforeEach(() => localStorage.clear());
afterEach(() => vi.restoreAllMocks());

describe('the design Social', () => {
  it('is worn from the person’s menu, and taken off there again', async () => {
    serve();
    renderWith(<App />);
    const person = () => screen.findByRole('button', { name: 'Дорж' });
    await userEvent.click(await person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Social загвар руу' }));
    expect(await screen.findByRole('heading', { name: 'Сайн байна уу, Дорж' })).toBeInTheDocument();
    expect(document.documentElement.dataset.look).toBe('gerege');
    await userEvent.click(await person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Classic загвар руу' }));
    expect(await screen.findByRole('columnheader', { name: /Юунд хэрэглэх/ })).toBeInTheDocument();
    expect(document.documentElement.dataset.look).toBe('bold');
  });

  it('can be left where it is the platform’s own', async () => {
    serve({ '/auth/sso/config': { enabled: true, places: ['assistant', 'apps'], look: 'gerege' } });
    renderWith(<App />);
    await screen.findByRole('heading', { name: 'Сайн байна уу, Дорж' });
    await userEvent.click(screen.getByRole('button', { name: 'Дорж' }));
    await userEvent.click(screen.getByRole('menuitem', { name: 'Classic загвар руу' }));
    expect(document.documentElement.dataset.look).toBe('bold');
  });

  it('shows what the person has, and nothing that is not there', async () => {
    localStorage.setItem('nexus.look', '"gerege"');
    serve();
    renderWith(<App />);
    const main = within(await screen.findByRole('main'));
    expect(await main.findByRole('link', { name: 'Төлбөр' })).toHaveAttribute('href', 'https://payments.example.mn/');
    expect(main.queryByRole('link', { name: 'Гадаад хандалт' })).not.toBeInTheDocument();
    expect(main.getByRole('link', { name: /Блокууд.*1 \/ 2/ })).toHaveAttribute('href', '/blocks');
    expect(main.getByRole('link', { name: /AI хэрэглээ.*25%/ })).toHaveAttribute('href', '/settings/usage');
    // Among the recent ones, and on the day it was begun.
    expect(main.getAllByRole('link', { name: 'Хурлын тэмдэглэл' })).toHaveLength(2);
    await userEvent.click(main.getByRole('button', { name: 'Дараагийн өдөр' }));
    expect(main.getByText('Энэ өдөр яриа алга.')).toBeInTheDocument();
    await userEvent.click(main.getByRole('button', { name: 'Системүүд' }));
    expect(main.queryByRole('link', { name: 'Хурлын тэмдэглэл' })).not.toBeInTheDocument();
  });
});

describe('the places of Social', () => {
  it('stand in the head while the menu is folded away', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }));
    localStorage.setItem('nexus.look', '"gerege"');
    serve();
    renderWith(<App />);
    const places = () => screen.getByRole('navigation', { name: 'Хэсгүүд' });
    await userEvent.click(await screen.findByRole('button', { name: 'Цэс хураах' }));
    expect(screen.getAllByRole('navigation', { name: 'Хэсгүүд' })).toHaveLength(1);
    expect(within(screen.getByRole('banner')).getByRole('link', { name: 'Нүүр' })).toHaveAttribute('aria-current', 'page');
    expect(within(places()).queryByRole('link', { name: 'Тохиргоо' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Цэс дэлгэх' }));
    expect(within(places()).getByRole('link', { name: 'Тохиргоо' })).toBeInTheDocument();
    vi.unstubAllGlobals();
  });

  it('a question can be sent once it is written', async () => {
    localStorage.setItem('nexus.look', '"gerege"');
    serve();
    renderWith(<App />);
    const ask = await screen.findByRole('button', { name: 'Асуух' });
    expect(ask).toBeDisabled();
    await userEvent.type(screen.getByRole('textbox', { name: 'AI туслахаас юу асуух вэ?' }), 'Сайн уу');
    expect(ask).toBeEnabled();
  });
});

describe('days', () => {
  it('are those of Ulaanbaatar', () => {
    const evening = new Date('2026-12-31T17:00:00Z');
    expect(dayAt(0, evening)).toEqual({ date: '2027.01.01', number: 1, month: 1, weekday: 5 });
    expect(dayAt(-1, evening).date).toBe('2026.12.31');
    const list = [{ created_at: '2026-12-31T17:30:00Z' }, { created_at: '2026-12-31T16:05:00Z' }, { created_at: '2026-12-31T15:59:00Z' }, { created_at: '' }];
    expect(on(list, '2027.01.01').map((one) => one.time)).toEqual(['00:05', '01:30']);
  });
});
