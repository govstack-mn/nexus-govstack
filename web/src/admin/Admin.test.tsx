import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Admin } from './Admin';
import { json, renderWith } from '../test/render';

afterEach(() => vi.restoreAllMocks());

describe('Admin', () => {
  it('sends an administrator who signed in with a password alone to add a second factor', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ code: 'second_factor_required', error: 'x' }, 403));
    renderWith(<Admin />, '/admin');
    expect(await screen.findByRole('link', { name: 'Хамгаалалт нэмэх' }, { timeout: 3000 })).toHaveAttribute('href', '/settings/security');
    expect(screen.queryByRole('searchbox')).toBeNull();
  });

  const bat = { id: 'a', email: 'bat@example.mn', name: 'Бат', active: true, is_admin: true };
  const od = { id: 'd', email: 'od@example.mn', name: 'Од', active: true, is_admin: false };
  const erdene = { id: 'e', email: 'er@example.mn', name: 'Эрдэнэ', active: true, is_admin: false };
  const serve = (found: object[]) =>
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const path = String(input);
      if ((init?.method ?? 'GET') !== 'GET' && !path.endsWith('/search')) return new Response(null, { status: 204 });
      if (path.endsWith('/search')) return json({ users: found });
      return json(path.includes('developers') ? { developers: [od, bat] } : { admins: [bat] });
    });
  const sent = (fetch: ReturnType<typeof serve>, method: string, path: string) =>
    fetch.mock.calls.find(([u, i]) => i?.method === method && String(u) === `/api/v1/admin${path}`);

  it('lists everybody with a right once, and narrows to one right', async () => {
    serve([]);
    renderWith(<Admin />, '/admin');
    expect(await screen.findAllByRole('button', { name: /example\.mn/ })).toHaveLength(2);
    await userEvent.click(screen.getByRole('button', { name: /^Администратор 1$/ }));
    expect(screen.getAllByRole('button', { name: /example\.mn/ })).toHaveLength(1);
    await userEvent.click(screen.getByRole('link', { name: 'Түлхүүрүүд' }));
    expect(screen.getByRole('heading', { name: 'Түлхүүрүүд' })).toBeInTheDocument();
  });

  it('opens at the developers by the address of the page they had, and takes the right away when sure', async () => {
    const fetch = serve([od]);
    renderWith(<Admin />, '/admin?part=developers');
    expect(await screen.findByRole('button', { name: /Хөгжүүлэгч 2/ })).toHaveAttribute('aria-pressed', 'true');
    await userEvent.click(await screen.findByRole('button', { name: /Од.*od@/ }));
    await userEvent.click(await screen.findByRole('button', { name: 'Эрхийг цуцлах' }));
    expect(sent(fetch, 'DELETE', '/developers/d')).toBeUndefined();
    await userEvent.click(screen.getByRole('button', { name: 'Эрхийг цуцлах' }));
    expect(sent(fetch, 'DELETE', '/developers/d')).toBeDefined();
  });

  it('finds a person, gives them a right and locks them with a reason', async () => {
    const fetch = serve([erdene]);
    renderWith(<Admin />, '/admin');
    await userEvent.type(await screen.findByRole('searchbox'), 'Erdene');
    await userEvent.click(await screen.findByRole('button', { name: /Эрдэнэ/ }));
    const [, developer] = await screen.findAllByRole('button', { name: 'Эрх олгох' });
    await userEvent.click(developer!);
    const sure = within(screen.getByRole('group', { name: '«Хөгжүүлэгч» эрх олгох уу?' }));
    await userEvent.click(sure.getByRole('button', { name: 'Эрх олгох' }));
    expect(JSON.parse(String(sent(fetch, 'POST', '/developers')?.[1]?.body))).toEqual({ email: 'er@example.mn' });
    expect(screen.getByRole('button', { name: 'Түгжих' })).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Шалтгаан (заавал)'), 'гарсан');
    await userEvent.click(screen.getByRole('button', { name: 'Түгжих' }));
    expect(JSON.parse(String(sent(fetch, 'POST', '/users/e/lock')?.[1]?.body))).toEqual({ reason: 'гарсан' });
  });

  it('gives no right to a locked account, and unlocks it', async () => {
    const fetch = serve([{ ...erdene, active: false }]);
    renderWith(<Admin />, '/admin');
    await userEvent.type(await screen.findByRole('searchbox'), 'Erdene');
    await userEvent.click(await screen.findByRole('button', { name: /Эрдэнэ/ }));
    await userEvent.click(await screen.findByRole('button', { name: 'Тайлах' }));
    expect(screen.queryByRole('button', { name: 'Эрх олгох' })).toBeNull();
    expect(sent(fetch, 'DELETE', '/users/e/lock')).toBeDefined();
  });
});
