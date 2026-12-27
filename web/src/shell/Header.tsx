import { useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { Link, NavLink } from 'react-router';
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
 * has (backend/pkg/blocksdk/look/head.css): the sign, the name and the places in
 * words on the left, the workspace (team) and the person on the right. On a
 * phone the places and the workspace are behind the menu button instead. The
 * language is chosen on the front page (auth/SignIn).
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
      {wide && <Places me={me} wide />}
      <span className="flex-1" />
      {wide && team}
      <Account me={me} onSignOut={onSignOut} />
    </header>
  );
}

const row = 'flex w-full items-center gap-3 rounded-pin px-3 py-2.5 font-semibold hover:bg-muted';
const word = 'flex min-h-10 items-center rounded-pin px-2 text-[0.9375rem] font-semibold whitespace-nowrap hover:bg-muted xl:px-3';

/** Places are where one can go on this platform: words in the header (wide), or rows that the menu begins with. */
export function Places({ me, wide = false }: { me: Me; wide?: boolean }) {
  const t = useT();
  const platform = usePlatform();
  const shape = wide ? word : row;
  const to = (path: string, icon: IconName, text: string) => (
    <NavLink key={path} to={path} end className={({ isActive }) => `${shape} ${isActive ? 'bg-accent text-link' : 'text-ink'}`}>
      {!wide && <Icon name={icon} className="size-[18px]" />}
      <span className="min-w-0 truncate">{text}</span>
    </NavLink>
  );
  return (
    <nav aria-label={t('shell.places')} className={wide ? 'ml-1 flex shrink-0 gap-1' : undefined}>
      {platform.has('assistant') && to('/', 'chat', t('shell.assistant'))}
      {platform.has('apps') && (
        <>
          {to('/apps', 'apps', t('shell.apps'))}
          {to('/blocks', 'blocks', t('shell.blocks'))}
          {/* There may be many, and the row has no room for them: they are opened from the apps. */}
          {!wide && <Framed team={me.workspace_type === 'team'} link={to} />}
        </>
      )}
      {platform.has('developer') && (
        <>
          {to('/keys', 'key', t('sandbox.title'))}
          {to('/developer', 'code', t('dev.title'))}
        </>
      )}
      {platform.docs && (
        <a href={platform.docs} className={`${shape} text-ink`}>
          {!wide && <Icon name="note" className="size-[18px]" />}
          {t('shell.docs')}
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
