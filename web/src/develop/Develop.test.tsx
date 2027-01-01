import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Route, Routes } from 'react-router';
import { json, renderWith } from '../test/render';
import { Develop, type Task } from './Develop';

afterEach(() => vi.restoreAllMocks());

const at = (path: string) =>
  renderWith(
    <Routes>
      <Route path="/develop/:part?" element={<Develop />} />
    </Routes>,
    path,
  );
const task = (over: Partial<Task>): Task => ({
  id: String(over.number ?? 1),
  number: 1,
  project: 'plan',
  system: 'Төлөвлөлт',
  title: 'Огноогоор шүүх',
  goal: 'Жагсаалт огноогоор шүүгдэнэ',
  priority: 'medium',
  source: 'ChatGPT',
  status: 'open',
  summary: '',
  pull: 0,
  person: 'Бат',
  failures: 0,
  created_at: '2026-12-30T02:00:00Z',
  finished_at: null,
  ...over,
});
const overview = {
  tasks: [task({ number: 2, priority: 'high' }), task({ number: 1, title: 'Дууссан ажил', status: 'done', finished_at: '2026-12-30T03:00:00Z' })],
  projects: [{ id: 'plan', name: 'Төлөвлөлт', site: 'https://plan.example' }],
  connect_url: 'https://nexus.example/api/v1/mcp/develop',
  github: false,
  deployer: true,
  telegram: false,
};

describe('Develop', () => {
  it('lists the tasks, narrows them by state, and says what is missing', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(json(overview));
    at('/develop');
    expect(await screen.findByText(/GitHub-ын token оруулаагүй/)).toBeInTheDocument();
    expect(screen.queryByText(/Deploy хийгч хариу/)).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'ChatGPT холбох' }));
    expect(screen.getByText('https://nexus.example/api/v1/mcp/develop')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Хаах' }));
    expect(screen.getByRole('link', { name: /#2 Огноогоор шүүх/ })).toHaveTextContent('Яаралтай');
    await userEvent.click(screen.getByRole('button', { name: 'Дууссан 1' }));
    expect(screen.queryByRole('link', { name: /#2/ })).toBeNull();
    expect(screen.getByRole('link', { name: /#1 Дууссан ажил/ })).toHaveAttribute('href', '/develop/1');
  });

  it('records a task written here and opens it', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (init?.method === 'POST') return json({ task: task({ number: 3 }), events: [], repo: '', site: '', can_undo: false }, 201);
      return json(String(input).endsWith('/3') ? { task: task({ number: 3 }), events: [], repo: '', site: '', can_undo: false } : overview);
    });
    at('/develop');
    await userEvent.click(await screen.findByRole('button', { name: 'Шинэ даалгавар' }));
    await userEvent.type(screen.getByLabelText('Нэр'), 'Шинэ');
    await userEvent.type(screen.getByLabelText(/Юу хийх/), 'Ингэж');
    await userEvent.click(screen.getByRole('button', { name: 'Бүртгэх' }));
    expect(await screen.findByRole('heading', { name: '#3 Огноогоор шүүх' })).toBeInTheDocument();
    const sent = fetch.mock.calls.find(([, i]) => i?.method === 'POST')!;
    expect(JSON.parse(String(sent[1]!.body))).toEqual({ project: 'plan', title: 'Шинэ', goal: 'Ингэж', priority: 'medium' });
  });

  it('shows the steps of a task with what failed, and undoes one that is in use', async () => {
    const done = { ...task({ number: 1, status: 'done', failures: 1, pull: 7, finished_at: '2026-12-30T03:00:00Z' }) };
    const events = [
      { id: 1, at: '2026-12-30T02:10:00Z', kind: 'checks_failed', person: '', detail: '--- FAIL: TestX' },
      { id: 2, at: '2026-12-30T03:00:00Z', kind: 'done', person: '', detail: 'https://plan.example' },
    ];
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) =>
        json(String(input).endsWith('/tasks') ? overview : { task: done, events, repo: 'o/plan', site: 'https://plan.example', can_undo: true }),
      );
    at('/develop/1');
    expect(await screen.findByText('--- FAIL: TestX')).toBeInTheDocument();
    expect(screen.getByText('60 минут зарцуулсан')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Кодын өөрчлөлт' })).toHaveAttribute('href', 'https://github.com/o/plan/pull/7/files');
    expect(screen.queryByRole('button', { name: 'Цуцлах' })).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Буцаах' }));
    await userEvent.click(screen.getByRole('button', { name: 'Буцаах' }));
    await waitFor(() => expect(fetch.mock.calls.some(([u, i]) => i?.method === 'POST' && String(u) === '/api/v1/develop/tasks/1/undo')).toBe(true));
  });

  it('adds up a period, by system and by person', async () => {
    const sums = { begun: 2, done: 1, cancelled: 0, open: 1, failures: 3, minutes: 200 };
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async () =>
      json({
        from: '2026-12-01',
        to: '2026-12-31',
        total: sums,
        projects: [{ name: 'Төлөвлөлт', ...sums }],
        people: [{ name: 'Бат', ...sums }],
        tasks: overview.tasks,
      }),
    );
    at('/develop/report');
    const table = (await screen.findAllByRole('table'))[0]!;
    expect(within(table).getByRole('row', { name: /Төлөвлөлт 1 2 1 0 3 3 цаг/ })).toBeInTheDocument();
    expect(String(fetch.mock.calls[0]![0])).toMatch(/report\?from=\d{4}-\d\d-01&to=\d{4}-\d\d-\d\d$/);
    expect(screen.getByRole('button', { name: 'CSV татах' })).toBeInTheDocument();
  });
});
