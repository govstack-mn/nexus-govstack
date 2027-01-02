import { Fragment, useRef } from 'react';
import type { ReactNode } from 'react';
import { fill, initials, Press, useHeader } from '../parts/header/shared';
import type { HeaderProps } from '../parts/header/shared';
import { Icon } from './icons';
import './bar.css';

/** The longest list under the search. */
const MOST = 8;
const keys = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';

/**
 * Bar is the header in the blue of the menu. What one opens does as the open
 * place of the menu does: it turns light blue, runs out of the bar and is one
 * shape with its list. What is open and the keys are Dashmason's (useHeader).
 */
export function Bar(props: HeaderProps) {
  const bar = useRef<HTMLElement>(null);
  const header = useHeader(props, bar, { most: MOST, small: true });
  const { labels, shown, lines } = header;
  const { before, search, notice, beside, user } = props;
  const name = search?.placeholder ?? labels.search;

  return (
    <header ref={bar} className="topbar">
      {before}
      {search && (
        <div className="topbar-place topbar-search" {...header.place('search')}>
          <button
            type="button"
            data-opener
            data-find
            className="topbar-piece"
            aria-label={name}
            title={`${name} (${keys})`}
            aria-expanded={shown === 'search'}
            onClick={() => header.toggle('search')}
          >
            <Icon name="search" className="size-[22px]" />
          </button>
          {shown === 'search' && (
            <div className="topbar-panel" data-panel>
              <form
                role="search"
                onSubmit={(event) => {
                  event.preventDefault();
                  header.submit();
                }}
              >
                <Icon name="search" />
                <input
                  ref={header.field}
                  role="combobox"
                  aria-label={name}
                  placeholder={name}
                  autoComplete="off"
                  aria-expanded={!!lines}
                  aria-controls={lines ? header.panel('search') : undefined}
                  aria-activedescendant={lines?.length ? `${header.panel('search')}${header.active}` : undefined}
                  value={header.value}
                  onChange={({ target }) => header.write(target.value)}
                />
                <kbd aria-hidden>{keys}</kbd>
              </form>
              <div id={header.panel('search')} role="listbox" aria-label={name} onPointerDown={(event) => event.preventDefault()}>
                {lines?.map((result, index) => [
                  result.group && result.group !== lines[index - 1]?.group && (
                    <p key={result.group} role="presentation" className="topbar-group">
                      {result.group}
                    </p>
                  ),
                  <Press
                    key={`${result.href}${index}`}
                    item={result}
                    onPress={() => {
                      header.write('');
                      header.setOpen(null);
                    }}
                    className="topbar-line"
                    role="option"
                    id={`${header.panel('search')}${index}`}
                    tabIndex={-1}
                    aria-selected={index === header.active}
                    onPointerMove={() => index !== header.active && header.setActive(index)}
                  >
                    {result.icon}
                    <span title={result.label}>{result.label}</span>
                  </Press>,
                ])}
                {lines && !lines.length && <p>{labels.noResult}</p>}
                {header.hidden > 0 && <p>{fill(labels.more, 'count', header.number(header.hidden))}</p>}
              </div>
            </div>
          )}
        </div>
      )}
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
      {beside}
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
      <p className="sr-only" aria-live="polite">
        {shown === 'search' && lines && header.value.trim() ? fill(labels.found, 'count', header.number(lines.length + header.hidden)) : ''}
      </p>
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
