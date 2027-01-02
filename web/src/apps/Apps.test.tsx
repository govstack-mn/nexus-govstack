import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Me } from '../lib/types';
import { Access, Apps } from './Apps';
import { json, renderWith } from '../test/render';

const me = (team: boolean, admin = false): Me =>
  ({
    id: 'u',
    name: 'Бат',
    email: 'b@x.mn',
    workspace_id: 'w',
    workspace_name: 'Баг',
    workspace_type: team ? 'team' : 'personal',
    is_admin: admin,
    administers: false,
  }) as Me;
const app = (slug: string, installed: boolean, embed?: 'iframe') => ({
  id: `mn.${slug}`,
  slug,
  name: slug.toUpperCase(),
  description: '',
  icon_url: '',
  installed,
  enabled: installed,
  manifest: { external: { launch_url: `https://${slug}.other.mn/`, embed } },
});

function serve(routes: Record<string, unknown>) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const key = `${init?.method ?? 'GET'} ${String(input)}`;
    return key in routes ? json(routes[key]) : new Response(null, { status: 204 });
  });
}

afterEach(() => vi.restoreAllMocks());

describe('Apps', () => {
  it('marks what one has, which the first page opens, and puts what can be added before it', async () => {
    serve({ 'GET /api/v1/me/apps': [app('crm', true), app('notes', false)], 'GET /api/v1/oauth2/grants': { grants: [] } });
    renderWith(<Apps me={me(false)} />);
    expect((await screen.findAllByRole('listitem')).map((li) => li.textContent)).toEqual([expect.stringContaining('NOTES'), expect.stringContaining('Нэмсэн')]);
    expect(screen.queryByRole('link', { name: /Нээх/ })).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'CRM' }));
    expect(screen.getByRole('link', { name: /Нээх/ })).toHaveAttribute('href', 'https://crm.other.mn/');
  });

  it('where no first page lists them, opens a tab app inside, a linked one on its own site, and adds one', async () => {
    const fetch = serve({
      'GET /api/v1/auth/sso/config': { enabled: true, places: ['apps'] },
      'GET /api/v1/me/apps': [app('cal', true, 'iframe'), app('crm', true), app('notes', false)],
      'GET /api/v1/oauth2/grants': { grants: [] },
    });
    renderWith(<Apps me={me(false)} />);
    const opens = await screen.findAllByRole('link', { name: /Нээх/ });
    expect(opens[0]).toHaveAttribute('href', '/apps/cal');
    expect(opens[1]).toHaveAttribute('href', 'https://crm.other.mn/');
    expect(opens[1]).toHaveAttribute('rel', 'noopener noreferrer');
    await userEvent.click(screen.getByRole('button', { name: 'Нэмэх: NOTES' }));
    expect(fetch.mock.calls.some(([u, i]) => u === '/api/v1/me/apps/notes/install' && i?.method === 'POST')).toBe(true);
  });

  it('lists the building blocks on a page of their own', async () => {
    const workflow = app('workflow', true, 'iframe');
    serve({
      'GET /api/v1/me/apps': [{ ...workflow, manifest: { ...workflow.manifest, block: true } }, app('crm', true)],
      'GET /api/v1/oauth2/grants': { grants: [] },
    });
    const { unmount } = renderWith(<Apps me={me(false)} />);
    expect(await screen.findByText('CRM')).toBeInTheDocument();
    expect(screen.queryByText('Процесс')).toBeNull();
    unmount();
    renderWith(<Apps me={me(false)} blocks />);
    expect(await screen.findByText('Процесс')).toBeInTheDocument();
    expect(screen.queryByText('CRM')).toBeNull();
  });

  it('says which apps the assistant can use', async () => {
    const notes = { ...app('notes', true), manifest: { external: { launch_url: 'https://notes.other.mn/', mcp_url: 'https://notes.other.mn/mcp' } } };
    serve({ 'GET /api/v1/me/apps': [notes, app('crm', true)], 'GET /api/v1/oauth2/grants': { grants: [] } });
    renderWith(<Apps me={me(false)} />);
    await userEvent.click(await screen.findByRole('button', { name: 'NOTES' }));
    expect(screen.getByText('AI туслах энэ аппыг таны зөвшөөрлөөр ашиглана')).toBeInTheDocument();
  });

  it('leaves a team’s apps to its administrator', async () => {
    serve({ 'GET /api/v1/me/apps': [], 'GET /api/v1/catalog/apps': [app('erp', false)], 'GET /api/v1/oauth2/grants': { grants: [] } });
    renderWith(<Apps me={me(true)} />);
    expect(await screen.findByText('Админ нэмнэ')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Нэмэх/ })).toBeNull();
  });

  it('takes an application’s access back', async () => {
    const fetch = serve({
      'GET /api/v1/me/apps': [],
      'GET /api/v1/oauth2/grants': {
        grants: [
          { client_id: 'app_cal', name: 'Calendar', scopes: [{ name: 'email', title: 'Email', title_mn: 'Имэйл' }], granted_at: '2026-12-19T00:00:00Z' },
        ],
      },
    });
    renderWith(<Access me={me(false)} />);
    await userEvent.click(await screen.findByRole('button', { name: /Calendar.*Имэйл/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Хандалтыг цуцлах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Хандалтыг цуцлах' }));
    expect(fetch.mock.calls.some(([u, i]) => u === '/api/v1/oauth2/grants/app_cal' && i?.method === 'DELETE')).toBe(true);
  });

  it('lets a team’s administrator allow an app for every member', async () => {
    const payroll = {
      ...app('payroll', true),
      manifest: { external: { launch_url: 'https://payroll.other.mn/', sso_client_id: 'app_payroll', scopes: ['openid', 'email'] } },
    };
    const fetch = serve({
      'GET /api/v1/me/apps': [],
      'GET /api/v1/catalog/apps': [payroll],
      'GET /api/v1/oauth2/grants': { grants: [] },
      'GET /api/v1/workspace/consents': { consents: [] },
    });
    renderWith(<Apps me={me(true, true)} />);
    await userEvent.click(await screen.findByRole('button', { name: 'PAYROLL' }));
    await userEvent.click(screen.getByRole('button', { name: 'Бүх гишүүнд зөвшөөрөх' }));
    await userEvent.click(screen.getByRole('button', { name: 'Бүх гишүүнд зөвшөөрөх' }));
    const put = fetch.mock.calls.find(([, i]) => i?.method === 'PUT')!;
    expect(put[0]).toBe('/api/v1/workspace/consents/app_payroll');
    expect(JSON.parse(String(put[1]?.body))).toEqual({ scopes: ['openid', 'email'] });
    expect(await screen.findByRole('button', { name: 'Бүгдэд зөвшөөрсөн' })).toBeDisabled();
  });
});
