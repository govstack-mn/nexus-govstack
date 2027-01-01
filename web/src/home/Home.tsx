import { Suspense, lazy } from 'react';
import type { MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { usePlatform } from '../lib/platform';
import { Launch } from '../apps/Apps';
import { has, opens, useStore, type Entry } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { Composer } from '../chat/Composer';
import { renews, share, usePlan } from '../settings/plan';
import { settingsPath } from '../settings/path';
import { BarDrums } from '../parts/bar-chart/drums';
import { StatDrums } from '../parts/stat/drums';
import type { StatItem } from '../parts/stat/shared';
import { TableTwoTone } from '../parts/table/two-tone';
import { Icon } from '../shell/icons';
import { Failure, Loading } from '../ui';
import { grown, perDay } from './figures';

/** SAMPLE are seven made-up days. */
const SAMPLE = [14, 22, 19, 27, 24, 9, 31];

const Samples = lazy(() => import('../samples/Samples').then((m) => ({ default: m.Samples })));

/**
 * Home is what a person sees first: what they have in a few figures, their
 * week with the assistant, their systems to open, and the assistant to ask.
 * Every figure is the way to the page it counts. The drawings are Dashmason's
 * (../parts).
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const navigate = useNavigate();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const members = useQuery({
    queryKey: ['members'],
    queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'),
    enabled: team,
  });
  const plan = usePlan();
  const talks = useQuery({
    queryKey: [...conversationsKey, ''],
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
  });
  const people = members.data?.members ?? [];
  const conversations = talks.data?.conversations ?? [];
  const recent = conversations.slice(0, 5);
  const own = perDay(conversations.map((c) => c.created_at));
  // On a platform to try out, what would stand empty has made-up figures too, and says so.
  const tried = (empty: boolean) => !!platform.samples && empty;
  const noWeek = tried(!talks.isLoading && own.every((p) => p.y === 0));
  const week = noWeek ? own.map((p, i) => ({ ...p, y: SAMPLE[i]! })) : own;
  const sample = (title: string, made: boolean) => (made ? `${title} (${t('samples.one')})` : title);
  const ai = plan.data?.limits?.find((l) => l.metric === 'ai_calls');
  const mine = store.entries.filter(opens);

  /** All there is to have, and how far the glass is filled with what one has. */
  const had = (list: Entry[], label: string, icon: 'blocks' | 'apps'): StatItem[] => {
    const left = list.filter((a) => !a.installed).length;
    // What there is none of has no card.
    return list.length === 0
      ? []
      : [
          {
            label,
            icon: <Icon name={icon} />,
            href: `/${icon}`,
            value: list.filter(has).length,
            target: list.length,
            calm: true,
            changeText: left > 0 ? t('home.canAdd', { n: String(left) }) : t('home.allAdded'),
          },
        ];
  };
  const figures: StatItem[] = [
    ...had(
      store.entries.filter((a) => a.manifest?.block),
      t('shell.blocks'),
      'blocks',
    ),
    ...had(
      store.entries.filter((a) => !a.manifest?.block),
      t('shell.apps'),
      'apps',
    ),
    ...(team
      ? [
          {
            label: t('settings.members'),
            icon: <Icon name="users" />,
            href: settingsPath('members'),
            value: members.data ? people.length : null,
            emptyText: '…',
            error: members.error ? errorText(t, members.error) : undefined,
            changeText: t(me.is_admin ? 'home.invite' : 'home.people'),
            history: grown(people.map((m) => m.joined_at)),
            chart: 'bars' as const,
          },
        ]
      : []),
    ...(ai
      ? [
          tried(ai.used === 0)
            ? {
                label: sample(t('home.ai'), true),
                icon: <Icon name="gauge" />,
                href: settingsPath('usage'),
                value: SAMPLE.reduce((a, b) => a + b, 0),
                changeText: t('home.aiMonth'),
                history: SAMPLE,
                chart: 'bars' as const,
              }
            : share(ai) === null
              ? { label: t('home.ai'), icon: <Icon name="gauge" />, href: settingsPath('usage'), value: ai.used, changeText: t('home.aiMonth') }
              : {
                  label: t('home.ai'),
                  icon: <Icon name="gauge" />,
                  href: settingsPath('usage'),
                  value: share(ai),
                  format: 'percent' as const,
                  digits: 0,
                  target: 100,
                  calm: true,
                  changeText: t('usage.renews', { date: renews() }),
                },
        ]
      : []),
  ];

  /** The cards are plain links; a plain click stays on this page. */
  const stay = (e: MouseEvent) => {
    const href = e.target instanceof Element && e.target.closest('a')?.getAttribute('href');
    if (!href || !href.startsWith('/') || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(href);
  };

  const cards = <StatDrums locale="mn" label={t('home.figures')} items={figures} />;
  // One or two cards stand beside the week, not over the whole page.
  const few = figures.length > 0 && figures.length < 3;

  const noSystems = !store.loading && !store.error && mine.length === 0;
  return (
    <div className="h-full overflow-y-auto" onClick={stay}>
      <div className="home">
        <h1 className="sr-only">{team ? me.workspace_name : t('home.own')}</h1>
        {figures.length > 2 && cards}
        <div className="home-row">
          {few && <div className="home-narrow">{cards}</div>}
          <div className={few ? 'home-beside' : 'home-narrow'}>
            <Failure error={talks.error} className="home-card text-sm" />
            {!talks.error && (
              <BarDrums
                locale="mn"
                title={sample(t('home.week'), noWeek)}
                series={{ name: t('home.talk'), points: week }}
                short={(x) => x.slice(3)}
                // As high as the table beside it.
                height={few ? 148 : Math.min(440, Math.max(272, mine.length * 54 + 10))}
                now={week.at(-1)!.x}
                labels={{ total: `${week[0]!.x} – ${week.at(-1)!.x}`, empty: t('shell.empty') }}
              />
            )}
          </div>
          {platform.has('apps') && (
            <div className={few ? 'home-whole' : 'home-wide'}>
              {store.loading || store.error || noSystems ? (
                <section className="home-card space-y-3">
                  <h2>{t('home.systems')}</h2>
                  <Failure error={store.error} className="text-sm" />
                  {store.loading && <Loading className="text-sm" />}
                  {noSystems && (
                    <>
                      <p>{t(!store.entries.length && !team ? 'home.noneOwn' : !team || me.is_admin ? 'home.none' : 'home.noneAsk')}</p>
                      {store.entries.length > 0 && (
                        <Link to="/blocks" className="inline-block rounded-xl bg-primary px-4 py-2.5 font-semibold text-white hover:bg-primary-strong">
                          {t('home.seeBlocks')}
                        </Link>
                      )}
                    </>
                  )}
                </section>
              ) : (
                <Systems list={mine} />
              )}
            </div>
          )}
        </div>
        {platform.samples && (
          <Suspense fallback={<Loading />}>
            <Samples />
          </Suspense>
        )}
        <section className="home-card home-ask">
          <div>
            <h2>{t('home.ask')}</h2>
            <p className="mb-3 text-ink-muted">{t('home.askText')}</p>
            <Composer label={t('chat.send')} onSend={(ask) => void navigate('/chat', { state: { ask } })} />
          </div>
          {recent.length > 0 && (
            <div>
              <h3>{t('shell.recent')}</h3>
              <ul>
                {recent.map((c) => (
                  <li key={c.id}>
                    <Link to={`/c/${c.id}`} className="home-talk">
                      <span>{c.title || t('shell.new')}</span>
                      <b>{day(c.updated_at)}</b>
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </section>
      </div>
    </div>
  );
}

/** Systems are the blocks and apps the person has, each a row whose name opens it. */
function Systems({ list }: { list: Entry[] }) {
  const t = useT();
  const block = t('home.block');
  const app = t('home.app');
  const rows = list.map((entry) => ({
    key: entry.store + entry.id,
    entry,
    name: titled(entry, t).title,
    about: entry.description,
    kind: entry.manifest?.block ? block : app,
  }));
  type Row = (typeof rows)[number];
  return (
    <TableTwoTone<Row>
      locale="mn"
      title={t('home.systems')}
      note={t('home.count', { n: String(rows.length) })}
      rowKey="key"
      selectable={false}
      rows={rows}
      columns={[
        {
          key: 'name',
          title: t('home.name'),
          render: ({ entry, name }) => (
            <Launch app={entry} className="home-launch">
              {name}
            </Launch>
          ),
        },
        { key: 'about', title: t('home.about'), wide: true, sortable: false, render: ({ about }) => <span className="home-about">{about}</span> },
        {
          key: 'kind',
          title: t('home.kind'),
          type: 'status',
          states: [
            { name: block, tone: 'now', icon: <Icon name="blocks" className="" /> },
            { name: app, tone: 'open', icon: <Icon name="apps" className="" /> },
          ],
        },
      ]}
    />
  );
}
