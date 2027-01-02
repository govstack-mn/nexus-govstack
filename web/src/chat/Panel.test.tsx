import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useLocation } from 'react-router';
import { json, renderWith } from '../test/render';
import { Panel } from './Panel';

const talk = (id: string, title: string, over = {}) => ({ id, title, pinned: false, created_at: '', updated_at: '', ...over });
const sent: [method: string, path: string, body: unknown][] = [];

function Where() {
  const { pathname, state } = useLocation();
  return <output data-testid="where">{pathname + (state?.project ?? '')}</output>;
}

function show(fails = false) {
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const path = String(input).replace('/api/v1', '');
    const method = init?.method ?? 'GET';
    if (method !== 'GET') sent.push([method, path, init?.body ? JSON.parse(String(init.body)) : undefined]);
    if (path === '/conversations/search') return json({ conversations: [talk('c2', 'Сарын тайлан')] });
    if (method !== 'GET') return json({ id: 'p9', name: 'ESB' }, fails ? 500 : 200);
    if (path === '/me/projects') return json({ projects: [{ id: 'p1', name: 'X-Road', created_at: '' }] });
    return json({ conversations: [talk('c1', 'Архитектур', { project_id: 'p1' }), talk('c2', 'Сарын тайлан'), talk('c3', 'Чухал', { pinned: true })] });
  });
  renderWith(
    <>
      <Panel current="c2" />
      <Where />
    </>,
  );
}

beforeEach(() => {
  localStorage.clear();
  sent.length = 0;
});
afterEach(() => vi.restoreAllMocks());

it('has the projects with what is in them, and the other conversations under them', async () => {
  show();
  const folder = await screen.findByRole('button', { name: 'X-Road' });
  expect(screen.getByRole('link', { name: 'Сарын тайлан' })).toHaveAttribute('aria-current', 'page');
  expect(screen.getByRole('link', { name: 'Чухал' })).toHaveAttribute('href', '/c/c3');
  expect(screen.queryByRole('link', { name: 'Архитектур' })).toBeNull();
  await userEvent.click(folder);
  expect(screen.getByRole('link', { name: 'Архитектур' })).toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Цэс: X-Road' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Энд шинэ яриа эхлэх' }));
  expect(screen.getByTestId('where')).toHaveTextContent(/^\/p1$/);
});

it('makes a project, and puts a conversation in one and takes it out', async () => {
  show();
  await userEvent.click(await screen.findByRole('button', { name: 'X-Road' }));
  await userEvent.click(screen.getByRole('button', { name: 'Төсөл үүсгэх' }));
  await userEvent.type(screen.getByRole('textbox', { name: 'Төслийн нэр' }), ' ESB {Enter}');
  await vi.waitFor(() => expect(screen.queryByRole('textbox', { name: 'Төслийн нэр' })).toBeNull());
  await userEvent.click(screen.getByRole('button', { name: 'Цэс: Сарын тайлан' }));
  await userEvent.click(within(screen.getByRole('group', { name: 'Төсөлд оруулах' })).getByRole('menuitem', { name: 'X-Road' }));
  await userEvent.click(screen.getByRole('button', { name: 'Цэс: Архитектур' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Төслөөс гаргах' }));
  expect(sent).toEqual([
    ['POST', '/me/projects', { name: 'ESB' }],
    ['PATCH', '/conversations/c2', { project_id: 'p1' }],
    ['PATCH', '/conversations/c1', { project_id: '' }],
  ]);
});

it('searches in all that was said, and folds away', async () => {
  show();
  await userEvent.click(await screen.findByRole('button', { name: 'Ярианаас хайх' }));
  await userEvent.type(screen.getByRole('searchbox'), 'тайлан');
  await vi.waitFor(() => expect(screen.getAllByRole('link')).toHaveLength(1));
  await userEvent.click(screen.getByRole('button', { name: 'Цэс хураах' }));
  expect(screen.queryByRole('link')).toBeNull();
  await userEvent.click(screen.getByRole('button', { name: 'Цэс дэлгэх' }));
  expect(screen.getByRole('button', { name: 'Шинэ яриа' })).toBeInTheDocument();
});

it('says when a conversation could not be changed', async () => {
  show(true);
  await userEvent.click(await screen.findByRole('button', { name: 'Цэс: Сарын тайлан' }));
  await userEvent.click(screen.getByRole('menuitem', { name: 'Архивлах' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Алдаа гарлаа');
});
