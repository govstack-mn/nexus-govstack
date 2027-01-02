import type { KeyboardEvent, MouseEvent, ReactNode } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { finds } from '../lib/find';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { useWork, usePlaces } from '../shell/Menu';
import { Icon } from '../shell/icons';

/** Hit is one thing that was found, and the way to it. */
export type Hit = { label: string; href: string; icon: ReactNode; group: string; external?: boolean };

/** MOST is how many stand under the field; more letters leave fewer. */
const MOST = 7;

/** useFound are the places, systems and conversations the typed words are in. */
export function useFound(me: Me, typed: string): Hit[] {
  const t = useT();
  const platform = usePlatform();
  const places = [useWork(me), ...usePlaces(me).flat()];
  const store = useStore(me, platform.has('apps'));
  const asked = typed.trim();
  const talks = useQuery({ queryKey: [...conversationsKey, ''], queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations') });
  if (!asked) return [];
  const said = (one: Hit) => finds(asked, one.label);
  return [
    ...places.map((p): Hit => ({ label: p.label, href: p.href, icon: p.icon, group: t('shell.places') })).filter(said),
    ...(platform.docs
      ? [{ label: t('shell.docs'), href: platform.docs, external: true, icon: <Icon name="note" />, group: t('shell.places') }].filter(said)
      : []),
    ...store.entries
      .filter(opens)
      .filter((a) => a.manifest!.external!.embed !== 'iframe')
      .map((a) => ({ a, ...titled(a, t) }))
      .filter(({ a, title }) => finds(asked, title, a.name, a.description))
      .map(({ a, title, icon }) => ({
        label: title,
        href: a.manifest!.external!.launch_url!,
        external: true,
        icon: <Icon name={icon ?? 'blocks'} />,
        group: t('shell.systems'),
      })),
    ...(talks.data?.conversations ?? [])
      .map((c): Hit => ({ label: c.title || t('shell.new'), href: `/c/${c.id}`, icon: <Icon name="chat" />, group: t('shell.recent') }))
      .filter(said),
  ];
}

/** Found is what stands under the field of the home page while something is typed. The arrows go from the field through it and back. */
export function Found({ me, typed }: { me: Me; typed: string }) {
  const t = useT();
  const navigate = useNavigate();
  const all = useFound(me, typed);
  if (!typed.trim()) return null;
  const hits = all.slice(0, MOST);
  const open = (hit: Hit) => (e: MouseEvent) => {
    if (hit.external || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(hit.href);
  };
  const walk = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const links = [...e.currentTarget.querySelectorAll('a')];
    const next = links.indexOf(document.activeElement as HTMLAnchorElement) + (e.key === 'ArrowDown' ? 1 : -1);
    if (next < 0) document.querySelector<HTMLElement>('[data-ask]')?.focus();
    else links[next]?.focus();
  };
  return (
    <div className="found" data-found onKeyDown={walk}>
      <p role="status" className="sr-only">
        {all.length ? t('shell.found', { count: String(all.length) }) : t('shell.noResult')}
      </p>
      <ul aria-label={t('home.found')}>
        {hits.map((hit) => (
          <li key={hit.href}>
            <a href={hit.href} {...(hit.external && { target: '_blank', rel: 'noreferrer' })} onClick={open(hit)}>
              {hit.icon}
              <span title={hit.label}>{hit.label}</span>
              <small>{hit.group}</small>
            </a>
          </li>
        ))}
      </ul>
      <p>{all.length > hits.length ? t('shell.more', { count: String(all.length - hits.length) }) : t(all.length ? 'home.enterAsks' : 'home.noneAsks')}</p>
    </div>
  );
}
