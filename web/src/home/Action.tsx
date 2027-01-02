import { useEffect, useId, useRef, useState, type PointerEvent, type ReactNode } from 'react';
import { Link, useLocation } from 'react-router';
import { createPortal } from 'react-dom';
import { atom, useAtom, useAtomValue, useSetAtom } from 'jotai';
import { atomWithStorage } from 'jotai/utils';
import { useT } from '../lib/i18n';
import { useWide } from '../shell/Header';
import { Icon } from '../shell/icons';
import { saidAtom, type Deed } from './page';

/** PULL is how far the ear is pulled before the panel goes that way. */
const PULL = 40;

/** slotAtom is the place in Action for what a page has there besides its lists; moreAtom is how many parts of the page use it. */
const slotAtom = atom<HTMLElement | null>(null);
const moreAtom = atom(0);

/** InAction puts its children in the Action of this page, under the lists (page.ts): a day, people, a figure. */
export function InAction({ children }: { children: ReactNode }) {
  const slot = useAtomValue(slotAtom);
  const count = useSetAtom(moreAtom);
  useEffect(() => {
    count((n) => n + 1);
    return () => count((n) => n - 1);
  }, [count]);
  return slot && createPortal(children, slot);
}

/** staysAtom is the person's choice in the settings that Action is always out where the page can make way for it. */
export const staysAtom = atomWithStorage('nexus.action-stays', false);

/** calledAtom is the page on which the person brought Action out; seenAtom is what waited on each page when they put it away, and how much of it; putAtom is the page on which they put away the one that stays. */
const calledAtom = atom<string | null>(null);
const putAtom = atom<string | null>(null);
const seenAtom = atom<Record<string, Record<string, number>>>({});
const nameOf = (one: Deed) => one.href ?? one.text.replace(/\d+/g, '');
const amount = (one: Deed) => Number(/\d+/.exec(one.text)?.[0] ?? 0);

/**
 * Action is the panel at the right of a page: what waits for the person there,
 * and what they can do there. Each page has its own (page.ts). Its ear, pressed
 * or pulled, brings it out and puts it away. Beside the assistant it is out
 * every time one comes to the home page (on a phone, where it would lie over
 * the field, only its ear is). On the platform it is one shape with the frame
 * round the page, and comes out by itself when something waits on the page that
 * was not there when it was put away. Who has chosen so in the settings has it
 * out on every page; put away, it is so until the next page.
 */
