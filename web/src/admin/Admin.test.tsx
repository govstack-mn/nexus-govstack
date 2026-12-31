import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Admin } from './Admin';
import { json, renderWith } from '../test/render';

afterEach(() => vi.restoreAllMocks());

describe('Admin', () => {
  it('sends an administrator who signed in with a password alone to add a second factor', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ code: 'second_factor_required', error: 'x' }, 403));
    renderWith(<Admin />, '/admin');
    expect(await screen.findByRole('link', { name: 'Хамгаалалт нэмэх' }, { timeout: 3000 })).toHaveAttribute('href', '/settings/security');
    expect(screen.queryByText('Администраторууд', { selector: 'h1' })).toBeNull();
  });

  it('is a card for each part, and opens the one chosen', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ admins: [{ id: 'a', email: 'bat@example.mn', name: 'Бат' }] }));
    renderWith(<Admin />, '/admin');
    expect(screen.getByRole('link', { name: /Түлхүүрүүд/ })).toHaveAttribute('href', '/admin?part=keys');
    await userEvent.click(screen.getByRole('link', { name: /Администраторууд/ }));
    expect(await screen.findByRole('button', { name: 'Эрхийг цуцлах: Бат' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Удирдлага' })).toHaveAttribute('href', '/admin');
  });

  it('gives and takes the Developer right', async () => {
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) =>
        json(String(input).includes('developers') ? { developers: [{ id: 'd', email: 'od@example.mn', name: 'Од' }] } : { admins: [] }),
      );
    renderWith(<Admin />, '/admin?part=developers');
    await userEvent.click(await screen.findByRole('button', { name: 'Эрхийг цуцлах: Од' }));
    expect(fetch.mock.calls.some(([u, i]) => i?.method === 'DELETE' && String(u) === '/api/v1/admin/developers/d')).toBe(true);
  });

  it('finds a person by name and gives them the right', async () => {
    const person = { id: 'e', email: 'er@example.mn', name: 'Эрдэнэ', active: true, is_admin: false };
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) =>
        json(
          String(input).includes('search')
            ? { users: [person, { ...person, id: 'd', name: 'Од' }, { ...person, id: 'l', name: 'Түгжээтэй', active: false }] }
            : String(input).includes('developers')
              ? { developers: [{ id: 'd', email: 'od@example.mn', name: 'Од' }] }
              : { admins: [] },
        ),
      );
    renderWith(<Admin />, '/admin?part=developers');
    await userEvent.type(await screen.findByRole('searchbox'), 'Erdene');
    await userEvent.click(await screen.findByRole('button', { name: 'Эрх олгох: Эрдэнэ' }));
    expect(screen.queryByRole('button', { name: /Эрх олгох: (Од|Түгжээтэй)/ })).toBeNull();
    const sent = fetch.mock.calls.find(([u, i]) => i?.method === 'POST' && String(u) === '/api/v1/admin/developers');
    expect(JSON.parse(String(sent?.[1]?.body))).toEqual({ email: 'er@example.mn' });
  });
});
