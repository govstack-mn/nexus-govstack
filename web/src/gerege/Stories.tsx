import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { useT } from '../lib/i18n';
import { Launch } from '../apps/Apps';
import { titled } from '../apps/known';
import type { Entry } from '../apps/store';
import { Icon } from '../shell/icons';
import { Person } from './Person';

/** Stories are the systems one can open, as a row of tall cards to push along; the first card adds another. */
export function Stories({ name, apps, add }: { name: string; apps: Entry[]; add: boolean }) {
  const t = useT();
  const row = useRef<HTMLUListElement>(null);
  const [more, setMore] = useState({ before: false, after: false });
  useEffect(() => {
    const list = row.current;
    if (!list) return;
    const look = () => setMore({ before: list.scrollLeft > 4, after: list.scrollLeft + list.clientWidth < list.scrollWidth - 4 });
    look();
    list.addEventListener('scroll', look, { passive: true });
    window.addEventListener('resize', look);
    return () => {
      list.removeEventListener('scroll', look);
      window.removeEventListener('resize', look);
    };
  }, [apps.length, add]);
  const push = (by: number) => row.current?.scrollBy({ left: by * row.current.clientWidth * 0.8 });
  return (
    <div className="gerege-stories" role="group" aria-label={t('home.systems')}>
      <ul ref={row}>
        {add && (
          <li data-add>
            <Person name={name} />
            <i aria-hidden>
              <Icon name="plus" />
            </i>
            <Link to="/blocks" className="gerege-open">
              {t('gerege.add')}
            </Link>
          </li>
        )}
        {apps.map((a) => {
          const { title, icon } = titled(a, t);
          return (
            <li key={a.store + a.id} title={a.description || undefined}>
              <span aria-hidden className="gerege-sign">
                <Icon name={icon ?? 'apps'} />
              </span>
              <Icon name={icon ?? 'apps'} className="gerege-shade" />
              <Launch app={a} className="gerege-open">
                {title}
              </Launch>
            </li>
          );
        })}
      </ul>
      {more.before && (
        <button type="button" data-to="before" aria-label={t('gerege.before')} onClick={() => push(-1)}>
          <Icon name="back" />
        </button>
      )}
      {more.after && (
        <button type="button" data-to="after" aria-label={t('gerege.after')} onClick={() => push(1)}>
          <Icon name="next" />
        </button>
      )}
    </div>
  );
}
