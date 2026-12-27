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
 * has (backend/pkg/blocksdk/look/head.css): the menu button, the sign and the
 * name on the left, the person on the right. The places are in the menu. The
 * language is chosen on the front page (auth/SignIn).
 */
export function Header({ me, onSignOut, open, onMenu }: { me: Me; onSignOut: () => void; open: boolean; onMenu: () => void }) {
  const t = useT();
  const platform = usePlatform();
  return (
    <header className="look-header relative z-40 flex h-16 shrink-0 items-center gap-2 bg-card px-4 shadow-[0_1px_4px_rgb(23_24_28/14%)] sm:gap-3 sm:px-6">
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
      <Link to={platform.home} className="flex min-w-0 items-center gap-2.5 font-head text-[1.0625rem] font-extrabold tracking-tight sm:gap-3 sm:text-[1.1875rem]">
        <Mark />
        <span className="truncate">{platform.name}</span>
      </Link>
      <span className="flex-1" />
      <Account me={me} onSignOut={onSignOut} />
    </header>
  );
}

const row = 'flex w-full items-center gap-3 rounded-pin px-3 py-2.5 font-semibold hover:bg-muted';
const place = ({ isActive }: { isActive: boolean }) => `${row} ${isActive ? 'bg-accent text-link' : 'text-ink'}`;

/** Places are where one can go on this platform: the menu begins with them. */
export function Places({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const to = (path: string, icon: IconName, text: string) => (
    <NavLink key={path} to={path} end className={place}>
      <Icon name={icon} className="size-[18px]" />
      <span className="min-w-0 truncate">{text}</span>
    </NavLink>
  );
  return (
    <nav aria-label={t('shell.places')}>
      {platform.has('assistant') && to('/', 'chat', t('shell.assistant'))}
      {platform.has('apps') && (
        <>
          {to('/apps', 'apps', t('shell.apps'))}
          {to('/blocks', 'blocks', t('shell.blocks'))}
          <Framed team={me.workspace_type === 'team'} link={to} />
        </>
      )}
      {platform.has('developer') && (
        <>
          {to('/keys', 'key', t('sandbox.title'))}
          {to('/developer', 'code', t('dev.title'))}
        </>
      )}
      {platform.docs && (
        <a href={platform.docs} className={`${row} text-ink`}>
          <Icon name="note" className="size-[18px]" />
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
 * useMenu is whether the menu is open. Over a page it closes with Escape and a
 * click beside it; where it stands beside the page (beside, on a wide screen)
 * it is open until the person folds it.
 */
export function useMenu(beside: boolean, at: string) {
  const [over, setOver] = useState(false);
  const [folded, setFolded] = useState(false);
  const wide = useWide() && beside;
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
    open: wide ? !folded : over,
    toggle: () => (wide ? setFolded((f) => !f) : setOver((o) => !o)),
    close: () => setOver(false),
  };
}

const WIDE = '(min-width: 48rem)';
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
