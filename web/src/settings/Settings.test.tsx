import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import type { Me } from '../lib/types';
import { json, renderWith } from '../test/render';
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
    </Routes>,
    path,
  );

describe('Settings', () => {
  it('has a page for the design and its colours, and goes back to the platform’s', async () => {
    localStorage.clear();
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ look: 'soft' }));
    at('/settings/look');
    await waitFor(() => expect(screen.getByRole('radio', { name: 'Зөөлөн' })).toBeChecked());
    await userEvent.click(screen.getByRole('radio', { name: 'Шил' }));
    await userEvent.click(screen.getByRole('radio', { name: 'Улаан, алтлаг' }));
    await userEvent.click(screen.getByRole('radio', { name: 'Бага' }));
    expect(['look', 'tint', 'amount'].map((k) => localStorage.getItem(`nexus.${k}`))).toEqual(['"glass"', '"china"', '"quiet"']);
    await userEvent.click(screen.getByRole('button', { name: 'Бүгдийг платформынх руу буцаах' }));
    expect(screen.getByRole('radio', { name: 'Зөөлөн' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Загварын өөрийн өнгө' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'Бүрэн' })).toBeChecked();
  });

  it('is a card for each part in its group', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ items: [] }));
    at('/settings');
    expect(screen.getByRole('heading', { name: 'Туслах' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /^Хамгаалалт/ })).toHaveAttribute('href', '/settings/security');
    // Members is a team's part: a personal workspace does not list it.
    expect(screen.queryByRole('link', { name: /Гишүүд/ })).toBeNull();
  });

  it('shows the part in the address, with the way back', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () =>
      json({ hard: false, limits: [{ metric: 'ai_calls', max: 200, used: 13 }], actions_this_month: 0 }),
    );
    at('/settings/usage');
    expect(await screen.findByRole('progressbar', { name: 'AI хүсэлт энэ сард' })).toHaveAttribute('aria-valuenow', '6');
    expect(screen.getByRole('link', { name: 'Тохиргоо' })).toHaveAttribute('href', '/settings');
  });

  it('shows a team its members, with the person’s role beside the team', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ members: [] }));
    renderWith(
      <Routes>
        <Route path="/settings/:part?" element={<Settings me={{ ...me, workspace_type: 'team', workspace_name: 'Баг', is_admin: false }} />} />
      </Routes>,
      '/settings',
    );
    expect(screen.getByText(/Баг · Гишүүн/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('link', { name: /Гишүүд/ }));
    expect(screen.getByRole('heading', { name: 'Гишүүд' })).toBeInTheDocument();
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
