import { useEffect, useRef } from 'react';
import type { MouseEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { atomWithStorage } from 'jotai/utils';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { isHere, usePlaces } from '../shell/Menu';

/** tuckedAtom is whether the menu is folded away in this design: at first it is, and its places stand in the head. */
export const tuckedAtom = atomWithStorage('nexus.menu.tucked', true);

/**
 * Tabs are the places side by side, a line under the open one: in the middle of
 * the head while the menu is folded away, and under the head on a phone. The
 * settings are in the person's menu and are left out.
 */
export function Tabs({ me }: { me: Me }) {
  const t = useT();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const groups = usePlaces(me);
  const places = (groups.length > 1 ? groups.slice(0, -1) : groups).flat();
  const here = places.find((p) => isHere(p, pathname));
  // Where they do not all fit, the open one is in sight.
  const row = useRef<HTMLElement>(null);
  useEffect(() => {
    const at = row.current?.querySelector<HTMLElement>('[aria-current]');
    if (at) row.current!.scrollLeft = at.offsetLeft - (row.current!.clientWidth - at.offsetWidth) / 2;
  }, [here?.href]);
  const open = (href: string) => (e: MouseEvent) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(href);
  };
  return (
    <nav ref={row} className="gerege-bar" aria-label={t('shell.places')}>
      {places.map((p) => (
        <a key={p.href} href={p.href} title={p.label} aria-current={p === here ? 'page' : undefined} onClick={open(p.href)}>
          {p.icon}
          <span>{p.label}</span>
        </a>
      ))}
    </nav>
  );
}
