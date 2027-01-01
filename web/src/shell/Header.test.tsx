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
  it('has the platform, which leads home, and on a phone the button of the menu in its place', () => {
    const { unmount } = show();
    expect(screen.getByRole('link', { name: 'Nexus' })).toHaveAttribute('href', '/');
    unmount();
    renderWith(<Header me={me} onSignOut={() => undefined} menu={{ open: false, toggle: () => undefined }} />);
    expect(screen.queryByRole('link', { name: 'Nexus' })).toBeNull();
  });

  it('opens the menu of the person, closes it with Escape, and signs out', async () => {
    const out = vi.fn();
    show({}, out);
    await userEvent.click(person());
    expect(screen.getByText('bat@example.mn')).toBeInTheDocument();
    expect(await screen.findByRole('menuitem', { name: /6%/ })).toHaveAttribute('href', '/settings/usage');
    expect(screen.queryByRole('menuitem', { name: 'Удирдлага' })).toBeNull();
    await userEvent.keyboard('{Escape}');
    expect(screen.queryByRole('menu')).toBeNull();
    expect(person()).toHaveFocus();
    await userEvent.click(person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Гарах' }));
    expect(out).toHaveBeenCalledOnce();
  });

  it('opens the settings from the menu and on ⌘,', async () => {
    show();
    await userEvent.click(person());
    await userEvent.click(screen.getByRole('menuitem', { name: 'Холболтууд' }));
    expect(screen.getByTestId('where')).toHaveTextContent('/settings/connectors');
    await userEvent.keyboard('{Meta>},{/Meta}');
    expect(screen.getByTestId('where')).toHaveTextContent('/settings/general');
  });

  it('offers the administration only to an administrator of the deployment', async () => {
    show({ administers: true });
    await userEvent.click(person());
    expect(screen.getByRole('menuitem', { name: 'Удирдлага' })).toHaveAttribute('href', '/admin');
  });

  it('counts the connectors that need signing in again, and leads to them', async () => {
    show();
    await userEvent.click(await screen.findByRole('button', { name: '1 анхаарах зүйл' }));
    expect(screen.getByRole('link', { name: /дахин нэвтрэхийг хүлээж байна/ })).toHaveAttribute('href', '/settings/connectors');
  });

  it('finds a system and a conversation, in Latin letters too', async () => {
    show();
    const field = screen.getByRole('combobox', { name: 'Систем, яриа хайх' });
    await userEvent.type(field, 'tulbur');
    await userEvent.click(await screen.findByRole('option', { name: /Төлбөр/ }));
    expect(open).toHaveBeenCalledWith('https://payments.example.mn/', '_blank', 'noopener');
    await userEvent.type(field, 'төлөвлө');
    await screen.findByRole('option', { name: /Төлөвлөгөө/ });
    await userEvent.keyboard('{Enter}');
    expect(screen.getByTestId('where')).toHaveTextContent('/c/c1');
  });
});

function Where() {
  return <p data-testid="where">{useLocation().pathname}</p>;
}
