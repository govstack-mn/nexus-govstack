import { useEffect, useRef, useState } from 'react';
import { useSetAtom } from 'jotai';
import type { MouseEvent } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { finds } from '../lib/find';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { lookAtom, mains } from '../lib/theme';
import { useWorn } from '../look/wear';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { useAttention } from '../connectors/Connectors';
import { roleKey } from '../settings/Members';
import { settingsPath } from '../settings/path';
import { renews, share, usePlan } from '../settings/plan';
import { HeaderTwoTone } from '../parts/header/two-tone';
import type { HeaderItem, HeaderProps, HeaderResult } from '../parts/header/shared';
import { Icon } from './icons';
import { Mark } from './Mark';
import { Tabs } from '../gerege/Tabs';
import { usePlaces } from './Menu';
import { AiGlyph } from './AiMark';
import { Bar } from './Bar';

/**
 * Header is the top edge of every page: the platform, which leads home, the team one is in and the way to another, a
 * search over the places, the systems and the conversations, what needs the
 * person, and the person. ⌘, (Ctrl+, elsewhere) opens the settings, ⌘K goes to the search. The
 * language is chosen on the front page (auth/SignIn). With onUnfold the menu of Social is folded away: its places stand here.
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
  const assistant = platform.has('assistant');
  const attention = useAttention();
  const [typed, setTyped] = useState('');
  const results = useResults(me, typed);
  const used = useUsed(assistant);
  const { look } = useWorn();
  const gerege = look === 'gerege';
  const setOwn = useSetAtom(lookAtom);

  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || (e.key !== ',' && e.key !== 'k')) return;
      const field = document.querySelector<HTMLElement>('.frame-head [role="search"] input');
      if (e.key === 'k' && !field?.checkVisibility?.()) return;
      e.preventDefault();
      if (e.key === 'k') field!.focus();
      else navigate('/settings');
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
  const role = t(roleKey[me.is_root ? 'owner' : me.is_admin ? 'admin' : 'member']);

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
      {onUnfold && (
        <>
          <Tabs me={me} />
          <i aria-hidden className="gerege-even" />
        </>
      )}
    </>
  );
  const shown = (found: Found[]): HeaderResult[] =>
    found.map(({ href, external, ...r }) =>
      external ? { ...r, href, onClick: (e) => (e.preventDefault(), window.open(href, '_blank', 'noopener')) } : { ...r, ...to(r.label, href) },
    );
  const parts: HeaderProps = {
    locale: 'mn',
    title: undefined,
    search: { placeholder: t('shell.find'), value: typed, onChange: setTyped, results: typed.trim() ? shown(results) : undefined },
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
      note: me.email,
      items: [
        ...(used ? [{ ...to(used.words, settingsPath('usage')), icon: <Icon name="gauge" /> }] : []),
        { ...to(t('settings.title'), '/settings'), icon: <Icon name="settings" /> },
        ...mains
          .filter((one) => one !== look)
          .map((one) => ({ label: t('shell.toLook', { name: t(`settings.design.${one}`) }), icon: <Icon name="palette" />, onClick: () => setOwn(one) })),
        { label: t('shell.signout'), icon: <Icon name="logout" />, onClick: onSignOut },
      ],
    },
    labels: { search: t('shell.find'), found: t('shell.found'), more: t('shell.more'), noResult: t('shell.noResult'), noNotice: t('shell.nothing') },
  };
  if (gerege) return <HeaderTwoTone {...parts} before={before} />;
  return <Bar me={me} {...parts} search={{ ...parts.search, start: shown(results) }} before={before} role={role} used={used?.part} />;
}

/** useUsed is this month's AI use in the workspace, in words and in percent. */
function useUsed(enabled: boolean): { words: string; part: number | null } | undefined {
  const t = useT();
  const ai = usePlan(enabled).data?.limits?.find((l) => l.metric === 'ai_calls');
  if (!ai) return undefined;
  const part = share(ai);
  return {
    part,
    words: part === null ? t('usage.aiCount', { n: String(ai.used) }) : `${t('usage.aiShare', { n: String(part) })}. ${t('usage.renews', { date: renews() })}`,
  };
}

type Found = HeaderResult & { href: string; external?: boolean };

/** useResults are the places, systems and conversations the typed words are in; while nothing is typed, the places and the newest conversations. */
function useResults(me: Me, typed: string): Found[] {
  const t = useT();
  const platform = usePlatform();
  const places = usePlaces(me).flat();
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
