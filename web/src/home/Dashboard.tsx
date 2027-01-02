import { Suspense, lazy } from 'react';
import type { MouseEvent } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { has, useStore, type Entry } from '../apps/store';
import { conversationsKey } from '../chat/keys';
import { renews, share, usePlan } from '../settings/plan';
import { settingsPath } from '../settings/path';
import { BarDrums } from '../parts/bar-chart/drums';
import { StatDrums } from '../parts/stat/drums';
import type { StatItem } from '../parts/stat/shared';
import { Icon } from '../shell/icons';
import { Failure, Loading } from '../ui';
import { grown, perDay } from './figures';

/** SAMPLE are seven made-up days. */
const SAMPLE = [14, 22, 19, 27, 24, 9, 31];

const Samples = lazy(() => import('../samples/Samples').then((m) => ({ default: m.Samples })));

/**
 * Dashboard is how things stand, in figures and drawings: what one has, the
 * people, the week with the assistant. Every figure is the way to the page it
 * counts. To open a system is on the first page (Home.tsx), to add one among
 * the services (../apps). The drawings are Dashmason's (../parts).
 */
export function Dashboard({ me }: { me: Me }) {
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
  const own = perDay(conversations.map((c) => c.created_at));
  // On a platform to try out, what would stand empty has made-up figures too, and says so.
  const tried = (empty: boolean) => !!platform.samples && empty;
  const noWeek = tried(!talks.isLoading && own.every((p) => p.y === 0));
  const week = noWeek ? own.map((p, i) => ({ ...p, y: SAMPLE[i]! })) : own;
  const sample = (title: string, made: boolean) => (made ? `${title} (${t('samples.one')})` : title);
  const ai = plan.data?.limits?.find((l) => l.metric === 'ai_calls');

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

  // One or two cards would be stretched over a whole row: the days stand beside them. More fill a row of their own.
  const beside = figures.length === 1 || figures.length === 2;
  const cards = figures.length > 0 && <StatDrums locale="mn" label={t('home.figures')} items={figures} />;
  const days = talks.error ? (
    <Failure error={talks.error} className="home-card text-sm" />
  ) : (
    <BarDrums
      locale="mn"
      title={sample(t('home.week'), noWeek)}
      series={{ name: t('home.talk'), points: week }}
      short={(x) => x.slice(3)}
      height={beside ? 148 : 200}
      now={week.at(-1)!.x}
      labels={{ total: `${week[0]!.x} – ${week.at(-1)!.x}`, empty: t('shell.empty') }}
    />
  );

  return (
    <div className="h-full overflow-y-auto" onClick={stay}>
      <div className="home">
        <h1 className="text-2xl font-extrabold tracking-tight">{t('board.title')}</h1>
        {beside ? (
          <div className="home-row">
            <div className={figures.length === 1 ? 'flex-[2_1_260px]' : 'flex-[1_1_520px]'}>{cards}</div>
            <div className={figures.length === 1 ? 'flex-[3_1_400px]' : 'flex-[1_1_520px]'}>{days}</div>
          </div>
        ) : (
          <>
            {cards}
            {days}
          </>
        )}
        {platform.samples && (
          <Suspense fallback={<Loading />}>
            <Samples />
          </Suspense>
        )}
      </div>
    </div>
  );
}
