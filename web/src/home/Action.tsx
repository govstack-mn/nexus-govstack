import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { useStore } from '../apps/store';
import { settingsPath } from '../settings/path';
import { Icon, type IconName } from '../shell/icons';
import { useTodo } from './todo';

/**
 * Action is the right part of the home page, beside the assistant: what
 * waits for the person, and what they can do from here. A phone has it under the assistant.
 */
export function Action({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const todo = useTodo(me, store.entries, members.data?.members ?? []);
  const deeds: { href: string; icon: IconName; label: string }[] = [
    { href: '/blocks', icon: 'blocks', label: t('home.seeBlocks') },
    { href: settingsPath('connectors'), icon: 'plug', label: t('home.connect') },
    ...(team && me.is_admin ? [{ href: settingsPath('members'), icon: 'users' as const, label: t('home.inviteOne') }] : []),
  ];
  // What already waits above is not offered a second time.
  const others = deeds.filter((d) => !todo.some((one) => one.href === d.href));
  return (
    <aside className="action" aria-label={t('home.action')}>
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
    </aside>
  );
}
