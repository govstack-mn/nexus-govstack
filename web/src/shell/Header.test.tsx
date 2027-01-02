import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useLocation } from 'react-router';
import type { Me } from '../lib/types';
import { json, renderWith } from '../test/render';
import { Header } from './Header';

const me: Me = {
  id: 'u1',
  name: 'Бат Болд',
  email: 'bat@example.mn',
  workspace_id: 'w1',
  workspace_name: 'Жишээ газар',
  workspace_type: 'team',
  is_admin: true,
  administers: false,
};
const lapsed = { id: 'x', kind: 'catalog', auth: 'oauth', name: 'X', description: '', installed: true, connected: false, enabled: true };
const payments = {
  id: 'p',
  slug: 'payments',
  name: 'Payments',
  description: '',
  icon_url: '',
  installed: true,
  enabled: true,
  manifest: { block: true, external: { launch_url: 'https://payments.example.mn/', embed: 'new_tab' } },
};

const open = vi.fn();
beforeEach(() => {
  vi.stubGlobal('open', open);
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const path = String(input).replace('/api/v1', '');
    if (path === '/workspace/plan') return json({ hard: false, limits: [{ metric: 'ai_calls', max: 200, used: 13 }], actions_this_month: 0 });
    if (path === '/catalog/apps') return json([payments]);
    if (path === '/me/workspaces')
      return json({
        current: 'w1',
        workspaces: [
          { id: 'w1', name: 'Жишээ газар', slug: 'a', type: 'team' },
          { id: 'w2', name: 'Өөр баг', slug: 'b', type: 'team' },
        ],
      });
    if (path === '/auth/workspace') return json({}, 403);
    if (path === '/me/apps') return json([]);
    if (path === '/conversations') return json({ conversations: [{ id: 'c1', title: 'Төлөвлөгөө', pinned: false, created_at: '', updated_at: '' }] });
    return json({ items: [lapsed] });
  });
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  open.mockClear();
});

const show = (over: Partial<Me> = {}, out = () => undefined as void) =>
  renderWith(
    <>
      <Header me={{ ...me, ...over }} onSignOut={out} />
      <Where />
    </>,
  );
const person = () => screen.getByRole('button', { name: 'Бат Болд' });

describe('Header', () => {
  it('has the platform, which leads home, on a phone too, beside the button of the menu', () => {
    const { unmount } = show();
    expect(screen.getByRole('link', { name: 'Nexus' })).toHaveAttribute('href', '/');
    unmount();
    renderWith(<Header me={me} onSignOut={() => undefined} menu={{ open: false, toggle: () => undefined }} />);
    expect(screen.getByRole('link', { name: 'Nexus' })).toHaveAttribute('href', '/');
    expect(screen.getByRole('button', { name: 'Цэс' })).toBeInTheDocument();
  });

  it('has the full name of the person, and under it the profile, the settings, the teams and the way out only', async () => {
    const out = vi.fn();
    show({}, out);
    expect(person()).toHaveTextContent('Бат Болд');
    await userEvent.click(person());
    expect(screen.getAllByRole('menuitem').map((i) => i.textContent)).toEqual(['Профайл', 'Тохиргоо', 'Баг үүсгэх', 'Гарах']);
    await userEvent.keyboard('{Escape}');
    expect(screen.queryByRole('menu')).toBeNull();
    expect(person()).toHaveFocus();
    await userEvent.click(person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Гарах' }));
    expect(out).toHaveBeenCalledOnce();
  });

  it('opens the profile from the menu and the settings on ⌘,', async () => {
    show();
    await userEvent.click(person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Профайл' }));
    expect(screen.getByTestId('where')).toHaveTextContent('/profile');
    await userEvent.keyboard('{Meta>},{/Meta}');
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/settings$/);
  });

  it('leads to the first page by the name of the platform; Home itself is in the menu', async () => {
    show();
    expect(screen.queryByRole('link', { name: 'Нүүр' })).toBeNull();
    await userEvent.keyboard('{Meta>},{/Meta}');
    await userEvent.click(screen.getByRole('link', { name: 'Nexus' }));
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/$/);
  });

  it('counts the connectors that need signing in again, and leads to them', async () => {
    show();
    await userEvent.click(await screen.findByRole('button', { name: '1 анхаарах зүйл' }));
    expect(screen.getByRole('link', { name: /дахин нэвтрэхийг хүлээж байна/ })).toHaveAttribute('href', '/settings/connectors');
  });

  it('finds a system and a conversation, in Latin letters too', async () => {
    show();
    const sign = () => screen.getByRole('button', { name: 'Систем, яриа хайх' });
    const field = () => screen.getByRole('combobox', { name: 'Систем, яриа хайх' });
    expect(screen.queryByRole('combobox')).toBeNull();
    await userEvent.click(sign());
    expect(field()).toHaveFocus();
    await userEvent.type(field(), 'tulbur');
    await userEvent.click(await screen.findByRole('option', { name: /Төлбөр/ }));
    expect(open).toHaveBeenCalledWith('https://payments.example.mn/', '_blank', 'noopener');
    await userEvent.click(sign());
    await userEvent.type(field(), 'төлөвлө');
    await screen.findByRole('option', { name: /Төлөвлөгөө/ });
    await userEvent.keyboard('{Enter}');
    expect(screen.getByTestId('where')).toHaveTextContent('/c/c1');
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('shows the places and the newest conversations before anything is typed', async () => {
    show();
    await userEvent.keyboard('{Meta>}k{/Meta}');
    expect(await screen.findByRole('option', { name: 'Төлөвлөгөө' })).toHaveAttribute('href', '/c/c1');
    await userEvent.keyboard('{Escape}');
    expect(screen.queryByRole('listbox')).toBeNull();
    await userEvent.keyboard('{Meta>}k{/Meta}');
    await userEvent.keyboard('{ArrowDown}{Enter}');
    expect(screen.getByTestId('where')).toHaveTextContent('/board');
    expect(screen.queryByRole('listbox')).toBeNull();
  });

  it('lists the teams, says when one cannot be entered, and starts a new one', async () => {
    show();
    await userEvent.click(person());
    expect(screen.getByRole('menuitemradio', { name: 'Жишээ газар' })).toBeChecked();
    await userEvent.click(await screen.findByRole('menuitemradio', { name: 'Өөр баг' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('menuitem', { name: 'Баг үүсгэх' }));
    expect(screen.getByRole('textbox', { name: 'Багийн нэр' })).toHaveFocus();
    await userEvent.keyboard('{Escape}');
    expect(person()).toHaveFocus();
  });
});

function Where() {
  return <p data-testid="where">{useLocation().pathname}</p>;
}
