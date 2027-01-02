import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { App } from '../App';
import { request } from './api';
import { json, renderWith } from '../test/render';

const screenIs = (size: 'wide' | 'phone') =>
  vi.stubGlobal('matchMedia', (query: string) => ({
    // A wide one is 64rem wide.
    matches: size === 'wide' && ['(min-width: 64rem)', '(min-width: 48rem)'].includes(query),
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
beforeEach(() => screenIs('phone'));
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const me = {
  id: '1',
  name: 'Дорж',
  email: 'd@example.mn',
  workspace_id: 'w',
  workspace_name: 'w',
  workspace_type: 'personal',
  is_admin: true,
  administers: false,
};

function serve(platform: object, signedIn = true) {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const path = String(input);
    if (path.endsWith('/auth/sso/config')) return Promise.resolve(json({ enabled: true, start_url: '/start', local_login: false, ...platform }));
    if (path.endsWith('/me')) return Promise.resolve(signedIn ? json(me) : json({ code: 'unauthenticated' }, 401));
    if (path.endsWith('/sandbox-keys'))
      return Promise.resolve(json({ url: 'https://sandbox.example.mn', blocks: [{ id: 'messaging', available: true, keys: [] }] }));
    return Promise.resolve(json([]));
  });
}

describe('a platform for one thing', () => {
  it('has its own name and opens at its only place', async () => {
    window.history.replaceState(null, '', '/');
    serve({ name: 'Хөгжүүлэгч', places: ['developer'], docs_url: '/docs/' });
    renderWith(<App />);
    expect(await screen.findByRole('heading', { name: 'Туршилтын түлхүүр' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Цэс' }));
    expect(screen.getByRole('link', { name: 'Баримт' })).toHaveAttribute('href', '/docs/');
    expect(screen.getByRole('link', { name: 'Үйлчилгээ' })).toHaveAttribute('href', '/blocks');
    expect(screen.queryByRole('link', { name: 'AI туслах' })).not.toBeInTheDocument();
    await waitFor(() => expect(document.title).toBe('Хөгжүүлэгч'));
  });

  it('has the search, the bell with what is not read yet, and the assistant before the person, whatever it is for', async () => {
    serve({ name: 'Хөгжүүлэгч', places: ['developer'] });
    const others = vi.mocked(globalThis.fetch).getMockImplementation()!;
    let unread = 1;
    vi.mocked(globalThis.fetch).mockImplementation((input, init) => {
      const path = String(input);
      if (path.endsWith('/unread-count')) return Promise.resolve(json({ unread }));
      if (path.endsWith('/notifications/n1/read')) return ((unread = 0), Promise.resolve(new Response(null, { status: 204 })));
      if (path.includes('/me/notifications?'))
        return Promise.resolve(json({ items: [{ id: 'n1', title: 'Түлхүүр бэлэн', link: '/developer', read_at: null }] }));
      return others(input, init);
    });
    renderWith(<App />, '/keys');
    const bell = await screen.findByRole('button', { name: '1 анхаарах зүйл' });
    const signs = within(bell.closest('header')!)
      .getAllByRole('button')
      .map((b) => b.getAttribute('aria-label') ?? b.textContent);
    expect(signs.slice(-4)).toEqual(['Систем, яриа хайх', '1 анхаарах зүйл', 'AI туслах', expect.stringContaining(me.name)]);
    await userEvent.click(bell);
    await userEvent.click(await screen.findByRole('link', { name: 'Түлхүүр бэлэн' }));
    expect(await screen.findByRole('heading', { name: 'Миний бүртгэсэн апп' })).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Анхаарах зүйл алга' })).toBeInTheDocument();
  });

  it('is where developers register their apps', async () => {
    serve({ name: 'Хөгжүүлэгч', places: ['developer'] });
    renderWith(<App />, '/developer');
    expect(await screen.findByRole('heading', { name: 'Миний бүртгэсэн апп' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Шинэ апп бүртгэх' })).toBeInTheDocument();
  });

  it('leaves developers out of the other platforms', async () => {
    serve({ places: ['apps'] });
    renderWith(<App />, '/developer');
    expect(await screen.findByRole('heading', { name: 'Аппууд' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Цэс' }));
    expect(screen.getByRole('link', { name: 'Үйлчилгээ' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Хөгжүүлэлт' })).not.toBeInTheDocument();
  });

  it('says on its front page what it is for', async () => {
    serve({ name: 'Хөгжүүлэгч', places: ['developer'], docs_url: '/docs/' }, false);
    renderWith(<App />);
    expect(await screen.findByText('Апп-аа бүртгүүлж, блокуудыг турших түлхүүрээ эндээс авна.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Баримт' })).toHaveAttribute('href', '/docs/');
  });

  it('has every place in the menu, which closes with Escape and a click beside it', async () => {
    serve({ places: ['assistant', 'apps'] });
    renderWith(<App />, '/apps');
    await screen.findByRole('heading', { name: 'Аппууд' });
    const button = screen.getByRole('button', { name: 'Цэс' });
    expect(button).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('link', { name: 'AI туслах' })).not.toBeInTheDocument();
    await userEvent.click(button);
    expect(button).toHaveAttribute('aria-expanded', 'true');
    expect(screen.queryByRole('link', { name: 'AI туслах' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Үйлчилгээ' })).toHaveAttribute('aria-current', 'page');
    await userEvent.keyboard('{Escape}');
    expect(button).toHaveAttribute('aria-expanded', 'false');
    expect(button).toHaveFocus();
    await userEvent.click(button);
    await userEvent.click(screen.getByRole('button', { name: 'Цэсийг хаах' }));
    expect(button).toHaveAttribute('aria-expanded', 'false');
  });

  it('has the places beside the page on a wide screen, and no menu button', async () => {
    screenIs('wide');
    serve({ places: ['assistant', 'apps'], docs_url: '/docs/' });
    renderWith(<App />, '/apps');
    await screen.findByRole('heading', { name: 'Аппууд' });
    const head = within(screen.getAllByRole('banner')[0]!);
    const places = within(screen.getByRole('navigation', { name: 'Хэсгүүд' }));
    expect(places.getAllByRole('link').map((a) => a.textContent?.trim())).toEqual(['Нүүр', 'Самбар', 'Үйлчилгээ', 'Тохиргоо', 'Баримт']);
    expect(places.getByRole('link', { name: 'Үйлчилгээ' })).toHaveAttribute('aria-current', 'page');
    expect(places.getByRole('link', { name: 'Баримт' })).toHaveAttribute('target', '_blank');
    expect(places.getByRole('link', { name: 'Нүүр' })).toHaveAttribute('href', '/');
    expect(head.queryByRole('link', { name: 'Нүүр' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Цэс' })).not.toBeInTheDocument();
  });

  it('has the assistant beside a page when asked for, and not beside its own', async () => {
    screenIs('wide');
    serve({ places: ['assistant', 'apps'] });
    const { unmount } = renderWith(<App />, '/apps');
    const button = await screen.findByRole('button', { name: 'AI туслах' });
    expect(button).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(button);
    const panel = within(screen.getByRole('complementary', { name: 'AI туслах' }));
    expect(await panel.findByText('Юугаар туслах вэ?')).toBeInTheDocument();
    await userEvent.click(panel.getByRole('button', { name: 'Томруулах' }));
    expect(panel.getByRole('button', { name: 'Шинэ яриа' })).toBeInTheDocument();
    await userEvent.click(panel.getByRole('button', { name: 'Агшаах' }));
    expect(panel.queryByRole('button', { name: 'Шинэ яриа' })).toBeNull();
    await userEvent.click(panel.getByRole('button', { name: 'Хажуугийн самбарыг хаах' }));
    expect(screen.queryByRole('complementary', { name: 'AI туслах' })).toBeNull();
    expect(button).toHaveFocus();
    await userEvent.click(button);
    unmount();
    renderWith(<App />, '/chat');
    expect(await screen.findByText('Юугаар туслах вэ?')).toBeInTheDocument();
    expect(screen.queryByRole('complementary', { name: 'AI туслах' })).toBeNull();
    localStorage.clear();
  });

  it('has the assistant on the whole screen of a phone, from the header', async () => {
    serve({ places: ['assistant', 'apps'] });
    renderWith(<App />, '/apps');
    await userEvent.click(await screen.findByRole('button', { name: 'AI туслах' }));
    expect(await screen.findByText('Юугаар туслах вэ?')).toBeInTheDocument();
    expect(screen.queryByRole('complementary', { name: 'AI туслах' })).toBeNull();
  });

  it('switches the language on the front page, and only there', async () => {
    serve({ places: ['apps'] }, false);
    const front = renderWith(<App />);
    await userEvent.click(await screen.findByRole('button', { name: 'English' }));
    expect(await screen.findByRole('heading', { name: 'Welcome' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'English' })).toHaveAttribute('aria-pressed', 'true');
    await userEvent.click(screen.getByRole('button', { name: 'Монгол' }));
    front.unmount();
    serve({ places: ['apps'] });
    renderWith(<App />, '/apps');
    await screen.findByRole('heading', { name: 'Аппууд' });
    expect(screen.queryByRole('button', { name: 'English' })).not.toBeInTheDocument();
  });

  it('asks somebody who is signed in to sign in again when that is wanted', async () => {
    window.history.replaceState(null, '', '/login?again=1&next=%2Foauth2%2Fauth');
    serve({});
    renderWith(<App />, '/login');
    expect(await screen.findByRole('heading', { level: 1 })).toBeInTheDocument();
    window.history.replaceState(null, '', '/');
  });

  it('says that it does not work, and does not ask for a sign-in, when the server fails', async () => {
    serve({});
    const fetches = vi.mocked(globalThis.fetch).getMockImplementation()!;
    let broken = true;
    vi.mocked(globalThis.fetch).mockImplementation((input, init) =>
      broken && String(input).endsWith('/me') ? Promise.resolve(json({}, 503)) : fetches(input, init),
    );
    renderWith(<App />, '/apps');
    const retry = await screen.findByRole('button', { name: 'Дахин оролдох' }, { timeout: 8000 });
    broken = false;
    await userEvent.click(retry);
    expect(await screen.findByRole('heading', { name: 'Аппууд' })).toBeInTheDocument();
  }, 10_000);

  it('goes to the sign-in when the session ends', async () => {
    serve({});
    renderWith(<App />, '/apps');
    await screen.findByRole('heading', { name: 'Аппууд' });
    vi.mocked(globalThis.fetch).mockImplementation((input) =>
      Promise.resolve(String(input).endsWith('/auth/sso/config') ? json({ enabled: true, start_url: '/start', local_login: false }) : json({}, 401)),
    );
    await expect(request('GET', '/things')).rejects.toMatchObject({ code: 'signed_out' });
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Аппууд' })).not.toBeInTheDocument());
  });
});
