import { Suspense, lazy, useEffect, useRef } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { atom, useAtom } from 'jotai';
import { atomWithStorage } from 'jotai/utils';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { Loading } from '../ui';
import { AiGlyph, AiMark } from './AiMark';
import { Icon } from './icons';
import { Conversations } from './Sidebar';

const Chat = lazy(() => import('../chat/Chat').then((m) => ({ default: m.Chat })));

/** besideAtom is whether the person has the panel on the right open. */
export const besideAtom = atomWithStorage('nexus.beside', false);

/** wholeAtom is whether the panel has grown over the page, as far as the menu. */
export const wholeAtom = atom(false);

/** What is said there, kept from page to page until the window is closed or the team changes. */
const talkAtom = atom<{ workspace: string; id: string | null }>({ workspace: '', id: null });

/** BesideButton opens and closes the panel. A phone has no room for one: there it opens the assistant on the whole screen. */
export function BesideButton({ whole }: { whole: boolean }) {
  const t = useT();
  const navigate = useNavigate();
  const [open, setOpen] = useAtom(besideAtom);
  return (
    <div className="frame-ai">
      <button
        type="button"
        data-beside
        aria-label={t('shell.assistant')}
        title={t('shell.assistant')}
        aria-expanded={whole ? undefined : open}
        onClick={() => (whole ? navigate('/chat') : setOpen(!open))}
      >
        <AiGlyph className="size-6" />
        <span aria-hidden>{t('shell.assistant')}</span>
      </button>
    </div>
  );
}

/**
 * Beside is the panel on the right of a page: the assistant, to ask without
 * leaving what one is doing. A wide screen makes room for it, a smaller one has
 * it over the page. It grows over the whole page, with the earlier
 * conversations beside it, and shrinks back.
 */
export function Beside({ me }: { me: Me }) {
  const t = useT();
  const [, setOpen] = useAtom(besideAtom);
  const [whole, setWhole] = useAtom(wholeAtom);
  const [talk, setTalk] = useAtom(talkAtom);
  const { pathname } = useLocation();
  const box = useRef<HTMLElement>(null);
  const id = talk.workspace === me.workspace_id ? talk.id : null;
  const keep = (next: string | null) => setTalk({ workspace: me.workspace_id, id: next });
  const close = () => {
    setOpen(false);
    document.querySelector<HTMLElement>('[data-beside]')?.focus();
  };
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || !box.current?.contains(document.activeElement)) return;
      if (whole) return setWhole(false);
      setOpen(false);
      document.querySelector<HTMLElement>('[data-beside]')?.focus();
    };
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  }, [setOpen, whole, setWhole]);
  // Another page is to be seen, and the next time the panel opens small.
  useEffect(() => () => setWhole(false), [pathname, setWhole]);
  // Where the page begins, which is where the menu ends.
  useEffect(() => {
    const page = document.querySelector<HTMLElement>('.frame-page');
    if (!page) return;
    const observer = new ResizeObserver(() => {
      const body = box.current?.parentElement;
      if (body) box.current!.style.setProperty('--page-from', `${page.getBoundingClientRect().left - body.getBoundingClientRect().left}px`);
    });
    observer.observe(page);
    return () => observer.disconnect();
  }, []);
  return (
    <aside ref={box} className="frame-beside" data-whole={whole || undefined} aria-label={t('shell.assistant')}>
      <header>
        <AiMark className="size-9" />
        <h2>{t('shell.assistant')}</h2>
        {id && !whole && (
          <button type="button" aria-label={t('shell.new')} title={t('shell.new')} onClick={() => keep(null)}>
            <Icon name="plus" />
          </button>
        )}
        <button
          type="button"
          aria-label={t(whole ? 'beside.shrink' : 'beside.grow')}
          title={t(whole ? 'beside.shrink' : 'beside.grow')}
          onClick={() => setWhole(!whole)}
        >
          <Icon name={whole ? 'shrink' : 'grow'} />
        </button>
        <button type="button" aria-label={t('beside.close')} title={t('beside.close')} onClick={close}>
          <Icon name="close" />
        </button>
      </header>
      <div className="flex min-h-0 flex-1">
        {whole && (
          <div className="frame-beside-talks">
            <Conversations current={id} onOpen={keep} />
          </div>
        )}
        <div className="min-w-0 flex-1">
          <Suspense fallback={<Loading className="p-6" />}>
            <Chat id={id} onStarted={keep} />
          </Suspense>
        </div>
      </div>
    </aside>
  );
}
