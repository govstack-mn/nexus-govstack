import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import type { Me } from '../lib/types';
import type { Connector } from './Connectors';
import { ConnectorCallback, Connectors } from './Connectors';
import { json, renderWith } from '../test/render';

afterEach(() => vi.restoreAllMocks());

const me: Me = {
  id: 'u1',
  name: 'Бат',
  email: 'bat@example.mn',
  workspace_id: 'w1',
  workspace_name: '',
  workspace_type: 'personal',
  is_admin: true,
  administers: false,
};
const one: Connector = {
  id: 'catalog:google-drive',
  kind: 'catalog',
  auth: 'oauth',
  name: 'Google Drive',
  description: 'Файл хайна',
  installed: false,
  connected: false,
  enabled: false,
  ready: true,
};
const show = (items: Connector[], who = me) => {
  const fetch = vi
    .spyOn(globalThis, 'fetch')
    .mockImplementation(async (_u, init) =>
      (init?.method ?? 'GET') === 'GET'
        ? json({ items })
        : init?.method === 'POST'
          ? json({ authorization_url: 'https://google.example/auth?x=1' })
          : new Response(null, { status: 204 }),
    );
  renderWith(<Connectors me={who} />);
  return fetch;
};

describe('Connectors', () => {
  it('sends the person to the service to sign in, with this page as the way back', async () => {
    const assign = vi.fn();
    vi.spyOn(window, 'location', 'get').mockReturnValue({ ...window.location, origin: 'https://nexus.example', assign } as Location);
    const fetch = show([one]);
    expect(await screen.findByText('Google Drive')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Холбох: Google Drive' }));
    const call = fetch.mock.calls.find(([u]) => String(u) === '/api/v1/me/connectors/catalog%3Agoogle-drive/connect');
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({ redirect: 'https://nexus.example/connectors/callback' });
    await vi.waitFor(() => expect(assign).toHaveBeenCalledWith('https://google.example/auth?x=1'));
  });

  it('says who sets up a service that cannot be connected yet, and sends an administrator there', async () => {
    show([{ ...one, ready: false }]);
    expect(screen.queryByRole('button', { name: /Холбох/ })).toBeNull();
    await userEvent.click(await screen.findByRole('button', { name: /Google Drive/ }));
    expect(screen.getByText('Администратор тохируулсны дараа холбоно.')).toBeInTheDocument();
  });

  it('gives an administrator the way to its keys', async () => {
    show([{ ...one, ready: false }], { ...me, administers: true });
    expect(await screen.findByRole('link', { name: 'Тохируулах' })).toHaveAttribute('href', '/admin?part=keys');
  });

  it('switches a connected one off, and disconnects it', async () => {
    const fetch = show([{ ...one, installed: true, connected: true, enabled: true }]);
    await userEvent.click(await screen.findByRole('switch', { name: 'Асаалттай: Google Drive' }));
    await userEvent.click(screen.getByRole('button', { name: /Google Drive/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Салгах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Болих' }));
    expect(fetch.mock.calls.some(([, i]) => i?.method === 'DELETE')).toBe(false);
    await userEvent.click(screen.getByRole('button', { name: 'Салгах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Салгах' }));
    expect(fetch.mock.calls.map(([, i]) => i?.method).filter((m) => m && m !== 'GET')).toEqual(['PATCH', 'DELETE']);
  });

  it('asks to sign in again where a connector has lapsed', async () => {
    show([{ ...one, installed: true, enabled: true }]);
    expect(await screen.findByText('Дахин нэвтрэх шаардлагатай')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Дахин холбох: Google Drive' })).toBeInTheDocument();
  });

  it('goes back to the list when the person changed their mind at the service', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch');
    renderWith(
      <Routes>
        <Route path="/connectors/callback" element={<ConnectorCallback />} />
        <Route path="/settings/connectors" element={<p>жагсаалт</p>} />
      </Routes>,
      '/connectors/callback',
    );
    expect(await screen.findByText('жагсаалт')).toBeInTheDocument();
    expect(fetch).not.toHaveBeenCalled();
  });
});
