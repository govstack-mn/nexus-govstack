import type { ReactNode } from 'react';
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

/** useFound are the places, systems and conversations the typed words are in. A platform made from this one puts its own records before them. */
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
