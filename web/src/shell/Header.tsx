import { useEffect, useRef, useState } from 'react';
import type { MouseEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { useWorn } from '../look/wear';
import { HeaderTwoTone } from '../parts/header/two-tone';
import type { HeaderItem, HeaderProps } from '../parts/header/shared';
import { Icon } from './icons';
import { Mark } from './Mark';
import { isHere, useWork } from './Menu';
import { Bar } from './Bar';
import { useNotices } from './notices';
import { WorkspaceSwitcher } from './Sidebar';

/**
 * Header is the top edge of every page: the platform, whose logo leads home to
 * the assistant, the sign of the platform that leads to its home, and at the end
 * the bell and the person by their full name, whose menu has their teams too.
 * ⌘, (Ctrl+, elsewhere) opens the settings, ⌘K the field to search and ask in.
 * The language is chosen on the front page (auth/SignIn). With onUnfold the
 * menu of Social is folded away.
 */
export function Header({
  me,
  onSignOut,
  menu,
  onUnfold,
}: {
  me: Me;
  onSignOut: () => void;
  menu?: { open: boolean; toggle: () => void };
  onUnfold?: () => void;
}) {
  const t = useT();
  const navigate = useNavigate();
  const platform = usePlatform();
  const gerege = useWorn().look === 'gerege';
  const work = useWork(me);
  const { pathname } = useLocation();
  // Every page but the assistant's is the platform's.
  const talks = pathname === platform.home || pathname.startsWith('/c/');

  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || (e.key !== ',' && e.key !== 'k')) return;
      e.preventDefault();
      if (e.key === ',') return void navigate('/settings');
      const field = document.querySelector<HTMLElement>('[data-ask]');
      if (field) field.focus();
      else void navigate('/', { state: { focus: true } });
    };
    document.addEventListener('keydown', keys);
    return () => document.removeEventListener('keydown', keys);
  }, [navigate]);

  /** A link of this platform, which a plain click opens without loading the page anew. */
  const to = (label: string, href: string): HeaderItem => ({
    label,
    href,
    onClick: (e: MouseEvent) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      e.preventDefault();
      navigate(href);
    },
  });
  const notice = useNotices(to);
  const { label: name, ...home } = to(platform.name, platform.home);

  const before = (
    <>
      {menu && (
        <button type="button" data-menu aria-label={t('shell.menu')} aria-expanded={menu.open} className="frame-open" onClick={menu.toggle}>
          <Icon name={menu.open ? 'close' : 'menu'} />
        </button>
      )}
      {onUnfold && (
        <button type="button" aria-label={t('shell.unfold')} title={t('shell.unfold')} aria-expanded={false} className="frame-open" onClick={onUnfold}>
          <Icon name="menu" />
        </button>
      )}
      <a className="frame-brand" {...home} title={t('shell.assistant')} aria-current={pathname === platform.home ? 'page' : undefined}>
        <Mark className="size-10" />
        <span>
          {name}
          <small>{t('shell.assistant')}</small>
        </span>
      </a>
      <a className="frame-home" {...to(work.label, work.href)} aria-current={isHere(work, pathname) ? 'page' : talks ? undefined : 'true'}>
        {work.icon}
        <span>{work.label}</span>
        {!!work.badge && (
          <b title={work.badgeLabel}>
            {work.badge} <span className="sr-only">{work.badgeLabel}</span>
          </b>
        )}
      </a>
    </>
  );
  const parts: HeaderProps = {
    locale: 'mn',
    title: undefined,
    notice,
    user: {
      name: me.name || me.email,
      items: [
        { ...to(t('shell.profile'), '/profile'), icon: <Icon name="user" /> },
        { ...to(t('settings.title'), '/settings'), icon: <Icon name="settings" /> },
        { label: t('shell.signout'), icon: <Icon name="logout" />, onClick: onSignOut },
      ],
      more: (close) => <WorkspaceSwitcher me={me} close={close} />,
    },
    labels: { noNotice: t('shell.nothing') },
  };
  if (gerege) return <HeaderTwoTone {...parts} before={before} />;
  return <Bar {...parts} before={before} />;
}

/**
 * useMenu is whether the menu is open over the page on a phone: it closes with
 * Escape and a click beside it. A wide screen has its menu beside the page.
 */
export function useMenu(at: string) {
  const [over, setOver] = useState(false);
  const wide = useWide('(min-width: 64rem)');
  const box = useRef<HTMLElement>(null);
  useEffect(() => setOver(false), [at]);
  useEffect(() => {
    if (!over || wide) return;
    box.current?.querySelector<HTMLElement>('a, button, select')?.focus();
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      setOver(false);
      document.querySelector<HTMLElement>('[data-menu]')?.focus();
    };
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  }, [over, wide]);
  return {
    box,
    wide,
    open: over && !wide,
    toggle: () => setOver((o) => !o),
    close: () => setOver(false),
  };
}

/** useWide follows a media query. */
export function useWide(query: string) {
  const [wide, setWide] = useState(() => !!window.matchMedia?.(query).matches);
  useEffect(() => {
    const media = window.matchMedia?.(query);
    if (!media) return;
    const change = () => setWide(media.matches);
    change();
    media.addEventListener('change', change);
    return () => media.removeEventListener('change', change);
  }, [query]);
  return wide;
}
