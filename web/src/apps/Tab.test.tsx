import { act, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, Route, Routes } from 'react-router';
import { Tab } from './Tab';
import { json, renderWith } from '../test/render';

afterEach(() => vi.restoreAllMocks());

const open = () =>
  renderWith(
    <Routes>
      <Route path="/apps/:slug" element={<Tab />} />
    </Routes>,
    '/apps/cal',
  );

describe('an app’s tab', () => {
  it('asks for consent first, then frames the app with its token in the fragment', async () => {
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (String(input).endsWith('/oauth-clients/scopes')) return json({ scopes: [{ name: 'openid', title: 'Sign in', title_mn: 'Нэвтрэх' }] });
      if (!JSON.parse(String(init?.body)).approve) return json({ error: 'consent_required', client_name: 'Calendar', scopes: ['openid', 'cal.read'] }, 403);
      return json({
        app_id: 'mn.cal',
        name: 'Calendar',
        launch_url: 'https://cal.other.mn/tab',
        origin: 'https://cal.other.mn',
        token: 'tok',
        isolation: 'enforce',
      });
    });
    open();
    expect(await screen.findByText('Нэвтрэх')).toBeInTheDocument();
    expect(screen.getByText('cal.read')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Зөвшөөрөх' }));
    const frame = (await screen.findByTitle('Calendar')) as HTMLIFrameElement;
    expect(fetch.mock.calls[0][0]).toBe('/api/v1/tabs/cal');
    expect(JSON.parse(String(fetch.mock.calls.at(-1)?.[1]?.body))).toEqual({ approve: true });
    expect(frame.src).toContain('#nexus_launch=tok');
    expect(frame.getAttribute('sandbox')).not.toContain('allow-top-navigation');
  });

  it('answers the frame it opened and nobody else', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      json({ app_id: 'mn.cal', name: 'Calendar', launch_url: 'https://cal.other.mn/tab', origin: 'https://cal.other.mn' }),
    );
    open();
    const frame = (await screen.findByTitle('Calendar')) as HTMLIFrameElement;
    const say = (origin: string, source: Window | null) =>
      act(() => {
        window.dispatchEvent(
          new MessageEvent('message', { origin, source, data: { nexus: 'app', v: 1, id: 'm1', method: 'setTitle', params: { title: 'Хуанли' } } }),
        );
      });
    await say('https://evil.example', frame.contentWindow);
    expect(screen.queryByText('Хуанли')).toBeNull();
    await say('https://cal.other.mn', frame.contentWindow);
    expect(await screen.findByText('Хуанли')).toBeInTheDocument();
  });

  it('gives an app at most one fresh launch token per half minute', async () => {
    const fetch = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation(async () =>
        json({ app_id: 'mn.cal', name: 'Calendar', launch_url: 'https://cal.other.mn/tab', origin: 'https://cal.other.mn', token: 'tok' }),
      );
    open();
    const frame = (await screen.findByTitle('Calendar')) as HTMLIFrameElement;
    const ask = (id: string) =>
      act(() => {
        window.dispatchEvent(
          new MessageEvent('message', {
            origin: 'https://cal.other.mn',
            source: frame.contentWindow,
            data: { nexus: 'app', v: 1, id, method: 'getLaunchToken', params: {} },
          }),
        );
      });
    for (let i = 0; i < 20; i++) await ask(`m${i}`);
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it('refuses an app on the deployment’s own site', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      json({ app_id: 'a', name: 'Own', launch_url: `${location.origin}/x`, origin: location.origin, isolation: 'enforce' }),
    );
    open();
    expect(await screen.findByRole('alert')).toHaveTextContent('нээж чадсангүй');
  });

  it('says an app that moved waits for an administrator', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(json({ code: 'launch_held', error: 'held' }, 403));
    open();
    expect(await screen.findByRole('alert')).toHaveTextContent('Админ зөвшөөрсний дараа');
  });

  it('leaves nothing of an app when another is opened', async () => {
    let late: (r: Response) => void = () => {};
    const app = (name: string) => json({ app_id: name, name, launch_url: `https://${name}.other.mn/`, origin: `https://${name}.other.mn` });
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
      String(input).endsWith('/cal') ? new Promise((done) => (late = done)) : Promise.resolve(app('mail')),
    );
    renderWith(
      <>
        <Link to="/apps/mail">next</Link>
        <Routes>
          <Route path="/apps/:slug" element={<Tab />} />
        </Routes>
      </>,
      '/apps/cal',
    );
    await userEvent.click(screen.getByText('next'));
    expect(await screen.findByTitle('mail')).toBeInTheDocument();
    await act(async () => late(app('cal')));
    expect(screen.getByTitle('mail')).toBeInTheDocument();
    expect(screen.queryByTitle('cal')).not.toBeInTheDocument();
  });
});
