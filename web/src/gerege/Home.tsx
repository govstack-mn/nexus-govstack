import { useState } from 'react';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { Launch } from '../apps/Apps';
import { opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { Icon, type IconName } from '../shell/icons';
import { Failure, Loading } from '../ui';
import { InAction } from '../home/Action';
import { Dashboard } from '../home/Dashboard';
import { AtHome } from '../home/Waiting';
import { Mark } from '../shell/Mark';
import { Head } from './Head';
import { Stories } from './Stories';
import { Today } from './Today';
import { Valley } from './Valley';

const tabs = ['all', 'systems'] as const;

/**
 * Home of this design: what one has, and how things stand under it. The day and
 * the people of the team are in Action (Today.tsx).
 * Everything is the person's own, as on the other home (../home).
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const apps = platform.has('apps');
  const store = useStore(me, apps);
  const [tab, setTab] = useState<(typeof tabs)[number]>('all');

  const mine = store.entries.filter(opens);
  const name = me.name || me.email;
  const own = team ? me.workspace_name : t('home.own');

  return (
    <div className="h-full overflow-y-auto">
      <div className="gerege-home">
        <AtHome me={me} />
        <InAction>
          <Today me={me} />
        </InAction>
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
      </div>
      <div className="home gerege-under">
        <Dashboard me={me} />
      </div>
    </div>
  );
}

const Sign = ({ name }: { name: IconName }) => (
  <span aria-hidden className="gerege-sign">
    <Icon name={name} />
  </span>
);
