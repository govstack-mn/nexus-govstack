import { Fragment, useRef } from 'react';
import type { ReactNode } from 'react';
import { initials, Press, useHeader } from '../parts/header/shared';
import type { HeaderProps } from '../parts/header/shared';
import { Icon } from './icons';
import './bar.css';

/**
 * Bar is the header in the blue of the menu. What one opens does as the open
 * place of the menu does: it turns light blue, runs out of the bar and is one
 * shape with its list. What is open and the keys are Dashmason's (useHeader).
 */
export function Bar(props: HeaderProps) {
  const bar = useRef<HTMLElement>(null);
  const header = useHeader(props, bar, { most: 0, small: true });
  const { labels, shown } = header;
  const { before, notice, user } = props;

  return (
    <header ref={bar} className="topbar">
      {before}
      {notice && (
        <div className="topbar-place topbar-notice" {...header.place('notice')}>
          <button
            type="button"
            data-opener
            className="topbar-piece"
            aria-label={notice.count || !notice.emptyText ? `${header.number(notice.count)} ${notice.label}` : notice.emptyText}
            aria-expanded={shown === 'notice'}
            aria-controls={shown === 'notice' ? header.panel('notice') : undefined}
            onClick={() => header.toggle('notice')}
          >
            <Icon name="bell" className="size-[22px]" />
            {notice.count > 0 && <b className="topbar-count">{notice.count > 99 ? '99+' : notice.count}</b>}
          </button>
          {shown === 'notice' && (
            <ul className="topbar-panel" data-panel id={header.panel('notice')} role="list" aria-label={notice.label}>
              {notice.items.map((item, index) => (
                <li key={index}>
                  <Press item={item} onPress={header.close} className="topbar-line">
                    {item.icon}
                    <span>{item.label}</span>
                  </Press>
                </li>
              ))}
              {!notice.items.length && (
                <li className="topbar-none">
                  <Icon name="check" />
                  {labels.noNotice}
                </li>
              )}
            </ul>
          )}
        </div>
      )}
      {user && (
        <div className="topbar-place topbar-person" {...header.place('user')}>
          <button
            type="button"
            data-opener
            className="topbar-piece"
            aria-label={user.name}
            aria-haspopup="menu"
            aria-expanded={shown === 'user'}
            aria-controls={shown === 'user' ? header.panel('user') : undefined}
            onClick={() => header.toggle('user')}
          >
            <Face>{initials(user.name)}</Face>
            <Words title={user.name} />
            <Icon name="down" className="topbar-down" />
          </button>
          {shown === 'user' && (
            <div className="topbar-panel" data-panel>
              <p className="topbar-who">{user.name}</p>
              <div id={header.panel('user')} role="menu" aria-label={user.name}>
                {user.items.map((item, index) => [
                  index === user.items.length - 1 && <Fragment key="more">{user.more?.(header.close)}</Fragment>,
                  <Press key={index} item={item} onPress={header.close} className="topbar-line" role="menuitem" tabIndex={-1}>
                    {item.icon}
                    <span>{item.label}</span>
                  </Press>,
                ])}
              </div>
            </div>
          )}
        </div>
      )}
    </header>
  );
}

const Face = ({ children }: { children: ReactNode }) => (
  <span aria-hidden className="topbar-face">
    {children}
  </span>
);

const Words = ({ title }: { title: string }) => (
  <span className="topbar-words">
    <b title={title}>{title}</b>
  </span>
);
