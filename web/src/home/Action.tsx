import { useEffect, useId, useRef, useState, type PointerEvent } from 'react';
import { Link, useLocation } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { useStore } from '../apps/store';
import { settingsPath } from '../settings/path';
import { useWide } from '../shell/Header';
import { Icon, type IconName } from '../shell/icons';
import { useTodo } from './todo';

type Deed = { href: string; icon: IconName; text: string };

/** PULL is how far the ear is pulled before the panel goes that way. */
const PULL = 40;

/**
 * Action is the panel that floats over the work from the right: what waits for
 * the person, and what they can do from here. It is out every time one comes to
 * the home page (on a phone, where it would lie over the field, only its ear
 * is), and its ear, pressed or pulled, brings it out and puts it away.
 */
export function Action({ me }: { me: Me }) {
  const t = useT();
  const id = useId();
  const platform = usePlatform();
  const { key, pathname } = useLocation();
  const roomy = useWide('(min-width: 48rem)');
  const out = pathname === '/' && roomy;
  const [open, setOpen] = useState(out);
  useEffect(() => setOpen(out), [key, out]);

  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const todo = useTodo(me, store.entries, members.data?.members ?? []);
  const deeds: Deed[] = [
    { href: '/blocks', icon: 'blocks', text: t('home.seeBlocks') },
    { href: settingsPath('connectors'), icon: 'plug', text: t('home.connect') },
    ...(team && me.is_admin ? [{ href: settingsPath('members'), icon: 'users' as const, text: t('home.inviteOne') }] : []),
  ];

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
    const away = () => parseFloat(getComputedStyle(page!).paddingRight) > box.current!.offsetWidth || setOpen(false);
    page?.addEventListener('pointerdown', away);
    return () => page?.removeEventListener('pointerdown', away);
  }, [open]);

  const list = (title: string, items: Deed[], waits?: boolean) =>
    items.length > 0 && (
      <section data-waits={waits || undefined}>
        <h3>{title}</h3>
        <ul>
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
        {/* What already waits is not offered a second time. */}
        {list(
          t('home.deeds'),
          deeds.filter((d) => !todo.some((one) => one.href === d.href)),
        )}
      </div>
    </aside>
  );
}
