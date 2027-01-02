import { useState } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { usePlatform } from '../lib/platform';
import { useStore } from '../apps/store';
import { conversationsKey } from '../chat/keys';
import { settingsPath } from '../settings/path';
import { Conversations } from '../shell/Sidebar';
import { Icon, type IconName } from '../shell/icons';
import { Popup } from '../ui';
import { useTodo } from './todo';

/** SHOWN is how many conversations stand here; the rest are in the window of all. */
const SHOWN = 5;

/**
 * Action is the right part of the home page, beside the assistant: a new
 * conversation, what waits for the person, what they talked about last, and
 * what they can do from here. A phone has it under the assistant.
 */
export function Action({ me, current, onOpen }: { me: Me; current: string | null; onOpen: (id: string | null) => void }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const talks = useQuery({ queryKey: [...conversationsKey, ''], queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations') });
  const [all, setAll] = useState(false);
  const todo = useTodo(me, store.entries, members.data?.members ?? []);
  const conversations = talks.data?.conversations ?? [];
  const deeds: { href: string; icon: IconName; label: string }[] = [
    { href: '/blocks', icon: 'blocks', label: t('home.seeBlocks') },
    { href: settingsPath('connectors'), icon: 'plug', label: t('home.connect') },
    ...(team && me.is_admin ? [{ href: settingsPath('members'), icon: 'users' as const, label: t('home.inviteOne') }] : []),
  ];
  // What already waits above is not offered a second time.
  const others = deeds.filter((d) => !todo.some((one) => one.href === d.href));
  return (
    <aside className="action" aria-label={t('home.action')}>
      {current !== null && (
        <button type="button" className="action-new" onClick={() => onOpen(null)}>
          <Icon name="plus" />
          {t('shell.new')}
        </button>
      )}
      {todo.length > 0 && (
        <section>
          <h2>{t('gerege.todo')}</h2>
          <ul>
            {todo.map((one) => (
              <li key={one.href}>
                <Link to={one.href}>
                  <Icon name={one.icon} />
                  <span>{one.text}</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      {conversations.length > 0 && (
        <section>
          <h2>
            {t('shell.recent')}
            <button type="button" onClick={() => setAll(true)}>
              {t('shell.all')}
            </button>
          </h2>
          <ul>
            {conversations.slice(0, SHOWN).map((c) => (
              <li key={c.id}>
                <Link to={`/c/${c.id}`} aria-current={c.id === current ? 'page' : undefined}>
                  <Icon name={c.pinned ? 'pin' : 'chat'} />
                  <span>{c.title || t('shell.new')}</span>
                  <time>{day(c.updated_at)}</time>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      {others.length > 0 && (
        <section>
          <h2>{t('home.deeds')}</h2>
          <ul>
            {others.map((d) => (
              <li key={d.href}>
                <Link to={d.href}>
                  <Icon name={d.icon} />
                  <span>{d.label}</span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      {all && (
        <Popup title={t('shell.recent')} onClose={() => setAll(false)}>
          <Conversations
            current={current}
            onOpen={(id) => {
              setAll(false);
              onOpen(id);
            }}
          />
        </Popup>
      )}
    </aside>
  );
}
