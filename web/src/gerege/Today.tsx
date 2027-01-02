import { useState } from 'react';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { conversationsKey } from '../chat/keys';
import { roleKey } from '../settings/Members';
import { settingsPath } from '../settings/path';
import { Icon, type IconName } from '../shell/icons';
import { Head } from './Head';
import { Person } from './Person';
import { dayAt, on } from './days';

/** SHOWN is how many conversations and people stand here; the rest are on their own page. */
const SHOWN = 6;

/** Today is the part of the home's Action that only this design has: the day, and the people of the team. */
export function Today({ me }: { me: Me }) {
  const t = useT();
  const team = me.workspace_type === 'team';
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const talks = useQuery({ queryKey: [...conversationsKey, ''], queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations') });
  const conversations = talks.data?.conversations ?? [];
  const people = members.data?.members ?? [];
  return (
    <div className="gerege-today">
      {!talks.error && <Calendar talks={conversations} />}
      {team && (
        <section>
          <Head
            as="h3"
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
  );
}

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
        <h3>{offset === 0 ? t('gerege.today') : date}</h3>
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
