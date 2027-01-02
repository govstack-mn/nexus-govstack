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
import { useWorkshop } from '../develop/Workshop';

/** foldedAtom is whether the person keeps the menu folded in, with only its pictures. */
export const foldedAtom = atomWithStorage('nexus.menu.folded', false);

/** A place, and the other addresses that belong to it: a conversation is the assistant's. One that ends in / stands for all under it. */
type Spot = MenuItem & { within?: string[] };

/** isHere is whether a place is the one that is open. */
export const isHere = (p: Spot, path: string) => p.href === path || !!p.within?.some((w) => path === w || (w.endsWith('/') && path.startsWith(w)));

/** useHome is the first page of the platform, at the head of the menu. */
export function useHome(_: Me): Spot {
  const t = useT();
  return { href: usePlatform().home, label: t('home.title'), icon: <Icon name="home" /> };
}

/** usePlaces are where one can go on this platform, the first page at the head; what belongs together is one group. The assistant is in the header. */
export function usePlaces(me: Me): Spot[][] {
  const t = useT();
  const platform = usePlatform();
  const front = useHome(me);
  const workshop = useWorkshop(me);
  const framed = useFramed(me.workspace_type === 'team', platform.has('apps'));
  const to = (href: string, icon: IconName, label: string, within?: string[]): Spot => ({ href, label, within, icon: <Icon name={icon} /> });
  return [
    [
      // A platform that begins with another place has no page of its own for it.
      ...(front.href === '/' ? [front] : []),
      ...(front.href === '/' && platform.has('assistant') ? [to('/board', 'gauge', t('board.title'))] : []),
      to('/blocks', 'blocks', t('shell.services'), ['/apps', '/access']),
      ...framed.map((a) => to(`/apps/${encodeURIComponent(a.slug)}`, 'external', a.name)),
    ],
    workshop.length > 0 ? [to(workshop[0]!.to, 'code', t('develop.title'), [...workshop.map((w) => w.to), '/develop/'])] : [],
    [to('/settings', 'settings', t('settings.title'), ['/settings/', '/account/', '/admin'])],
  ].filter((group) => group.length > 0);
}

/**
 * Menu is the places of the platform on a blue case, and with children the page
 * beside it, on the ground of the window. A bare one leaves out the platform's
 * name, which the header has.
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
  const here = places.flat().find((p) => isHere(p, pathname));
  return (
    <SideMenuNest
      brand={bare ? undefined : { name: platform.name, href: platform.home, logo: <Mark className="size-full" /> }}
      groups={places.map((items) => ({ items }))}
      current={here?.href ?? ''}
      onNavigate={(href) => void navigate(href)}
      out={platform.docs ? { href: platform.docs, label: t('shell.docs'), icon: <Icon name="note" /> } : undefined}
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
