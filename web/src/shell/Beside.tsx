import { Suspense, lazy, useEffect, useRef } from 'react';
import { Link } from 'react-router';
import { atom, useAtom } from 'jotai';
import { atomWithStorage } from 'jotai/utils';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { Loading } from '../ui';
import { AiGlyph, AiMark } from './AiMark';
import { Icon } from './icons';

const Chat = lazy(() => import('../chat/Chat').then((m) => ({ default: m.Chat })));

/** besideAtom is whether the person has the panel on the right open. */
export const besideAtom = atomWithStorage('nexus.beside', false);

/** What is said there, kept from page to page until the window is closed or the team changes. */
const talkAtom = atom<{ workspace: string; id: string | null }>({ workspace: '', id: null });

/** BesideButton opens and closes the panel. */
export function BesideButton() {
  const t = useT();
  const [open, setOpen] = useAtom(besideAtom);
  return (
    <div className="frame-ai">
      <button type="button" data-beside aria-label={t('shell.assistant')} title={t('shell.assistant')} aria-expanded={open} onClick={() => setOpen(!open)}>
        <AiGlyph className="size-6" />
      </button>
    </div>
  );
}

/**
 * Beside is the panel on the right of a page: the assistant, to ask without
 * leaving what one is doing. A wide screen makes room for it, a smaller one has
 * it over the page.
 */
export function Beside({ me }: { me: Me }) {
  const t = useT();
  const [, setOpen] = useAtom(besideAtom);
  const [talk, setTalk] = useAtom(talkAtom);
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
      setOpen(false);
      document.querySelector<HTMLElement>('[data-beside]')?.focus();
    };
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  }, [setOpen]);
  return (
    <aside ref={box} className="frame-beside" aria-label={t('shell.assistant')}>
      <header>
        <AiMark className="size-9" />
        <h2>{t('shell.assistant')}</h2>
        {id && (
          <button type="button" aria-label={t('shell.new')} title={t('shell.new')} onClick={() => keep(null)}>
            <Icon name="plus" />
          </button>
        )}
        <Link to={id ? `/c/${id}` : '/chat'} aria-label={t('beside.whole')} title={t('beside.whole')}>
          <Icon name="external" />
        </Link>
        <button type="button" aria-label={t('beside.close')} title={t('beside.close')} onClick={close}>
          <Icon name="close" />
        </button>
      </header>
      <div className="min-h-0 flex-1">
        <Suspense fallback={<Loading className="p-6" />}>
          <Chat id={id} onStarted={keep} />
        </Suspense>
      </div>
    </aside>
  );
}
