import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { usePlatform } from '../lib/platform';
import { AppSign, Launch } from '../apps/Apps';
import { titled } from '../apps/known';
import { opens, useStore } from '../apps/store';
import { conversationsKey } from '../chat/keys';
import { Icon } from '../shell/icons';
import { Empty, Failure, Few, Loading, Section, Sign, pill, primary, rows, rowsWide } from '../ui';
import { useTodo } from './todo';

/**
 * Home is where a person begins: their systems to open, what waits for them and
 * what they talked about last. The figures are on the dashboard (Dashboard.tsx),
 * and what can be added is among the services (../apps).
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({ queryKey: ['members'], queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'), enabled: team });
  const talks = useQuery({ queryKey: [...conversationsKey, ''], queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations') });
  const todo = useTodo(me, store.entries, members.data?.members ?? []);
  const conversations = talks.data?.conversations ?? [];
  const mine = store.entries.filter(opens);
  const none = !store.loading && !store.error && mine.length === 0;
  const adds = store.entries.length > 0 && (!team || me.is_admin);
  return (
    <div className="h-full overflow-y-auto">
      <div className="grid items-start gap-4 p-4 pb-8 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <h1 className="sr-only">{team ? me.workspace_name : t('home.own')}</h1>
        {platform.has('apps') && (
          <Section
            title={t('home.systems')}
            action={
              adds && (
                <Link to="/blocks" className={none ? primary : pill}>
                  {t('home.seeBlocks')}
                </Link>
              )
            }
          >
            <Failure error={store.error} />
            {store.loading && <Loading />}
            {none && <Empty>{t(!store.entries.length && !team ? 'home.noneOwn' : !team || me.is_admin ? 'home.none' : 'home.noneAsk')}</Empty>}
            <ul className={`${rowsWide} [--least:18rem]`}>
              {mine.map((a) => (
                <li key={a.store + a.id} className="ui-item">
                  <Launch app={a} className="ui-row" label={titled(a, t).title}>
                    <span className="ui-lead">
                      <AppSign app={a} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="line-clamp-2 font-semibold wrap-anywhere">{titled(a, t).title}</span>
                      {a.description && <span className="line-clamp-3 text-sm text-ink-muted">{a.description}</span>}
                    </span>
                    <Icon name={a.manifest?.external?.embed === 'iframe' ? 'next' : 'external'} className="ui-next size-4 text-ink-subtle" />
                  </Launch>
                </li>
              ))}
            </ul>
          </Section>
        )}
        <div className="grid min-w-0 items-start gap-4 md:grid-cols-2 xl:grid-cols-1">
          {todo.length > 0 && (
            <Section title={t('gerege.todo')}>
              <ul className={rows}>
                {todo.map((one) => (
                  <li key={one.href} className="ui-item">
                    <Link to={one.href} className="ui-row">
                      <span className="ui-lead">
                        <Sign name={one.icon} />
                      </span>
                      <span className="min-w-0 flex-1 font-semibold">{one.text}</span>
                      <Icon name="next" className="ui-next size-4 text-ink-subtle" />
                    </Link>
                  </li>
                ))}
              </ul>
            </Section>
          )}
          <Section title={t('shell.recent')}>
            <Failure error={talks.error} />
            {talks.isLoading && <Loading />}
            {talks.isSuccess && conversations.length === 0 && <Empty>{t('shell.empty')}</Empty>}
            <Few items={conversations}>
              {(c) => (
                <li key={c.id} className="ui-item">
                  <Link to={`/c/${c.id}`} className="ui-row">
                    <span className="min-w-0 flex-1">
                      <span className="line-clamp-2 font-semibold wrap-anywhere">{c.title || t('shell.new')}</span>
                      <time className="block text-sm text-ink-muted">{day(c.updated_at)}</time>
                    </span>
                    <Icon name="next" className="ui-next size-4 text-ink-subtle" />
                  </Link>
                </li>
              )}
            </Few>
          </Section>
        </div>
      </div>
    </div>
  );
}
