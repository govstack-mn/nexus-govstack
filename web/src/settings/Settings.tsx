import { Suspense, lazy, useEffect } from 'react';
import { Navigate, useParams } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { Preferences } from '../preferences/Preferences';
import { Library } from '../prompts/Library';
import { Connectors, useAttention } from '../connectors/Connectors';
import { Archive } from '../archive/Archive';
import { Received } from '../received/Received';
import { renews, share, usePlan } from './plan';
import { settingsPath } from './path';
import { Board, Failure, Loading, Section, columns } from '../ui';
import { Members } from './Members';
import { usePageAction } from '../home/page';
import { LookSection } from './Look';

// Only administrators need it, so only they load it.
const Admin = lazy(() => import('../admin/Admin').then((m) => ({ default: m.Admin })));

/** tabs are the parts of the settings, with what is on each: an address with any of these names opens its tab. */
const tabs = {
  look: ['general'],
  team: ['members', 'usage'],
  assistant: ['connectors', 'instructions', 'prompts', 'received', 'archive'],
  platform: [],
} as const;
/** profile are the parts that are on the page of the person (Profile.tsx); old links name them here. */
const profile = ['security', 'notifications'];
type Tab = keyof typeof tabs;
const tabOf = (part: string) => (Object.keys(tabs) as Tab[]).find((tab) => tab === part || (tabs[tab] as readonly string[]).includes(part));

/**
 * Settings is how the platform looks, the team, the assistant and, for
 * its administrators, the platform (/admin), on one screen with a tab for each. Nothing in it leads to another page: details and
 * deeds open over it. open is one thing an assistant sent, named by a link.
 */
export function Settings({ me, at, open }: { me: Me; at?: string; open?: string }) {
  const t = useT();
  const { part: named = '' } = useParams();
  const part = at ?? named;
  const attention = useAttention();
  const team = me.workspace_type === 'team';
  useEffect(() => {
    if (part && !(part in tabs)) document.getElementById(part)?.scrollIntoView?.();
  }, [part]);
  if (profile.includes(part)) return <Navigate to={`/profile/${part}`} replace />;
  const wanted = part ? tabOf(part) : 'look';
  // Alone in one's own space there is no team: its use is one's own.
  const tab = wanted === 'team' && !team ? 'look' : wanted;
  if (!tab || (tab === 'platform' && !me.administers)) return <Navigate to="/settings" replace />;
  const link = (id: Tab, label: string, badge?: React.ReactNode) => ({
    to: id === 'look' ? '/settings' : id === 'platform' ? '/admin' : settingsPath(id),
    label,
    current: id === tab,
    badge,
  });
  return (
    <Board
      title={t('settings.title')}
      tabs={[
        link('look', t('settings.look')),
        ...(team ? [link('team', t('settings.workspace'))] : []),
        link(
          'assistant',
          t('settings.assistant'),
          attention > 0 && (
            <span className="grid min-w-5 place-items-center rounded-full bg-highlight px-1.5 text-xs text-deep" title={t('connectors.needsSignIn')}>
              {attention}
            </span>
          ),
        ),
        ...(me.administers ? [link('platform', t('settings.platform'))] : []),
      ]}
    >
      {tab === 'look' && (
        <>
          <LookSection />
          {!team && <Usage />}
        </>
      )}
      {tab === 'platform' && (
        <Suspense fallback={<Loading />}>
          <Admin />
        </Suspense>
      )}
      {tab === 'team' && (
        <>
          <Usage />
          <Members me={me} />
        </>
      )}
      {tab === 'assistant' && (
        <div className={columns}>
          <div>
            <Connectors me={me} />
            <Archive />
          </div>
          <div>
            <Preferences me={me} />
            <Library />
            <Received open={open} />
          </div>
        </div>
      )}
    </Board>
  );
}

/** metric names a limit; one this screen does not know keeps its own name. */
const metric = (t: ReturnType<typeof useT>, m: string) => (m === 'users' || m === 'storage_mb' || m === 'ai_calls' ? t(`usage.${m}`) : m);

/** Usage is where the workspace stands against its limits this month. */
function Usage() {
  const t = useT();
  const plan = usePlan();
  usePageAction({
    todo: (plan.data?.limits ?? [])
      .filter((l) => (share(l) ?? 0) >= 90)
      .map((l) => ({
        icon: 'gauge',
        text: `${metric(t, l.metric)}: ${l.used} / ${l.max}`,
        onPress: () => document.getElementById('usage')?.scrollIntoView?.(),
      })),
  });
  return (
    <Section id="usage" title={t('settings.usage')} action={<span className="text-sm text-ink-muted">{t('usage.renews', { date: renews() })}</span>}>
      {plan.isLoading && <Loading />}
      <Failure error={plan.error} />
      <div className="ui-rows ui-rows-wide [--least:14rem]">
        {plan.data?.limits?.map((l) => {
          const part = share(l);
          return (
            <div key={l.metric} data-tone={part !== null && part >= 90 ? 'bad' : undefined}>
              <div className="flex flex-wrap items-baseline justify-between gap-x-4">
                <h3 className="font-semibold">{metric(t, l.metric)}</h3>
                <p className="text-xl font-extrabold tabular-nums">{l.max === null ? `${l.used}` : `${l.used} / ${l.max}`}</p>
              </div>
              {part !== null && (
                <div className="ui-meter mt-2" role="progressbar" aria-label={metric(t, l.metric)} aria-valuenow={part} aria-valuemin={0} aria-valuemax={100}>
                  <div className={`h-full rounded-full ${part >= 90 ? 'bg-danger' : 'bg-primary'}`} style={{ width: `${part}%` }} />
                </div>
              )}
            </div>
          );
        })}
      </div>
    </Section>
  );
}
