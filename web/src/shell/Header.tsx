import { useEffect, useRef, useState } from 'react';
import { useAtom } from 'jotai';
import type { MouseEvent } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { finds } from '../lib/find';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { beforeAtom, lookAtom } from '../lib/theme';
import { useWorn } from '../look/wear';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { useAttention } from '../connectors/Connectors';
import { roleKey } from '../settings/Members';
import { settingsPath } from '../settings/path';
import { renews, share, usePlan } from '../settings/plan';
import { HeaderTwoTone } from '../parts/header/two-tone';
import type { HeaderItem, HeaderResult } from '../parts/header/shared';
import { Icon } from './icons';
import { Mark } from './Mark';
import { usePlaces } from './Menu';
import { WorkspaceSwitcher } from './Sidebar';

/**
 * Header is the top edge of every page: the platform, which leads home, the team one is in and the way to another, a
 * search over the places, the systems and the conversations, what needs the
 * person, and the person. ⌘, (Ctrl+, elsewhere) opens the settings, ⌘K goes to the search. The
 * language is chosen on the front page (auth/SignIn).
 */
export function Header({ me, onSignOut, menu }: { me: Me; onSignOut: () => void; menu?: { open: boolean; toggle: () => void } }) {
  const t = useT();
  const navigate = useNavigate();
  const platform = usePlatform();
  const assistant = platform.has('assistant');
  const attention = useAttention();
  const [typed, setTyped] = useState('');
  const results = useResults(me, typed);
  const used = useUsed(assistant);
  const team = me.workspace_type === 'team';
  const gerege = useWorn().look === 'gerege';
  const change = useChange(gerege);

  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey || (e.key !== ',' && e.key !== 'k')) return;
      const field = document.querySelector<HTMLElement>('.frame-head [role="search"] input');
      if (e.key === 'k' && !field?.checkVisibility?.()) return;
      e.preventDefault();
      if (e.key === 'k') field!.focus();
      else navigate(settingsPath('general'));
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

  return (
    <HeaderTwoTone
      locale="mn"
      before={
        <>
          {menu && (
            <button type="button" data-menu aria-label={t('shell.menu')} aria-expanded={menu.open} className="frame-open" onClick={menu.toggle}>
              <Icon name={menu.open ? 'close' : 'menu'} />
            </button>
          )}
          {(!menu || gerege) && (
            <a className="frame-brand" {...home}>
              <Mark className="size-10" />
              <span>{name}</span>
            </a>
          )}
        </>
      }
      title={gerege ? undefined : <WorkspaceSwitcher me={me} />}
      note={gerege ? undefined : team ? t('home.role', { role }) : t('home.ownNote')}
      search={{
        placeholder: t('shell.find'),
        value: typed,
        onChange: setTyped,
        results: results?.map(({ href, external, ...r }) =>
          external ? { ...r, href, onClick: (e) => (e.preventDefault(), window.open(href, '_blank', 'noopener')) } : { ...r, ...to(r.label, href) },
        ),
      }}
      notice={
        assistant
          ? {
              count: attention,
              label: t('shell.waiting'),
              emptyText: t('shell.nothing'),
              items: attention > 0 ? [to(t('home.attention', { n: String(attention) }), settingsPath('connectors'))] : [],
            }
          : undefined
      }
      user={{
        name: me.name || me.email,
        note: me.email,
        items: [
          ...(used ? [to(used, settingsPath('usage'))] : []),
          ...(assistant ? [to(t('shell.connectors'), settingsPath('connectors'))] : []),
          to(t('settings.title'), settingsPath('general')),
          { label: t(gerege ? 'shell.fromGerege' : 'shell.toGerege'), onClick: change },
          ...(me.administers ? [to(t('shell.admin'), '/admin')] : []),
          { label: t('shell.signout'), onClick: onSignOut },
        ],
      }}
      action={assistant ? { ...to(t('shell.new'), '/chat'), short: t('shell.newShort'), icon: <Icon name="plus" /> } : undefined}
      labels={{ search: t('shell.find'), found: t('shell.found'), more: t('shell.more'), noResult: t('shell.noResult'), noNotice: t('shell.nothing') }}
    />
  );
}

/** useChange goes to the Gerege design, and from it back to the one before. */
function useChange(gerege: boolean) {
  const platforms = usePlatform().look;
  const [own, setOwn] = useAtom(lookAtom);
  const [before, setBefore] = useAtom(beforeAtom);
  return () => {
    if (!gerege) {
      setBefore(own);
      setOwn('gerege');
    } else if (before === 'gerege' || (!before && platforms === 'gerege')) setOwn('bold');
    else setOwn(before);
  };
}

/** useUsed is this month's AI use in the workspace, in words. */
function useUsed(enabled: boolean): string {
  const t = useT();
  const ai = usePlan(enabled).data?.limits?.find((l) => l.metric === 'ai_calls');
  if (!ai) return '';
  const part = share(ai);
  return part === null ? t('usage.aiCount', { n: String(ai.used) }) : `${t('usage.aiShare', { n: String(part) })}. ${t('usage.renews', { date: renews() })}`;
}

type Found = HeaderResult & { href: string; external?: boolean };

/** useResults are the places, systems and conversations the typed words are in; undefined while nothing is typed. */
function useResults(me: Me, typed: string): Found[] | undefined {
  const t = useT();
  const platform = usePlatform();
  const places = usePlaces(me).flat();
  const store = useStore(me, platform.has('apps'));
  const asked = typed.trim();
  const talks = useQuery({
    queryKey: [...conversationsKey, ''],
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
    enabled: platform.has('assistant') && asked !== '',
  });
  if (!asked) return undefined;
  return [
    ...places.filter((p) => finds(asked, p.label)).map((p) => ({ label: p.label, href: p.href, external: p.href === platform.docs })),
    ...store.entries
      .filter(opens)
      .filter((a) => a.manifest!.external!.embed !== 'iframe')
      .filter((a) => finds(asked, titled(a, t).title, a.name, a.description))
      .map((a) => ({ label: titled(a, t).title, value: t('home.system'), href: a.manifest!.external!.launch_url!, external: true })),
    ...(talks.data?.conversations ?? [])
      .filter((c) => finds(asked, c.title))
      .map((c) => ({ label: c.title || t('shell.new'), value: t('home.talk'), href: `/c/${c.id}` })),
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
