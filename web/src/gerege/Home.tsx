import { useState } from 'react';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { Launch } from '../apps/Apps';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { roleKey } from '../settings/Members';
import { settingsPath } from '../settings/path';
import { Icon, type IconName } from '../shell/icons';
import { Failure, Loading } from '../ui';
import { Dashboard } from '../home/Dashboard';
import { Mark } from '../shell/Mark';
import { Person } from './Person';
import { Stories } from './Stories';
import { Valley } from './Valley';
import { dayAt, on } from './days';

/** SHOWN is how many systems, conversations and people stand here; the rest are on their own page. */
const SHOWN = 6;

const tabs = ['all', 'systems'] as const;

/**
 * Home of this design: what one has, in the middle; the day and the people of
 * the team on the right; how things stand under both.
 * Everything is the person's own, as on the other home (../home).
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const apps = platform.has('apps');
  const store = useStore(me, apps);
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const talks = useQuery({ queryKey: [...conversationsKey, ''], queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations') });
  const [tab, setTab] = useState<(typeof tabs)[number]>('all');

  const conversations = talks.data?.conversations ?? [];
  const mine = store.entries.filter(opens);
  const people = members.data?.members ?? [];
  const name = me.name || me.email;
  const own = team ? me.workspace_name : t('home.own');

  return (
    <div className="h-full overflow-y-auto">
      <div className="gerege-home">
        <h1 className="sr-only">{own}</h1>
        <div className="gerege-stream">
          <div className="gerege-tabs">
            {tabs
              .filter((v) => v !== 'systems' || apps)
              .map((v) => (
                <button key={v} type="button" aria-pressed={tab === v} onClick={() => setTab(v)}>
                  {t(v === 'all' ? 'gerege.all' : 'gerege.systems')}
                </button>
              ))}
          </div>
          {apps && tab === 'all' && mine.length > 0 && <Stories name={name} apps={mine} add={!team || me.is_admin} />}
          {tab === 'all' && (
            <section>
              <div className="gerege-post">
                <Mark className="size-11" />
                <div>
                  <h2>{t('gerege.hello', { name })}</h2>
                  <p>
                    {own}
                    {apps && !store.loading && mine.length > 0 && <>. {t('gerege.ready', { n: String(mine.length) })}</>}
                  </p>
                </div>
              </div>
              <div className="gerege-view">
                <Valley label={t('gerege.view')} />
              </div>
            </section>
          )}
          {apps && (tab === 'systems' || (tab === 'all' && mine.length === 0)) && (
            <section>
              <Head title={t('home.systems')} more={store.entries.length > 0 ? { to: '/blocks', text: t('shell.all') } : undefined} />
              <Failure error={store.error} />
              {store.loading && <Loading />}
              {!store.loading && !store.error && mine.length === 0 && (
                <p>{t(!store.entries.length && !team ? 'home.noneOwn' : !team || me.is_admin ? 'home.none' : 'home.noneAsk')}</p>
              )}
              <ul className="gerege-rows">
                {mine.map((a) => {
                  const { title, icon } = titled(a, t);
                  return (
                    <li key={a.store + a.id}>
                      <Sign name={icon ?? 'apps'} />
                      <div>
                        <Launch app={a} className="gerege-open">
                          {title}
                        </Launch>
                        {a.description && <p>{a.description}</p>}
                      </div>
                      <Icon name={a.manifest?.external?.embed === 'iframe' ? 'next' : 'external'} className="size-[18px]" />
                    </li>
                  );
                })}
              </ul>
            </section>
          )}
        </div>
        <div className="gerege-beside">
          {!talks.error && <Calendar talks={conversations} />}
          {team && (
            <section>
              <Head
                title={t('gerege.members')}
                more={{ to: settingsPath('members'), text: members.data ? String(people.length) : '…', label: t('home.people') }}
              />
              {members.error && <p className="text-sm text-danger">{errorText(t, members.error)}</p>}
              <ul className="gerege-people">
                {people.slice(0, SHOWN).map((m) => (
                  <li key={m.member_id}>
                    <Person name={m.name || m.email} small />
                    <span title={m.email}>{m.name || m.email}</span>
                    <small>{t(roleKey[m.role])}</small>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      </div>
      <div className="home gerege-under">
        <Dashboard me={me} />
      </div>
    </div>
  );
}

function Head({ title, more }: { title: string; more?: { to: string; text: string; label?: string } }) {
  return (
    <div className="gerege-head">
      <h2>{title}</h2>
      {more && (
        <Link to={more.to} aria-label={more.label && `${more.label}: ${more.text}`}>
          {more.text}
        </Link>
      )}
    </div>
  );
}

const Sign = ({ name }: { name: IconName }) => (
  <span aria-hidden className="gerege-sign">
    <Icon name={name} />
  </span>
);

/** Calendar is five days, the chosen one in the middle, and the conversations begun on it. */
function Calendar({ talks }: { talks: Conversation[] }) {
  const t = useT();
  const [offset, setOffset] = useState(0);
  const chosen = dayAt(offset);
  const names = t('gerege.days').split(',');
  const begun = on(talks, chosen.date);
  const date = t('gerege.date', { m: String(chosen.month), d: String(chosen.number) });
  const step: Step[] = [
    { by: -1, icon: 'back', label: t('gerege.earlier') },
    { by: 1, icon: 'next', label: t('gerege.later') },
  ];
  return (
    <section>
      <div className="gerege-head">
        <h2>{offset === 0 ? t('gerege.today') : date}</h2>
        {offset === 0 ? (
          <span>{date}</span>
        ) : (
          <button type="button" onClick={() => setOffset(0)}>
            {t('gerege.toToday')}
          </button>
        )}
      </div>
      <div className="gerege-days">
        <Move step={step[0]!} onMove={() => setOffset(offset - 1)} />
        {[-2, -1, 0, 1, 2].map((by) => {
          const one = dayAt(offset + by);
          return (
            <button
              key={one.date}
              type="button"
              aria-pressed={by === 0}
              aria-label={`${one.date}, ${names[one.weekday]}`}
              onClick={() => setOffset(offset + by)}
            >
              {names[one.weekday]}
              <b>{one.number}</b>
            </button>
          );
        })}
        <Move step={step[1]!} onMove={() => setOffset(offset + 1)} />
      </div>
      {begun.length === 0 && <p className="text-sm text-ink-muted">{t('gerege.noTalk')}</p>}
      <ul className="gerege-events">
        {begun.slice(0, SHOWN).map((c) => (
          <li key={c.id}>
            <time>{c.time}</time>
            <Link to={`/c/${c.id}`}>{c.title || t('shell.new')}</Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

type Step = { by: number; icon: IconName; label: string };
const Move = ({ step, onMove }: { step: Step; onMove: () => void }): ReactNode => (
  <button type="button" className="gerege-step" aria-label={step.label} title={step.label} onClick={onMove}>
    <Icon name={step.icon} className="size-4" />
  </button>
);
