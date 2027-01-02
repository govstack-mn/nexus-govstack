import type { KeyboardEvent, MouseEvent } from 'react';
import { useNavigate } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { useFound, type Hit } from './hits';

/** MOST is how many stand under the field; more letters leave fewer. */
const MOST = 7;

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