export function Action() {
  const t = useT();
  const id = useId();
  const { key, pathname } = useLocation();
  const roomy = useWide('(min-width: 48rem)');
  // With less room it would lie over the page: there only the count on the ear says that something waits.
  const beside = useWide('(min-width: 80rem)');
  const stays = useAtomValue(staysAtom) && beside;
  const out = stays || (pathname === '/' && roomy);
  const [here, setHere] = useState(out);
  useEffect(() => setHere(out), [key, out]);

  const parts = Object.values(useAtomValue(saidAtom));
  const todo = parts.flatMap((p) => p.todo);
  const deeds = parts.flatMap((p) => p.deeds);
  const setSlot = useSetAtom(slotAtom);
  const more = useAtomValue(moreAtom);

  const talks = pathname === '/' || pathname.startsWith('/c/');
  const [called, setCalled] = useAtom(calledAtom);
  const [all, setAll] = useAtom(seenAtom);
  const seen = all[pathname];
  const [put, setPut] = useAtom(putAtom);
  const fresh = todo.some((one) => amount(one) > (seen?.[nameOf(one)] ?? -1));
  const open = talks ? here : called === pathname || (stays ? put !== pathname : beside && fresh);
  const setOpen = (to: boolean) => {
    if (talks) return setHere(to);
    setCalled(to ? pathname : null);
    setPut(to ? null : pathname);
    if (!to) setAll({ ...all, [pathname]: Object.fromEntries(todo.map((one) => [nameOf(one), amount(one)])) });
  };
  // Another page has another Action: what was called out does not stay for it.
  useEffect(() => {
    setCalled(null);
    setPut(null);
  }, [pathname, beside, stays, setCalled, setPut]);

  // The ear follows the finger; a press without a pull turns the panel.
  const box = useRef<HTMLElement>(null);
  const from = useRef<number | null>(null);
  const pulled = useRef(false);
  const [by, setBy] = useState<number | null>(null);
  const pull = (e: PointerEvent) => {
    if (from.current === null) return;
    const moved = e.clientX - from.current;
    if (!pulled.current && Math.abs(moved) < 6) return;
    pulled.current = true;
    const width = box.current!.offsetWidth;
    setBy(open ? Math.min(Math.max(moved, 0), width) : Math.max(Math.min(moved, 0), -width));
  };
  const drop = (e: PointerEvent) => {
    if (from.current === null) return;
    const moved = e.clientX - from.current;
    from.current = null;
    setBy(null);
    if (pulled.current && Math.abs(moved) > PULL) setOpen(moved < 0);
  };

  const covers = () => {
    const page = box.current!.parentElement!.querySelector('main')!;
    const ends = page.getBoundingClientRect().right - parseFloat(getComputedStyle(page).paddingRight || '0');
    return ends > box.current!.getBoundingClientRect().left + 1;
  };

  // Where the page cannot make way the panel lies over the field, so a press on the page puts it away.
  useEffect(() => {
    if (!open) return;
    const page = box.current!.parentElement!.querySelector('main');
    const away = () => covers() && setOpen(false);
    page?.addEventListener('pointerdown', away);
    return () => page?.removeEventListener('pointerdown', away);
  });

  const list = (title: string, items: Deed[], waits?: boolean) =>
    items.length > 0 && (
      <section data-waits={waits || undefined}>
        <h3>{title}</h3>
        <ul className="action-deeds">
          {items.map((one) => {
            const inside = (
              <>
                <Icon name={one.icon} />
                <span>{one.text}</span>
              </>
            );
            // What it opens lies on the page, so where the panel covers the page it goes first.
            const press = () => {
              if (covers()) setOpen(false);
              one.onPress?.();
            };
            return (
              <li key={one.icon + one.text}>
                {one.href ? (
                  <Link to={one.href}>{inside}</Link>
                ) : (
                  <button type="button" onClick={press}>
                    {inside}
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      </section>
    );

  return (
    <aside
      ref={box}
      className="action"
      aria-label={t('home.action')}
      data-open={open || undefined}
      data-pulled={by !== null || undefined}
      style={by === null ? undefined : { translate: `calc(var(--away) * ${open ? 0 : 1} + ${by}px)` }}
      onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}
    >
      <button
        type="button"
        className="action-ear"
        aria-expanded={open}
        aria-controls={id}
        aria-label={todo.length > 0 ? `${t('home.action')}: ${todo.length}` : t('home.action')}
        title={t('home.action')}
        onPointerDown={(e) => {
          from.current = e.clientX;
          pulled.current = false;
          e.currentTarget.setPointerCapture?.(e.pointerId);
        }}
        onPointerMove={pull}
        onPointerUp={drop}
        onPointerCancel={drop}
        onClick={() => !pulled.current && setOpen(!open)}
      >
        <Icon name="back" />
        <span>{t('home.action')}</span>
        {todo.length > 0 && <b>{todo.length}</b>}
      </button>
      <div id={id} className="action-box" inert={!open}>
        <h2>{t('home.action')}</h2>
        {list(t('gerege.todo'), todo, true)}
        {todo.length === 0 && !(more && deeds.length === 0) && (
          <p className="action-none">
            <Icon name="check" />
            {t(deeds.length > 0 ? 'shell.nothing' : 'home.noDeeds')}
          </p>
        )}
        {/* What already waits is not offered a second time. */}
        {list(
          t('home.deeds'),
          deeds.filter((d) => !todo.some((one) => nameOf(one) === nameOf(d))),
        )}
        <div ref={setSlot} className="action-more" />
      </div>
    </aside>
  );
}
