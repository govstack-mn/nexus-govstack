import { useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useAtom } from 'jotai';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { themeAtom, type Theme } from '../lib/theme';
import { useWorn } from '../look/wear';
import { fill, initials, Press, useHeader } from '../parts/header/shared';
import type { HeaderProps } from '../parts/header/shared';
import { Failure } from '../ui';
import { Icon, type IconName } from './icons';
import { NewTeam, useTeams } from './Sidebar';
import './bar.css';

/** The longest list under the search. */
const MOST = 8;
const keys = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';
const lights: [Theme, IconName][] = [
  ['system', 'screen'],
  ['light', 'sun'],
  ['dark', 'moon'],
];

type Props = HeaderProps & {
  me: Me;
  /** What the person is in this team. */
  role: string;
  /** How much of the month's AI use is gone, in percent. */
  used?: number | null;
};

/**
 * Bar is the header in the blue of the menu. What one opens does as the open
 * place of the menu does: it turns light blue, runs out of the bar and is one
 * shape with its list. What is open and the keys are Dashmason's (useHeader).
 */
export function Bar({ me, role, used, ...props }: Props) {
  const t = useT();
  const bar = useRef<HTMLElement>(null);
  const header = useHeader(props, bar, { most: MOST });
  const { labels, shown, lines } = header;
  const { before, search, notice, user } = props;
  const team = useTeams(me);
  const now = me.workspace_type === 'personal' ? t('shell.personal') : me.workspace_name;
  const name = search?.placeholder ?? labels.search;

  return (
    <header ref={bar} className="topbar">
      {before}
      <div className="topbar-place topbar-team" {...header.place('team')}>
        <button
          type="button"
          data-opener
          className="topbar-piece"
          aria-label={`${t('shell.workspace')}: ${now}`}
          aria-haspopup="menu"
          aria-expanded={shown === 'team'}
          aria-controls={shown === 'team' ? header.panel('team') : undefined}
          onClick={() => header.toggle('team')}
        >
          <Face>{me.workspace_type === 'personal' ? <Icon name="home" /> : initials(now).slice(0, 1)}</Face>
          <Words title={now} note={t(me.workspace_type === 'team' ? 'shell.team' : 'shell.own')} />
          <Icon name="down" className="topbar-down" />
        </button>
        {shown === 'team' && <Teams me={me} {...team} id={header.panel('team')} close={header.close} />}
      </div>
      {search && (
        <div className="topbar-place topbar-search" {...header.place('search')}>
          <form
            className="topbar-piece"
            role="search"
            onSubmit={(event) => {
              event.preventDefault();
              header.submit();
            }}
            onClick={() => {
              header.field.current?.focus();
              header.setOpen('search');
            }}
          >
            <Icon name="search" />
            <input
              ref={header.field}
              data-opener
              role="combobox"
              aria-label={name}
              placeholder={name}
              autoComplete="off"
              aria-expanded={shown === 'search'}
              aria-controls={shown === 'search' ? header.panel('search') : undefined}
              aria-activedescendant={shown === 'search' && lines?.length ? `${header.panel('search')}${header.active}` : undefined}
              value={header.value}
              onChange={({ target }) => header.write(target.value)}
              onFocus={() => header.setOpen('search')}
            />
            <kbd aria-hidden>{keys}</kbd>
          </form>
          {shown === 'search' && (
            <div className="topbar-panel" data-panel id={header.panel('search')} role="listbox" aria-label={name} onPointerDown={(event) => event.preventDefault()}>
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
                    header.field.current?.blur();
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
            <Words title={user.name} note={role} />
            <Icon name="down" className="topbar-down" />
          </button>
          {shown === 'user' && (
            <div className="topbar-panel" data-panel>
              <p className="topbar-mail">
                <b>{user.name}</b>
                {user.note}
              </p>
              <div id={header.panel('user')} role="menu" aria-label={user.name}>
                {user.items.map((item, index) => (
                  <Press key={index} item={item} onPress={header.close} className="topbar-line" role="menuitem" tabIndex={-1}>
                    {item.icon}
                    <span>
                      {item.label}
                      {index === 0 && typeof used === 'number' && (
                        <i aria-hidden className="topbar-used">
                          <i style={{ width: `${used}%` }} />
                        </i>
                      )}
                    </span>
                  </Press>
                ))}
                <Light />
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

/** Teams is the list under the team: a press goes into another one, and the last line starts a new one. */
function Teams({ me, teams, enter, change, error, id, close }: ReturnType<typeof useTeams> & { me: Me; id: string; close: () => void }) {
  const t = useT();
  const [creating, setCreating] = useState(false);
  return (
    <div className="topbar-panel" data-panel>
      {creating ? (
        <NewTeam onClose={() => setCreating(false)} onCreated={enter} />
      ) : (
        <div id={id} role="menu" aria-label={t('shell.workspace')}>
          <p role="presentation" className="topbar-group">
            {t('shell.teams')}
          </p>
          {teams.map((one) => {
            const here = one.id === me.workspace_id;
            return (
              <Press
                key={one.id}
                item={{ onClick: () => (here ? close() : change(one.id)) }}
                className="topbar-line"
                role="menuitemradio"
                tabIndex={-1}
                aria-checked={here}
              >
                <Face>{one.type === 'personal' ? <Icon name="home" /> : initials(one.name).slice(0, 1)}</Face>
                <span title={one.name}>{one.name}</span>
                {here && <Icon name="check" />}
              </Press>
            );
          })}
          <Press item={{ onClick: () => setCreating(true) }} className="topbar-line topbar-last" role="menuitem" tabIndex={-1}>
            <Face>
              <Icon name="plus" />
            </Face>
            <span>{t('shell.newTeam')}</span>
          </Press>
          {error !== null && <Failure error={error} />}
        </div>
      )}
    </div>
  );
}

/** Light is the choice of light, dark or as the device. The design "Night" is always dark and has none. */
function Light() {
  const t = useT();
  const [theme, setTheme] = useAtom(themeAtom);
  if (useWorn().look === 'modern-dark') return null;
  return (
    <div role="group" aria-label={t('settings.theme')} className="topbar-light">
      {lights.map(([one, icon]) => (
        <button
          key={one}
          type="button"
          role="menuitemradio"
          tabIndex={-1}
          aria-checked={theme === one}
          aria-label={t(`settings.theme.${one}` as 'settings.theme.light')}
          title={t(`settings.theme.${one}` as 'settings.theme.light')}
          onClick={() => setTheme(one)}
        >
          <Icon name={icon} />
        </button>
      ))}
    </div>
  );
}

const Face = ({ children }: { children: ReactNode }) => (
  <span aria-hidden className="topbar-face">
    {children}
  </span>
);

const Words = ({ title, note }: { title: string; note: string }) => (
  <span className="topbar-words">
    <b title={title}>{title}</b>
    <small>{note}</small>
  </span>
);
