import { useNavigate, useLocation } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { atomWithStorage } from 'jotai/utils';
import type { ReactNode } from 'react';
import type { Me, StoreApp } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { SideMenuNest } from '../parts/side-menu/nest';
import type { MenuItem } from '../parts/side-menu/shared';
import { Icon, type IconName } from './icons';
import { Mark } from './Mark';

/** foldedAtom is whether the person keeps the menu folded in, with only its pictures. */
export const foldedAtom = atomWithStorage('nexus.menu.folded', false);

/** A place, and the other addresses that belong to it: a conversation is the assistant's. */
type Spot = MenuItem & { within?: string };

/** usePlaces are where one can go on this platform; what belongs together is one group. */
export function usePlaces(me: Me): Spot[][] {
  const t = useT();
  const platform = usePlatform();
  const framed = useFramed(me.workspace_type === 'team', platform.has('apps'));
  const to = (href: string, icon: IconName, label: string, within?: string): Spot => ({ href, label, within, icon: <Icon name={icon} /> });
  return [
    platform.has('assistant') ? [to('/', 'home', t('home.title')), to('/chat', 'chat', t('shell.assistant'), '/c/')] : [],
    platform.has('apps')
      ? [
          to('/blocks', 'blocks', t('shell.blocks')),
          to('/apps', 'apps', t('shell.apps')),
          ...framed.map((a) => to(`/apps/${encodeURIComponent(a.slug)}`, 'external', a.name)),
        ]
      : [],
    [
      ...(platform.has('developer') ? [to('/keys', 'key', t('sandbox.title')), to('/developer', 'code', t('dev.title'))] : []),
      ...(me.develops ? [to('/develop', 'compose', t('develop.title'), '/develop/')] : []),
    ],
    [
      to('/settings', 'sliders', t('settings.title'), '/settings/'),
      ...(me.administers ? [to('/admin', 'shield', t('shell.admin'))] : []),
      ...(platform.docs ? [to(platform.docs, 'note', t('shell.docs'))] : []),
    ],
  ].filter((group) => group.length > 0);
}

/**
 * Menu is the places of the platform on a blue case, and with children the page
 * lies in the same case: the open place and its page are one light shape. A bare
 * one leaves out the platform's name, which the header has.
 */
export function Menu({
  me,
  bare,
  folded,
  onFolded,
  children,
}: {
  me: Me;
  bare?: boolean;
  folded?: boolean;
  onFolded?: (folded: boolean) => void;
  children?: ReactNode;
}) {
  const t = useT();
  const platform = usePlatform();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const places = usePlaces(me);
  const here = places.flat().find((p) => p.href === pathname || (p.within && pathname.startsWith(p.within)));
  return (
    <SideMenuNest
      brand={bare ? undefined : { name: platform.name, href: platform.home, logo: <Mark className="size-full" /> }}
      groups={places.map((items) => ({ items }))}
      current={here?.href ?? ''}
      onNavigate={(href) => (href.startsWith('/') && href !== platform.docs ? void navigate(href) : window.location.assign(href))}
      folded={folded ?? false}
      onFoldedChange={onFolded}
      labels={{ menu: t('shell.places'), fold: t('shell.fold'), unfold: t('shell.unfold'), folded: t('shell.fold'), unfolded: t('shell.unfold') }}
    >
      {children}
    </SideMenuNest>
  );
}

/** useFramed are the apps a person has that open in a tab here. */
function useFramed(team: boolean, enabled: boolean): StoreApp[] {
  const mine = useQuery({ queryKey: ['apps', 'me'], queryFn: () => request<StoreApp[]>('GET', '/me/apps'), enabled });
  const theirs = useQuery({ queryKey: ['apps', 'workspace'], queryFn: () => request<StoreApp[]>('GET', '/catalog/apps'), enabled: enabled && team });
  return [mine.data, theirs.data]
    .flatMap((list) => (Array.isArray(list) ? list : []))
    .filter((a) => a.installed && a.enabled && a.manifest?.external?.launch_url && a.manifest.external.embed === 'iframe')
    .filter((a, i, all) => all.findIndex((b) => b.slug === a.slug) === i);
}
