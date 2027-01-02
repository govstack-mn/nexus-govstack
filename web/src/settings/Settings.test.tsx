import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import type { Me } from '../lib/types';
import { json, renderWith } from '../test/render';
import { Profile } from './Profile';
import { Settings } from './Settings';

afterEach(() => vi.restoreAllMocks());

const me: Me = {
  id: 'u1',
  name: 'Бат Болд',
  email: 'bat@example.mn',
  workspace_id: 'w1',
  workspace_name: '',
  workspace_type: 'personal',
  is_admin: true,
  administers: false,
};

const at = (path: string) =>
  renderWith(
    <Routes>
      <Route path="/settings/:part?" element={<Settings me={me} />} />
      <Route path="/profile/:part?" element={<Profile me={me} />} />
    </Routes>,
    path,
  );

describe('Settings', () => {
  it('has a page for the design and its colours, and goes back to the platform’s', async () => {
    localStorage.clear();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ look: 'soft' }));
    at('/settings/look');
    await waitFor(() => expect(screen.getByRole('radio', { name: 'Зөөлөн' })).toBeChecked());
    await userEvent.click(screen.getByRole('radio', { name: 'Цантсан шил' }));
    await userEvent.click(screen.getByRole('radio', { name: 'Улаан, алтлаг' }));
    await userEvent.click(screen.getByRole('radio', { name: 'Бага' }));
    expect(['look', 'tint', 'amount'].map((k) => localStorage.getItem(`nexus.${k}`))).toEqual(['"glass"', '"china"', '"quiet"']);
    await userEvent.click(screen.getByRole('button', { name: 'Бүгдийг платформынх руу буцаах' }));
    expect(screen.getByRole('radio', { name: 'Зөөлөн' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Загварын өөрийн өнгө' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Бүрэн' })).toBeChecked();
  });

  const tabs = () => within(screen.getByRole('navigation', { name: 'Тохиргоо' })).getAllByRole('link');

  it('is one screen with tabs: the team’s for a team, the platform’s for its administrators', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ items: [], members: [] }));
    const one = at('/settings');
    expect(tabs().map((a) => a.textContent)).toEqual(['Харагдах байдал', 'AI туслах']);
    one.unmount();
    renderWith(
      <Routes>
        <Route
          path="/settings/:part?"
          element={<Settings me={{ ...me, workspace_type: 'team', workspace_name: 'Баг', is_admin: false, administers: true }} />}
        />
      </Routes>,
      '/settings',
    );
    expect(tabs().map((a) => a.getAttribute('href'))).toEqual(['/settings', '/settings/team', '/settings/assistant', '/admin']);
    await userEvent.click(screen.getByRole('link', { name: 'Баг' }));
    expect(screen.getByRole('heading', { name: 'Гишүүд' })).toBeInTheDocument();
  });

  it('opens the tab an older address is on, and the first for one it does not know', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () =>
      json({ hard: false, limits: [{ metric: 'ai_calls', max: 200, used: 13 }], actions_this_month: 0 }),
    );
    const usage = at('/settings/usage');
    expect(await screen.findByRole('progressbar', { name: 'AI хүсэлт энэ сард' })).toHaveAttribute('aria-valuenow', '6');
    usage.unmount();
    const connectors = at('/settings/connectors');
    expect(screen.getByRole('link', { name: 'AI туслах' })).toHaveAttribute('aria-current', 'page');
    connectors.unmount();
    at('/settings/nothing');
    expect(screen.getByRole('link', { name: 'Харагдах байдал' })).toHaveAttribute('aria-current', 'page');
  });

  it('has how one signs in on the page of the person, where older addresses lead too', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ items: [] }));
    at('/settings/security');
    expect(await screen.findByRole('heading', { level: 1, name: 'Профайл' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Хамгаалалт' })).toBeInTheDocument();
  });

  it('chooses light or dark; the language is the front page’s', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ items: [] }));
    localStorage.clear();
    at('/settings/look');
    await userEvent.click(screen.getByRole('radio', { name: 'Бараан' }));
    expect(localStorage.getItem('nexus.theme')).toBe('"dark"');
    expect(screen.queryByRole('combobox', { name: 'Хэл' })).toBeNull();
  });
});
