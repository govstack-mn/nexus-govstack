import { screen, within } from '@testing-library/react';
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

beforeEach(() => {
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
  it('has the platform, which leads home, on a phone beside the button of the menu', () => {
    const { unmount } = show();
    expect(screen.getByRole('link', { name: /^Nexus/ })).toHaveAttribute('href', '/');
    unmount();
    renderWith(<Header me={me} onSignOut={() => undefined} menu={{ open: false, toggle: () => undefined }} />);
    expect(screen.getByRole('button', { name: 'Цэс' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /^Nexus/ })).toHaveAttribute('href', '/');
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

  it('leads home by the logo and to the platform by the sign beside it, each marked while one is there', async () => {
    show();
    const [home, work] = [screen.getByRole('link', { name: /^Nexus/ }), screen.getByRole('link', { name: 'Платформ' })];
    expect(home).toHaveAttribute('aria-current', 'page');
    await userEvent.click(work);
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/work$/);
    expect(work).toHaveAttribute('aria-current', 'page');
    expect(home).not.toHaveAttribute('aria-current');
    await userEvent.keyboard('{Meta>},{/Meta}');
    expect(work).toHaveAttribute('aria-current', 'true');
    await userEvent.keyboard('{Meta>}k{/Meta}');
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/$/);
  });

  it('has the bell before the person, and no search and no assistant: these are the home page', async () => {
    show();
    await screen.findByRole('button', { name: '1 анхаарах зүйл' });
    expect(
      within(screen.getByRole('banner'))
        .getAllByRole('button')
        .map((b) => b.getAttribute('aria-label')),
    ).toEqual(['1 анхаарах зүйл', 'Бат Болд']);
  });

  it('counts the connectors that need signing in again, and leads to them', async () => {
    show();
    await userEvent.click(await screen.findByRole('button', { name: '1 анхаарах зүйл' }));
    expect(screen.getByRole('link', { name: /дахин нэвтрэхийг хүлээж байна/ })).toHaveAttribute('href', '/settings/connectors');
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
