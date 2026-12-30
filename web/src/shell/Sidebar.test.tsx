import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { json, renderWith } from '../test/render';
import { Conversations } from './Sidebar';

afterEach(() => vi.restoreAllMocks());

it('says when a conversation could not be changed', async () => {
  const c = { id: 'c1', title: 'Төлөвлөгөө', pinned: false, created_at: '', updated_at: '' };
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (_, init) => (init?.method === 'PATCH' ? json({}, 500) : json({ conversations: [c] })));
  renderWith(<Conversations current={null} onOpen={() => undefined} />);
  await userEvent.click(await screen.findByRole('button', { name: 'Цэс' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Архивлах' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Алдаа гарлаа');
});
