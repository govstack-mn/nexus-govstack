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
});
