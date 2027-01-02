import type { MouseEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { Icon } from '../shell/icons';
import { isHere, usePlaces } from '../shell/Menu';
import { WorkspaceSwitcher } from '../shell/Sidebar';
import { Person } from './Person';

/**
 * Places is the menu of this design: who one is and in which team, the places,
 * each with its round sign, and the settings at its foot. It lies on the ground
 * of the window. Folded away, its places stand in the head (Tabs).
 */
export function Places({ me, onFold }: { me: Me; onFold?: () => void }) {
  const t = useT();
  const platform = usePlatform();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const groups = usePlaces(me);
  const here = groups.flat().find((p) => isHere(p, pathname));
  const open = (href: string) => (e: MouseEvent) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(href);
  };
  return (
    <nav className="gerege-places" aria-label={t('shell.places')}>
      <div className="gerege-who">
        <Person name={me.name || me.email} />
        <div>
          <b title={me.name || me.email}>{me.name || me.email}</b>
          <WorkspaceSwitcher me={me} />
        </div>
      </div>
      {groups.map((places, i) => (
        <ul key={places[0]!.href} data-foot={(groups.length > 1 && i === groups.length - 1) || undefined}>
          {places.map((p) => (
            <li key={p.href}>
              <a href={p.href} aria-current={p === here ? 'page' : undefined} onClick={open(p.href)}>
                {p.icon}
                <span>{p.label}</span>
              </a>
            </li>
          ))}
        </ul>
      ))}
      {platform.docs && (
        <a href={platform.docs} target="_blank" rel="noreferrer">
          <Icon name="note" />
          <span>{t('shell.docs')}</span>
          <svg
            className="side-menu-away"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
          >
            <path d="M7 17 17 7M8 7h9v9" />
          </svg>
        </a>
      )}
      {onFold && (
        <button type="button" aria-expanded onClick={onFold}>
          <Icon name="back" />
          <span>{t('shell.fold')}</span>
        </button>
      )}
    </nav>
  );
}
