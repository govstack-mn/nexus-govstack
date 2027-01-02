import { Link } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { AppSign, Launch } from '../apps/Apps';
import { titled } from '../apps/known';
import { opens, useStore } from '../apps/store';
import { Icon } from '../shell/icons';
import { Dashboard } from './Dashboard';
import { AtHome } from './Waiting';
import { Empty, Failure, Loading, Section, pill, primary, rowsWide } from '../ui';

/**
 * Home is the first page of the platform: the person's systems to open, and under
 * them how things stand (Dashboard.tsx). What waits for them is in Action
 * (Waiting.tsx), what they talked about is with the assistant, what can be added among the services (../apps).
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const mine = store.entries.filter(opens);
  const none = !store.loading && !store.error && mine.length === 0;
  const adds = store.entries.length > 0 && (!team || me.is_admin);
  return (
    <div className="h-full overflow-y-auto">
      <div className="home">
        <AtHome me={me} />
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
        <Dashboard me={me} />
      </div>
    </div>
  );
}
