import { useEffect, useId, useRef, useState, type PointerEvent } from 'react';
import { Link, useLocation } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { atom, useAtom } from 'jotai';
import type { Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { useStore } from '../apps/store';
import { useWide } from '../shell/Header';
import { Icon } from '../shell/icons';
import { useWorn } from '../look/wear';
import { Today } from '../gerege/Today';
import { useDeeds, useTodo, type Deed } from './todo';

/** PULL is how far the ear is pulled before the panel goes that way. */
const PULL = 40;

/** calledAtom is whether the person brought Action out on the platform; seenAtom is what waited when they put it away, by address, and how much of it. */
const calledAtom = atom(false);
const seenAtom = atom<Record<string, number>>({});
const amount = (one: Deed) => Number(/\d+/.exec(one.text)?.[0] ?? 0);

/**
 * Action is the panel at the right of every page: what waits for the person,
 * and what they can do from here. Its ear, pressed or pulled, brings it out and
 * puts it away. Beside the assistant it is out every time one comes to the home
 * page (on a phone, where it would lie over the field, only its ear is). On the
 * platform it is one shape with the frame round the page, and comes out by
 * itself when something waits that was not there when it was put away.
 */
export function Action({ me }: { me: Me }) {
  const t = useT();
  const id = useId();
  const platform = usePlatform();
  const { key, pathname } = useLocation();
  const roomy = useWide('(min-width: 48rem)');
  const out = pathname === '/' && roomy;
  const [here, setHere] = useState(out);
  useEffect(() => setHere(out), [key, out]);

  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const todo = useTodo(me, store.entries, members.data?.members ?? []);
  const deeds = useDeeds(me);

  const social = useWorn().look === 'gerege';
  const talks = pathname === '/' || pathname.startsWith('/c/');
  const [called, setCalled] = useAtom(calledAtom);
  const [seen, setSeen] = useAtom(seenAtom);
  // With less room it would lie over the page: there only the count on the ear says that something waits.
  const beside = useWide('(min-width: 80rem)');
  const fresh = todo.some((one) => !(one.href in seen) || amount(one) > seen[one.href]!);
  const open = talks ? here : called || (beside && fresh);
  const setOpen = (to: boolean) => {
    if (talks) return setHere(to);
    setCalled(to);
    if (!to) setSeen(Object.fromEntries(todo.map((one) => [one.href, amount(one)])));
  };
  // What is done and comes again is new.
  useEffect(() => {
    const left = Object.fromEntries(todo.filter((one) => one.href in seen).map((one) => [one.href, Math.min(seen[one.href]!, amount(one))]));
    if (JSON.stringify(left) !== JSON.stringify(seen)) setSeen(left);
  }, [todo, seen, setSeen]);
  useEffect(() => {
    if (!beside) setCalled(false);
  }, [key, beside, setCalled]);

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

  // Where the page cannot make way the panel lies over the field, so a press on the page puts it away.
  useEffect(() => {
    if (!open) return;
    const page = box.current!.parentElement!.querySelector('main');
    const away = () => {
      const ends = page!.getBoundingClientRect().right - parseFloat(getComputedStyle(page!).paddingRight);
      if (ends > box.current!.getBoundingClientRect().left + 1) setOpen(false);
    };
    page?.addEventListener('pointerdown', away);
    return () => page?.removeEventListener('pointerdown', away);
  });

  const list = (title: string, items: Deed[], waits?: boolean) =>
    items.length > 0 && (
      <section data-waits={waits || undefined}>
        <h3>{title}</h3>
        <ul className="action-deeds">
          {items.map((one) => (
            <li key={one.href}>
              <Link to={one.href}>
                <Icon name={one.icon} />
                <span>{one.text}</span>
              </Link>
            </li>
          ))}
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
        {todo.length === 0 && (
          <p className="action-none">
            <Icon name="check" />
            {t('shell.nothing')}
          </p>
        )}
        {/* What already waits is not offered a second time. */}
        {list(
          t('home.deeds'),
          deeds.filter((d) => !todo.some((one) => one.href === d.href)),
        )}
        {social && <Today me={me} />}
      </div>
    </aside>
  );
}
