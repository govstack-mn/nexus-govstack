import { useEffect, useRef, useState } from 'react';
import type { MouseEvent, ReactNode } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { finds } from '../lib/find';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { useWorn } from '../look/wear';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { useAttention } from '../connectors/Connectors';
import { settingsPath } from '../settings/path';
import { HeaderTwoTone } from '../parts/header/two-tone';
import type { HeaderItem, HeaderProps, HeaderResult } from '../parts/header/shared';
import { Icon } from './icons';
import { Mark } from './Mark';
import { isHere, useHome, usePlaces } from './Menu';
import { AiGlyph } from './AiMark';
import { Bar } from './Bar';
import { WorkspaceSwitcher } from './Sidebar';

/**
 * Header is the top edge of every page: the platform, its first page, and at the end the signs of the search, of
 * what needs the person and of the assistant, and the person by their full
 * name, whose menu has their teams too. ⌘, (Ctrl+, elsewhere) opens the settings, ⌘K the search. The language
 * is chosen on the front page (auth/SignIn). With onUnfold the menu of Social is folded away.
 */
export function Header({
  me,
  onSignOut,
  menu,
  onUnfold,
  beside,
}: {
  me: Me;
  onSignOut: () => void;
  menu?: { open: boolean; toggle: () => void };
  onUnfold?: () => void;
  /** The button of the assistant. */
  beside?: ReactNode;
}) {
  const t = useT();
  const navigate = useNavigate();
  const platform = usePlatform();
  const assistant = platform.has('assistant');
  const attention = useAttention();
  const [typed, setTyped] = useState('');
  const results = useResults(me, typed);
  const gerege = useWorn().look === 'gerege';
  const front = useHome(me);
  const { pathname } = useLocation();

  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || (e.key !== ',' && e.key !== 'k')) return;
      e.preventDefault();
      if (e.key === ',') return void navigate('/settings');
      const field = document.querySelector<HTMLElement>('header [role="search"] input');
      if (field) field.focus();
      else document.querySelector<HTMLElement>('header [data-find]')?.click();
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
      {(!menu || gerege) && (
        <a className="frame-brand" {...home}>
          <Mark className="size-10" />
          <span>{name}</span>
        </a>
      )}
      <a className="frame-home" {...to(front.label, front.href)} title={front.label} aria-current={isHere(front, pathname) ? 'page' : undefined}>
        {front.icon}
        <span>{front.label}</span>
        {!!front.badge && (
          <b title={front.badgeLabel}>
            {front.badge} <span className="sr-only">{front.badgeLabel}</span>
          </b>
        )}
      </a>
    </>
  );
  const shown = (found: Found[]): HeaderResult[] =>
    found.map(({ href, external, ...r }) =>
      external ? { ...r, href, onClick: (e) => (e.preventDefault(), window.open(href, '_blank', 'noopener')) } : { ...r, ...to(r.label, href) },
    );
  const parts: HeaderProps = {
    locale: 'mn',
    title: undefined,
    search: { placeholder: t('shell.find'), value: typed, onChange: setTyped, results: typed.trim() ? shown(results) : undefined, start: shown(results) },
    beside,
    notice: assistant
      ? {
          count: attention,
          label: t('shell.waiting'),
          emptyText: t('shell.nothing'),
          items: attention > 0 ? [{ ...to(t('home.attention', { n: String(attention) }), settingsPath('connectors')), icon: <Icon name="plug" /> }] : [],
        }
      : undefined,
    user: {
      name: me.name || me.email,
      items: [
        { ...to(t('shell.profile'), '/profile'), icon: <Icon name="user" /> },
        { ...to(t('settings.title'), '/settings'), icon: <Icon name="settings" /> },
        { label: t('shell.signout'), icon: <Icon name="logout" />, onClick: onSignOut },
      ],
      more: (close) => <WorkspaceSwitcher me={me} close={close} />,
    },
    labels: { search: t('shell.find'), found: t('shell.found'), more: t('shell.more'), noResult: t('shell.noResult'), noNotice: t('shell.nothing') },
  };
  if (gerege) return <HeaderTwoTone {...parts} before={before} />;
  return <Bar {...parts} before={before} />;
}

type Found = HeaderResult & { href: string; external?: boolean };

/** useResults are the places, systems and conversations the typed words are in; while nothing is typed, the places and the newest conversations. */
function useResults(me: Me, typed: string): Found[] {
  const t = useT();
  const platform = usePlatform();
  const places = [useHome(me), ...usePlaces(me).flat()];
  const store = useStore(me, platform.has('apps'));
  const asked = typed.trim();
  const talks = useQuery({
    queryKey: [...conversationsKey, ''],
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
    enabled: platform.has('assistant'),
  });
  const spots: Found[] = places.map((p) => ({ label: p.label, href: p.href, icon: p.icon, group: t('shell.places') }));
  const conversations: Found[] = (talks.data?.conversations ?? []).map((c) => ({
    label: c.title || t('shell.new'),
    href: `/c/${c.id}`,
    icon: <Icon name="chat" />,
    group: t('shell.recent'),
  }));
  if (!asked) return [...spots, ...conversations.slice(0, 3)];
  const said = (one: Found) => finds(asked, one.label);
  return [
    ...spots.filter(said),
    ...(platform.has('assistant') && finds(asked, t('shell.assistant'))
      ? [{ label: t('shell.assistant'), href: '/chat', icon: <AiGlyph />, group: t('shell.places') }]
      : []),
    ...(platform.docs && finds(asked, t('shell.docs'))
      ? [{ label: t('shell.docs'), href: platform.docs, external: true, icon: <Icon name="note" />, group: t('shell.places') }]
      : []),
    ...store.entries
      .filter(opens)
      .filter((a) => a.manifest!.external!.embed !== 'iframe')
      .map((a) => ({ a, ...titled(a, t) }))
      .filter(({ a, title }) => finds(asked, title, a.name, a.description))
      .map(({ a, title, icon }) => ({
        label: title,
        value: t('home.system'),
        href: a.manifest!.external!.launch_url!,
        external: true,
        icon: <Icon name={icon ?? 'blocks'} />,
        group: t('shell.systems'),
      })),
    ...conversations.filter(said).map((c) => ({ ...c, value: t('home.talk') })),
  ];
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
