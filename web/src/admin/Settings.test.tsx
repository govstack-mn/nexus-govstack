import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Credentials, Settings, lasting } from './Settings';
import { json, renderWith } from '../test/render';

afterEach(() => vi.restoreAllMocks());

describe('the deployment’s settings', () => {
  it('saves a change with its reason', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (_u, init) =>
      init?.method === 'PUT'
        ? json({ key: 'oauth.redirect_hosts', value: 'open.gerege.mn, app.example.mn' })
        : json({
            settings: [
              {
                key: 'oauth.redirect_hosts',
                kind: 'string',
                default: 'open.gerege.mn',
                description: 'App-ын нэвтрэлт буцааж болох домэйнууд',
                current: 'open.gerege.mn',
                source: 'default',
              },
            ],
          }),
    );
    renderWith(<Settings />, '/admin?part=settings');
    await userEvent.click(await screen.findByRole('button', { name: /Апп буцаж болох домэйн.*open/ }));
    const input = screen.getByRole('textbox', { name: 'Апп буцаж болох домэйн' });
    await userEvent.type(input, ', app.example.mn');
    await userEvent.type(screen.getByLabelText('Шалтгаан (заавал)'), 'Хуанли app');
    await userEvent.click(screen.getByRole('button', { name: 'Хадгалах' }));
    const put = fetch.mock.calls.find(([, i]) => i?.method === 'PUT')!;
    expect(put[0]).toBe('/api/v1/admin/settings/oauth.redirect_hosts');
    expect(JSON.parse(String(put[1]?.body))).toEqual({ value: 'open.gerege.mn, app.example.mn', reason: 'Хуанли app' });
  });

  it('finds a setting by its plain name, and one switch at a time says why', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (_u, init) =>
      init?.method === 'PUT'
        ? json({})
        : json({
            settings: [
              { key: 'platform.maintenance', kind: 'bool', default: 'false', description: 'x', current: 'false', source: 'default' },
              { key: 'session.idle_timeout', kind: 'duration', default: '90m', description: 'y', current: '90m', source: 'default' },
            ],
          }),
    );
    renderWith(<Settings />, '/admin?part=settings');
    expect(await screen.findByRole('button', { name: /Ашиглаагүй бол гаргах.*90 минут/ })).toBeInTheDocument();
    await userEvent.type(screen.getByRole('searchbox'), 'засвар');
    expect(screen.queryByText('Ашиглаагүй бол гаргах')).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: /Засварын горим.*Унтраалттай/ }));
    await userEvent.click(screen.getByRole('switch', { name: 'Засварын горим' }));
    expect(screen.getByRole('button', { name: 'Хадгалах' })).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Шалтгаан (заавал)'), 'шинэчлэл');
    await userEvent.click(screen.getByRole('button', { name: 'Хадгалах' }));
    const put = fetch.mock.calls.find(([, i]) => i?.method === 'PUT')!;
    expect(JSON.parse(String(put[1]?.body))).toEqual({ value: 'true', reason: 'шинэчлэл' });
  });

  it('writes a length of time as the server reads it', async () => {
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (_u, init) =>
        init?.method === 'PUT'
          ? json({})
          : json({ settings: [{ key: 'session.ttl', kind: 'duration', default: '12h', description: 'y', current: '12h', source: 'default' }] }),
      );
    renderWith(<Settings />, '/admin?part=settings&group=security');
    await userEvent.click(await screen.findByRole('button', { name: /Нэг нэвтрэлтийн хугацаа.*12 цаг/ }));
    const n = screen.getByLabelText('Нэг нэвтрэлтийн хугацаа', { selector: 'input' });
    expect(n).toHaveValue(12);
    await userEvent.selectOptions(screen.getByLabelText('Хугацааны нэгж'), 'хоног');
    await userEvent.type(screen.getByLabelText('Шалтгаан (заавал)'), 'урт');
    await userEvent.click(screen.getByRole('button', { name: 'Хадгалах' }));
    expect(JSON.parse(String(fetch.mock.calls.find(([, i]) => i?.method === 'PUT')![1]?.body)).value).toBe('288h');
  });

  it('reads the lengths of time Go writes, and leaves the rest as text', () => {
    expect(lasting('90m')).toEqual({ n: 90, unit: 'm' });
    expect(lasting('1h30m0s')).toEqual({ n: 90, unit: 'm' });
    expect(lasting('12h')).toEqual({ n: 12, unit: 'h' });
    expect(lasting('2160h')).toEqual({ n: 90, unit: 'd' });
    expect(lasting('0')).toEqual({ n: 0, unit: 'm' });
    for (const raw of ['', '45s', '1.5h', 'soon']) expect(lasting(raw)).toBeNull();
  });

  it('never shows a key, only where it comes from and its last characters', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      json({ credentials: [{ name: 'ai.anthropic_api_key', env: 'ANTHROPIC_API_KEY', description: 'Anthropic', source: 'database', hint: 'a1b2' }] }),
    );
    renderWith(<Credentials />);
    await userEvent.click(await screen.findByRole('button', { name: /Claude/ }));
    expect(screen.getByText(/…a1b2/)).toBeInTheDocument();
    expect(screen.getByLabelText('API key')).toHaveAttribute('type', 'password');
    expect(screen.getByLabelText('API key')).toHaveValue('');
  });

  it('saves the keys of one service together, and says where it returns to', async () => {
    const one = { env: '', description: '', source: 'unset' };
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (_u, init) =>
      init?.method === 'PUT'
        ? new Response(null, { status: 204 })
        : json({
            credentials: [
              { name: 'google.oauth_client_id', ...one },
              { name: 'google.oauth_client_secret', ...one },
            ],
          }),
    );
    renderWith(<Credentials />);
    await userEvent.click(await screen.findByRole('button', { name: /Google холболтууд/ }));
    expect(screen.getByText(`${window.location.origin}/connectors/callback`)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Client ID'), 'an-id');
    await userEvent.type(screen.getByLabelText('Client secret'), 'a-value');
    await userEvent.click(screen.getByRole('button', { name: 'Хадгалах' }));
    await vi.waitFor(() =>
      expect(fetch.mock.calls.filter(([, i]) => i?.method === 'PUT').map(([u]) => u)).toEqual([
        '/api/v1/admin/credentials/google.oauth_client_id',
        '/api/v1/admin/credentials/google.oauth_client_secret',
      ]),
    );
  });
});
