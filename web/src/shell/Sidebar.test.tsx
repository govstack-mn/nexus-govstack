import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { json, renderWith } from '../test/render';
import { Conversations, Talks } from './Sidebar';

afterEach(() => vi.restoreAllMocks());

it('says when a conversation could not be changed', async () => {
  const c = { id: 'c1', title: 'Төлөвлөгөө', pinned: false, created_at: '', updated_at: '' };
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (_, init) => (init?.method === 'PATCH' ? json({}, 500) : json({ conversations: [c] })));
  renderWith(<Conversations current={null} onOpen={() => undefined} />);
  await userEvent.click(await screen.findByRole('button', { name: 'Цэс' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Архивлах' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Алдаа гарлаа');
});

it('opens the earlier conversations in a window on a phone, and shows no button without any', async () => {
  const c = { id: 'c1', title: 'Төлөвлөгөө', pinned: false, created_at: '', updated_at: '' };
  const api = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ conversations: [c] }));
  const onOpen = vi.fn();
  const { unmount } = renderWith(<Talks current={null} onOpen={onOpen} />);
  await userEvent.click(await screen.findByRole('button', { name: 'Сүүлийн яриа' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Төлөвлөгөө' }));
  expect(onOpen).toHaveBeenCalledWith('c1');
  expect(screen.queryByRole('dialog')).toBeNull();
  unmount();
  api.mockClear().mockImplementation(async () => json({ conversations: [] }));
  renderWith(<Talks current={null} onOpen={onOpen} />);
  await vi.waitFor(() => expect(api).toHaveBeenCalled());
  expect(screen.queryByRole('button')).toBeNull();
});
