import { useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { Link, useLocation } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Me, StoreApp } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { Account } from './Account';
import { Icon } from './icons';
import type { IconName } from './icons';
import { Mark } from './Mark';

/**
 * Header is over every page of the platform, and is the head that every site
 * has (backend/pkg/blocksdk/look/head.css): the sign and the name on the left,
 * the workspace (team) and the person on the right. The places are beside the
 * page (Places); on a phone they and the workspace are behind the menu button.
 * The language is chosen on the front page (auth/SignIn).
 */
export function Header(props: { me: Me; onSignOut: () => void; wide: boolean; open: boolean; onMenu: () => void; team: ReactNode }) {
  const { me, onSignOut, wide, open, onMenu, team } = props;
  const t = useT();
  const platform = usePlatform();
  return (
    <header className="look-header relative z-40 flex h-16 shrink-0 items-center gap-2 bg-card px-4 shadow-[0_1px_4px_rgb(23_24_28/14%)] sm:gap-3 sm:px-6">
      {!wide && (
        <button
          type="button"
          data-menu
          aria-label={t('shell.menu')}
          aria-expanded={open}
          className="-ml-2.5 grid size-11 shrink-0 place-content-center rounded-full hover:bg-muted"
          onClick={onMenu}
        >
          <Icon name={open ? 'close' : 'menu'} className="size-7" />
        </button>
      )}
      <Link
        to={platform.home}
        className="flex min-w-0 items-center gap-2.5 font-head text-[1.0625rem] font-extrabold tracking-tight sm:gap-3 sm:text-[1.1875rem]"
      >
        <Mark />
        <span className="truncate">{platform.name}</span>
      </Link>
      <span className="flex-1" />
      {wide && team}
      <Account me={me} onSignOut={onSignOut} />
    </header>
  );
}

/**
 * Places are where one can go on this platform, on a blue panel: beside the
 * page on a wide screen, in the menu on a phone. slim leaves only the pictures,
 * where an app needs the room.
 */
export function Places({ me, slim = false }: { me: Me; slim?: boolean }) {
  const t = useT();
  const platform = usePlatform();
  const { pathname } = useLocation();
  const shape = `flex min-h-11 items-center gap-3 rounded-pin font-semibold ${slim ? 'justify-center px-2.5' : 'px-3'}`;
  const inside = (icon: IconName, text: string) => (
    <>
      <Icon name={icon} />
      <span className={slim ? 'sr-only' : 'min-w-0 truncate'}>{text}</span>
    </>
  );
  // within are the other addresses of the same place: a conversation is the assistant's.
  const to = (path: string, icon: IconName, text: string, within?: string) => {
    const here = pathname === path || (!!within && pathname.startsWith(within));
    return (
      <Link
        key={path}
        to={path}
        title={slim ? text : undefined}
        aria-current={here ? 'page' : undefined}
        className={`${shape} ${here ? 'bg-white text-deep' : 'hover:bg-white/15'}`}
      >
        {inside(icon, text)}
      </Link>
    );
  };
  return (
    <nav aria-label={t('shell.places')} className="places flex flex-col gap-1 rounded-card bg-primary p-2.5 text-white">
      {platform.has('assistant') && (
        <>
          {to('/', 'home', t('home.title'))}
          {to('/chat', 'chat', t('shell.assistant'), '/c/')}
        </>
      )}
      {platform.has('apps') && (
        <>
          {to('/blocks', 'blocks', t('shell.blocks'))}
          {to('/apps', 'apps', t('shell.apps'))}
          <Framed team={me.workspace_type === 'team'} link={to} />
        </>
      )}
      {platform.has('developer') && (
        <>
          {to('/keys', 'key', t('sandbox.title'))}
          {to('/developer', 'code', t('dev.title'))}
        </>
      )}
      {me.develops && to('/develop', 'compose', t('develop.title'), '/develop/')}
      <hr className="mx-3 my-1 border-white/25" />
      {to('/settings', 'sliders', t('settings.title'), '/settings/')}
      {me.administers && to('/admin', 'shield', t('shell.admin'))}
      {platform.docs && (
        <a href={platform.docs} title={slim ? t('shell.docs') : undefined} className={`${shape} hover:bg-white/15`}>
          {inside('note', t('shell.docs'))}
        </a>
      )}
    </nav>
  );
}

/** Framed are the apps a person has that open in a tab here, one after another. */
function Framed({ team, link }: { team: boolean; link: (path: string, icon: IconName, text: string) => ReactNode }) {
  const mine = useQuery({ queryKey: ['apps', 'me'], queryFn: () => request<StoreApp[]>('GET', '/me/apps') });
  const theirs = useQuery({ queryKey: ['apps', 'workspace'], queryFn: () => request<StoreApp[]>('GET', '/catalog/apps'), enabled: team });
  return [mine.data, theirs.data]
    .flatMap((list) => (Array.isArray(list) ? list : []))
    .filter((a) => a.installed && a.enabled && a.manifest?.external?.launch_url && a.manifest.external.embed === 'iframe')
    .map((a) => link(`/apps/${encodeURIComponent(a.slug)}`, 'external', a.name));
}

/**
 * useMenu is whether the menu is open over the page: it closes with Escape and
 * a click beside it. A wide screen has no menu, its places are in the header.
 */
export function useMenu(at: string) {
  const [over, setOver] = useState(false);
  const wide = useWide();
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

/** The same width as in head.css. */
const WIDE = '(min-width: 64rem)';
function useWide() {
  const [wide, setWide] = useState(() => !!window.matchMedia?.(WIDE).matches);
  useEffect(() => {
    const media = window.matchMedia?.(WIDE);
    if (!media) return;
    const change = () => setWide(media.matches);
    media.addEventListener('change', change);
    return () => media.removeEventListener('change', change);
  }, []);
  return wide;
}
