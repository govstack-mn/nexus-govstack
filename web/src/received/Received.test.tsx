import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes, useParams } from 'react-router';
import { json, renderWith } from '../test/render';
import { Received } from './Received';

afterEach(() => vi.restoreAllMocks());

const Linked = () => <Received open={useParams().id} />;
const at = (path: string) =>
  renderWith(
    <Routes>
      <Route path="/account/received/:id?" element={<Linked />} />
      <Route path="/settings/received" element={<Received />} />
    </Routes>,
    path,
  );
const item = { id: 'r1', source: 'Claude', title: 'Төлөвлөгөө', created_at: '2026-12-20T10:00:00Z', read_at: null };

describe('Received', () => {
  it('lists what came, opens it and deletes it', async () => {
    let items = [item];
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (init?.method === 'DELETE') {
        items = [];
        return new Response(null, { status: 204 });
      }
      if (url.endsWith('/mcp/metadata')) return json({ connect_url: 'https://mcp.example.mn/mcp' });
      return json(url.endsWith('/r1') ? { ...item, body: '**Эхний** алхам' } : { items });
    });
    at('/account/received');
    expect(await screen.findByText('https://mcp.example.mn/mcp')).toBeInTheDocument();
    expect(await screen.findByText('Шинэ')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /Төлөвлөгөө/ }));
    expect((await screen.findByText('Эхний')).tagName).toBe('STRONG');
    await userEvent.click(screen.getByRole('button', { name: 'Устгах' }));
    expect(screen.getByText('«Төлөвлөгөө»-г бүрмөсөн устгах уу?')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Устгах' }));
    await waitFor(() => expect(screen.queryByText(/Төлөвлөгөө/)).toBeNull());
    await waitFor(() => expect(fetch.mock.calls.some(([u, i]) => i?.method === 'DELETE' && String(u) === '/api/v1/me/received/r1')).toBe(true));
  });

  it('says so when what a link names is gone', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(json({ error: 'not found' }, 404));
    at('/account/received/r9');
    expect(await screen.findByText(/олдсонгүй/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Хаах' }));
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
