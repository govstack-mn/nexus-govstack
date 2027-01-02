import { useState } from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Chat } from './Chat';
import { json, renderWith, sse } from '../test/render';

const question = {
  id: 'q1',
  parent_id: null,
  role: 'user',
  content: 'Сайн уу',
  tools: [],
  created_at: '',
};
const answer = {
  id: 'a1',
  parent_id: 'q1',
  role: 'assistant',
  content: 'Сайн **байна** уу',
  tools: ['search'],
  created_at: '',
};

const kept = {
  id: 'c1',
  title: 'Сайн уу',
  pinned: false,
  created_at: '',
  updated_at: '',
};

afterEach(() => vi.restoreAllMocks());

describe('Chat', () => {
  it('starts a conversation and shows the answer as it is written, then as kept', async () => {
    const started = vi.fn();
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/conversations'))
        return json(
          {
            id: 'c1',
            title: '',
            pinned: false,
            created_at: '',
            updated_at: '',
          },
          201,
        );
      if (!init?.method || init.method === 'GET') return json({ ...kept, messages: [question, answer] });
      return sse(
        ['question', { question, title: 'Сайн уу' }],
        ['tool', { tool: 'search' }],
        ['delta', { text: 'Сайн ' }],
        ['answer', { answer, title: 'Сайн уу' }],
      );
    });
    document.documentElement.lang = 'en';
    renderWith(<Chat id={null} onStarted={started} />);
    await userEvent.type(screen.getByRole('textbox'), 'Сайн уу{Enter}');

    expect(await screen.findByText('байна')).toBeInTheDocument();
    expect(screen.getByText('Ашигласан: search')).toBeInTheDocument();
    expect(started).toHaveBeenCalledWith('c1');
    const [url, init] = fetch.mock.calls.find(([, i]) => i?.method === 'POST' && String(i.body).includes('text'))!;
    // The answer comes in the language the shell is shown in.
    expect(String(url)).toContain('lang=en');
    expect((init?.headers as Record<string, string>).Accept).toBe('text/event-stream');
    expect(JSON.parse(String(init?.body))).toMatchObject({ text: 'Сайн уу' });
  });

  it('words a failed answer by its code and asks again for the same question', async () => {
    let call = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/conversations'))
        return json(
          {
            id: 'c1',
            title: '',
            pinned: false,
            created_at: '',
            updated_at: '',
          },
          201,
        );
      if (!init?.method || init.method === 'GET')
        return json({
          ...kept,
          messages: call < 2 ? [question] : [question, answer],
        });
      call++;
      if (call === 1) return sse(['question', { question, title: 'x' }], ['error', { code: 'ai_busy', message: 'busy' }]);
      expect(url).toContain('/conversations/c1/messages/q1/answers');
      return sse(['answer', { answer, title: 'x' }]);
    });
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.type(screen.getByRole('textbox'), 'Сайн уу{Enter}');
    expect(await screen.findByRole('alert')).toHaveTextContent('AI туслах завгүй байна');
    await userEvent.click(screen.getByRole('button', { name: 'Дахин оролдох' }));
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(await screen.findByText('байна')).toBeInTheDocument();
  });

  it('rates an answer and takes the rating back', async () => {
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (_input, init) =>
        (init?.method ?? 'GET') === 'GET' ? json({ ...kept, messages: [question, answer] }) : new Response(null, { status: 204 }),
      );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    const good = await screen.findByRole('button', { name: 'Сайн хариулт' });
    await userEvent.click(good);
    await waitFor(() => expect(good).toHaveAttribute('aria-pressed', 'true'));
    await userEvent.click(good);
    await waitFor(() => expect(good).toHaveAttribute('aria-pressed', 'false'));
    const puts = fetch.mock.calls.filter(([, i]) => i?.method === 'PUT');
    expect(String(puts[0]?.[0])).toBe('/api/v1/conversations/c1/messages/a1/feedback');
    expect(puts.map(([, i]) => JSON.parse(String(i?.body)).rating)).toEqual([1, 0]);
  });

  it('asks the picked model, and asks an answer again of another', async () => {
    localStorage.clear();
    const models = {
      models: [
        { id: 'openai:gpt-4o-mini', provider: 'openai', name: 'gpt-4o-mini', default: true },
        { id: 'anthropic:claude-sonnet-5-5', provider: 'anthropic', name: 'claude-sonnet-5-5' },
      ],
    };
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) =>
        String(input).includes('/ai/models')
          ? json(models)
          : String(input).includes('/answers') || String(input).includes('/messages')
            ? sse(['answer', { answer: { ...answer, id: 'a3', content: 'дахин' }, title: 't' }])
            : json({ ...kept, messages: [question, { ...answer, model: 'openai:gpt-4o-mini' }] }),
      );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    const picker = await screen.findByRole('combobox', { name: 'AI загвар' });
    expect(screen.getAllByText('gpt-4o-mini').length).toBeGreaterThan(0);
    await userEvent.selectOptions(picker, 'anthropic:claude-sonnet-5-5');
    await userEvent.type(screen.getByRole('textbox'), 'дахиад{Enter}');
    await waitFor(() =>
      expect(fetch.mock.calls.some(([u, i]) => String(u).includes('/messages?') && String(i?.body).includes('"model":"anthropic:claude-sonnet-5-5"'))).toBe(
        true,
      ),
    );
    await waitFor(() => expect(screen.getAllByRole('combobox', { name: 'Өөр AI загвараар…' })[0]).toBeEnabled());
    await userEvent.selectOptions(screen.getAllByRole('combobox', { name: 'Өөр AI загвараар…' })[0], 'openai:gpt-4o-mini');
    await waitFor(() => expect(fetch.mock.calls.some(([u]) => String(u).includes('/answers?model=openai%3Agpt-4o-mini'))).toBe(true));
  });

  it('shows a question’s pictures and documents', async () => {
    const files = [
      { id: 'f1', name: 'cat.png', mime: 'image/png', size: 4 },
      { id: 'f2', name: 'plan.md', mime: 'text/markdown', size: 6 },
    ];
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ ...kept, messages: [{ ...question, files }, answer] }));
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    expect(await screen.findByRole('img', { name: 'cat.png' })).toHaveAttribute('src', '/api/v1/conversations/c1/files/f1');
    expect(screen.getByRole('link', { name: 'plan.md' })).toHaveAttribute('download', 'plan.md');
  });

  it('picks up an answer still being written when the conversation is opened', async () => {
    const question = { id: 'q1', parent_id: null, role: 'user', content: 'Сайн уу', tools: [], created_at: '' };
    let answered = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.endsWith('/live')) {
        answered = true;
        return sse(['tool', { tool: 'search' }], ['delta', { text: 'Сайн ' }], ['delta', { text: 'байна' }], ['answer', {}]);
      }
      const messages = answered ? [question, { id: 'a1', parent_id: 'q1', role: 'assistant', content: 'Сайн байна', tools: [], created_at: '' }] : [question];
      return json({ ...kept, messages });
    });
    renderWith(<Chat id={kept.id} onStarted={() => undefined} />);
    expect(await screen.findByText('Сайн байна')).toBeInTheDocument();
  });

  it("draws a connector's interface in the sandboxed artifact frame", async () => {
    const messages = [
      { id: 'q1', parent_id: null, role: 'user', content: 'Цаг агаар?', tools: [], created_at: '' },
      {
        id: 'a1',
        parent_id: 'q1',
        role: 'assistant',
        content: 'Нартай',
        tools: [],
        created_at: '',
        widgets: [{ connector: 'Weather', uri: 'ui://weather/today', html: '<b>☀</b>' }],
      },
    ];
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => json({ ...kept, messages }));
    renderWith(<Chat id={kept.id} onStarted={() => undefined} />);
    const frame = await screen.findByTitle('Холболт: Weather');
    expect(frame.tagName).toBe('IFRAME');
    expect(frame).toHaveAttribute('sandbox', 'allow-scripts');
    expect(frame).toHaveAttribute('src', '/artifact');
  });

  it('starts a temporary chat when asked', async () => {
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async (input) => (String(input).endsWith('/conversations') ? json({ ...kept, expires_at: '2026-12-21T00:00:00Z' }, 201) : sse()));
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.click(screen.getByRole('button', { name: /^Түр чат/ }));
    expect(screen.getByText(/24 цагийн дараа/)).toBeInTheDocument();
    await userEvent.type(screen.getByRole('textbox'), 'нууц{Enter}');
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    const created = fetch.mock.calls.find(([u]) => String(u).endsWith('/conversations'));
    expect(JSON.parse(String(created?.[1]?.body))).toEqual({ temporary: true });
  });

  it('moves between versions of an answer', async () => {
    const other = { ...answer, id: 'a2', content: 'Хоёр дахь хариулт' };
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      json({
        id: 'c1',
        title: 't',
        pinned: false,
        created_at: '',
        updated_at: '',
        messages: [question, answer, other],
      }),
    );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    expect(await screen.findByText('Хоёр дахь хариулт')).toBeInTheDocument();
    expect(screen.getByText('2/2')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Өмнөх хувилбар' }));
    expect(await screen.findByText('байна')).toBeInTheDocument();
  });

  it('shows raw HTML in an answer as text, never as markup', async () => {
    const hostile = {
      ...answer,
      content: 'hi <img src=x onerror="alert(1)"> there',
    };
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      json({
        id: 'c1',
        title: 't',
        pinned: false,
        created_at: '',
        updated_at: '',
        messages: [question, hostile],
      }),
    );
    const { container } = renderWith(<Chat id="c1" onStarted={() => undefined} />);
    await screen.findByText(/hi/);
    expect(container.querySelector('img[src="x"]')).toBeNull();
  });

  it('writes an answer only into the conversation it is of', async () => {
    let tell: (event: string, data: unknown) => void = () => {};
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (init?.method === 'POST') {
        const body = new ReadableStream<Uint8Array>({
          start(c) {
            tell = (event, data) => c.enqueue(new TextEncoder().encode(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`));
          },
        });
        return new Response(body, { status: 200 });
      }
      if (url.endsWith('/live')) return new Response(null, { status: 204 });
      return json({ ...kept, id: url.slice(-2), messages: [question, answer] });
    });
    const Two = () => {
      const [id, setId] = useState('c1');
      return (
        <>
          <button onClick={() => setId('c2')}>other</button>
          <Chat id={id} onStarted={() => {}} />
        </>
      );
    };
    renderWith(<Two />);
    await userEvent.type(await screen.findByRole('textbox'), 'Нөгөө{Enter}');
    tell('delta', { text: 'нэгдүгээрт' });
    expect(await screen.findByText('нэгдүгээрт')).toBeInTheDocument();
    await userEvent.click(screen.getByText('other'));
    await screen.findByText('байна');
    tell('delta', { text: 'нэгдүгээрт' });
    tell('error', { code: 'x', message: 'x' });
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByText(/нэгдүгээрт/)).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('gives back a question that was not taken', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (_, init) => (init?.method === 'POST' ? json({}, 503) : json([])));
    renderWith(<Chat id={null} onStarted={() => {}} />);
    await userEvent.type(screen.getByRole('textbox'), 'Асуулт{Enter}');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByRole('textbox')).toHaveValue('Асуулт');
  });

  const asked = { id: 'q1', parent_id: null, role: 'user', content: 'Сайн уу', tools: [], created_at: '' };
  const confirmation = (left: number) => ({
    id: 'p1',
    tool: 'c_mail__send',
    connector: 'Mail',
    args: { to: 'a@example.mn', copies: 2 },
    expires_at: new Date(Date.parse('2020-01-01T00:00:00Z') + left).toISOString(),
  });
  const waiting = (left: number) =>
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (init?.method !== 'POST') return json({ ...kept, messages: [] });
      if (url.endsWith('/conversations')) return json(kept, 201);
      return sse(
        ['question', { question: asked, title: 'x' }],
        ['answer', { answer: { ...answer, parent_id: 'q1', created_at: '2020-01-01T00:00:00Z' }, title: 'x', confirm: confirmation(left) }],
      );
    });

  it('shows all a connector’s call would send before it is allowed', async () => {
    const fetch = waiting(120_000);
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.type(screen.getByRole('textbox'), 'илгээ{Enter}');
    expect(await screen.findByText('a@example.mn')).toBeInTheDocument();
    expect(screen.getByText('copies')).toBeInTheDocument();
    expect(screen.getByText(/Mail: send/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Зөвшөөрөх' }));
    await waitFor(() =>
      expect(JSON.parse(String(fetch.mock.calls.filter(([, i]) => i?.method === 'POST').at(-1)?.[1]?.body)).confirm).toEqual(confirmation(120_000)),
    );
  });

  it('takes the button away when the time to allow has passed', async () => {
    waiting(0);
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.type(screen.getByRole('textbox'), 'илгээ{Enter}');
    expect(await screen.findByText(/хугацаа дууссан/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Зөвшөөрөх' })).not.toBeInTheDocument();
  });

  it('follows an answer whose stream was cut off', async () => {
    let done = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/live')) {
        done = true;
        return sse(['delta', { text: 'байна' }], ['answer', {}]);
      }
      if (url.endsWith('/conversations')) return json(kept, 201);
      if (init?.method === 'POST') return sse(['question', { question: asked, title: 'x' }], ['delta', { text: 'бай' }]);
      return json({ ...kept, messages: done ? [asked, { ...answer, parent_id: 'q1' }] : [asked] });
    });
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.type(screen.getByRole('textbox'), 'Сайн уу{Enter}');
    expect(await screen.findByRole('button', { name: 'Дахин хариулах' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('keeps an answer that was stopped out of sight until it is whole', async () => {
    let done = false;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/live')) {
        done = true;
        return sse(['delta', { text: 'байна' }], ['answer', {}]);
      }
      if (url.endsWith('/conversations')) return json(kept, 201);
      if (init?.method !== 'POST') return json({ ...kept, messages: done ? [asked, { ...answer, parent_id: 'q1' }] : [asked] });
      const body = new ReadableStream<Uint8Array>({
        start(c) {
          c.enqueue(new TextEncoder().encode(`event: question\ndata: ${JSON.stringify({ question: asked, title: 'x' })}\n\n`));
          init.signal?.addEventListener('abort', () => c.error(new DOMException('stopped', 'AbortError')));
        },
      });
      return new Response(body, { status: 200 });
    });
    renderWith(<Chat id={null} onStarted={() => undefined} />);
    await userEvent.type(screen.getByRole('textbox'), 'Сайн уу{Enter}');
    await screen.findByText('Сайн уу');
    await userEvent.click(screen.getByRole('button', { name: 'Зогсоох' }));
    expect(await screen.findByRole('button', { name: 'Дахин хариулах' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('offers to ask again a question that was left without an answer', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) =>
      String(input).endsWith('/live') ? new Response(null, { status: 204 }) : json({ ...kept, messages: [asked] }),
    );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('Хариулт хараахан ирээгүй');
    expect(screen.getByRole('button', { name: 'Дахин оролдох' })).toBeInTheDocument();
  });

  it('keeps a question’s files when it is edited', async () => {
    const files = [{ id: 'f1', name: 'plan.md', mime: 'text/markdown', size: 6 }];
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (_, init) =>
      init?.method === 'POST'
        ? json({}, 503)
        : json({
            ...kept,
            messages: [
              { ...asked, files },
              { ...answer, parent_id: 'q1' },
            ],
          }),
    );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    await userEvent.click(await screen.findByRole('button', { name: 'Засах' }));
    expect(screen.getByRole('link', { name: 'plan.md' })).toBeInTheDocument();
    await userEvent.type(screen.getAllByRole('textbox')[0], '!{Enter}');
    await waitFor(() => expect(fetch.mock.calls.some(([, i]) => i?.method === 'POST')).toBe(true));
    const body = JSON.parse(String(fetch.mock.calls.find(([, i]) => i?.method === 'POST')?.[1]?.body));
    expect(body).toMatchObject({ text: 'Сайн уу!', files_of: 'q1' });
  });

  it('does not offer to answer a confirmation again', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () =>
      json({
        ...kept,
        messages: [
          { ...asked, content: '' },
          { ...answer, parent_id: 'q1' },
        ],
      }),
    );
    renderWith(<Chat id="c1" onStarted={() => undefined} />);
    expect(await screen.findByText('✓')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Дахин хариулах' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Засах' })).not.toBeInTheDocument();
  });
});
