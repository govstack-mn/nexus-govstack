import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Me } from '../lib/types';
import { json, renderWith } from '../test/render';
import { Members } from './Members';

afterEach(() => vi.restoreAllMocks());

const admin: Me = {
  id: 'u2',
  name: 'Admin',
  email: 'admin@example.mn',
  workspace_id: 'w1',
  workspace_name: 'Баг',
  workspace_type: 'team',
  is_admin: true,
  administers: false,
};

const listed = {
  members: [
    { member_id: 'm1', user_id: 'u1', name: 'Owner', email: 'owner@example.mn', role: 'owner', joined_at: '2026-12-01T00:00:00Z' },
    { member_id: 'm2', user_id: 'u2', name: 'Admin', email: 'admin@example.mn', role: 'admin', joined_at: '2026-12-02T00:00:00Z' },
    { member_id: 'm3', user_id: 'u3', name: 'Dorj', email: 'dorj@example.mn', role: 'member', joined_at: '2026-12-03T00:00:00Z' },
  ],
  invitations: [{ id: 'i1', email: 'new@example.mn', role: 'admin', created_at: '2026-12-10T00:00:00Z', expires_at: '2026-12-24T00:00:00Z' }],
};

/** api answers the members list and records every other call. */
function api(answer: (method: string, path: string, body: unknown) => Response = () => json({ status: 'ok' })) {
  const calls: [string, string, unknown][] = [];
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const path = String(input).replace('/api/v1', '');
    const method = init?.method ?? 'GET';
    const body = init?.body ? JSON.parse(String(init.body)) : undefined;
    if (method === 'GET' && path === '/workspace/members') return json(listed);
    calls.push([method, path, body]);
    return answer(method, path, body);
  });
  return calls;
}

describe('Members', () => {
  it('lets an admin change a role, remove a member, invite and revoke; the owner is fixed', async () => {
    const calls = api();
    renderWith(<Members me={admin} />);

    const row = (who: string) => screen.getByText(who).closest('li')!;
    await screen.findByText('Dorj');
    expect(within(screen.getByText('Owner').closest('li')!).getByText('Эзэмшигч')).toBeInTheDocument();
    expect(within(screen.getByText('Owner').closest('li')!).queryByRole('button')).toBeNull();
    expect(within(screen.getByText('Admin (та)').closest('li')!).queryByRole('button')).toBeNull();

    await userEvent.click(within(row('dorj@example.mn')).getByRole('button'));
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Эрх' }), 'admin');
    await userEvent.click(screen.getByRole('button', { name: 'Хасах' }));
    expect(screen.getByText('Dorj-г багаас хасах уу?')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Хасах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Гишүүн урих' }));
    await userEvent.type(screen.getByRole('textbox', { name: 'И-мэйл хаяг' }), 'bold@example.mn');
    await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Эрх' }), 'admin');
    await userEvent.click(screen.getByRole('button', { name: 'Урих' }));
    expect(await screen.findByText(/Урилга илгээлээ/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Хаах' }));
    await userEvent.click(within(row('new@example.mn')).getByRole('button'));
    await userEvent.click(screen.getByRole('button', { name: 'Цуцлах' }));

    expect(calls).toEqual([
      ['PUT', '/members/m3/role', { role: 'admin' }],
      ['DELETE', '/members/m3', undefined],
      ['POST', '/invitations', { email: 'bold@example.mn', role: 'admin' }],
      ['DELETE', '/invitations/i1', undefined],
    ]);
  });

  it('lets an admin rename the team, and not to its own name', async () => {
    const calls = api();
    renderWith(<Members me={admin} />);
    await userEvent.click(screen.getByRole('button', { name: 'Багийн нэр' }));
    const name = screen.getByRole('textbox', { name: 'Багийн нэр' });
    const save = screen.getByRole('button', { name: 'Хадгалах' });
    expect(save).toBeDisabled();
    await userEvent.clear(name);
    await userEvent.type(name, '  Шинэ баг ');
    await userEvent.click(save);
    expect(calls).toEqual([['PUT', '/workspace', { name: 'Шинэ баг' }]]);
  });

  it('says why an invitation was refused', async () => {
    api(() => json({ error: 'that person is already a member', code: 'already_member' }, 409));
    renderWith(<Members me={admin} />);
    await userEvent.click(screen.getByRole('button', { name: 'Гишүүн урих' }));
    await userEvent.type(screen.getByRole('textbox', { name: 'И-мэйл хаяг' }), 'dorj@example.mn');
    await userEvent.click(screen.getByRole('button', { name: 'Урих' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('аль хэдийн багийн гишүүн');
  });

  it('is read-only for a member, who may leave', async () => {
    const calls = api((_, path) =>
      path === '/me/workspaces' ? json({ current: 'w1', workspaces: [{ id: 'home', name: '', slug: '', type: 'personal' }] }) : json({}),
    );
    const assign = vi.fn();
    vi.spyOn(window, 'location', 'get').mockReturnValue({ ...window.location, assign });
    renderWith(<Members me={{ ...admin, id: 'u3', is_admin: false }} />);

    await screen.findByText('Dorj (та)');
    // Leaving is all there is to press.
    expect(screen.getAllByRole('button')).toHaveLength(1);
    expect(screen.queryByText('new@example.mn')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Багаас гарах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Гарах' }));
    expect(calls.map(([m, p]) => `${m} ${p}`)).toEqual(['GET /me/workspaces', 'POST /auth/workspace', 'POST /me/workspaces/w1/leave']);
    expect(assign).toHaveBeenCalledWith('/');
  });
});
