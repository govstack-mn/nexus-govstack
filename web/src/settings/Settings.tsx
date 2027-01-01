import { Suspense, lazy, useEffect } from 'react';
import { Navigate, useParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { Preferences } from '../preferences/Preferences';
import { Library } from '../prompts/Library';
import { Connectors, useAttention } from '../connectors/Connectors';
import { Security } from '../security/Security';
import { Archive } from '../archive/Archive';
import { Received } from '../received/Received';
import { renews, share, usePlan } from './plan';
import { usePlatform } from '../lib/platform';
import { request } from '../lib/api';
import { settingsPath } from './path';
import { Board, Face, Failure, Loading, Row, Section, Switch, columns, rows } from '../ui';
import { Members, roleKey } from './Members';
import { LookSection } from './Look';

// Only administrators need it, so only they load it.
const Admin = lazy(() => import('../admin/Admin').then((m) => ({ default: m.Admin })));

/** tabs are the parts of the settings, with what is on each: an address with any of these names opens its tab. */
const tabs = {
  me: ['general', 'look', 'security', 'notifications'],
  team: ['members', 'usage'],
  assistant: ['connectors', 'instructions', 'prompts', 'received', 'archive'],
  platform: [],
} as const;
type Tab = keyof typeof tabs;
const tabOf = (part: string) => (Object.keys(tabs) as Tab[]).find((tab) => tab === part || (tabs[tab] as readonly string[]).includes(part));

/**
 * Settings is everything about the person, their team, their assistant and, for
 * its administrators, the platform (/admin), on one screen with a tab for each. Nothing in it leads to another page: details and
 * deeds open over it. open is one thing an assistant sent, named by a link.
 */
export function Settings({ me, at, open }: { me: Me; at?: string; open?: string }) {
  const t = useT();
  const { part: named = '' } = useParams();
  const part = at ?? named;
  const attention = useAttention();
  const assistant = usePlatform().has('assistant');
  const team = me.workspace_type === 'team';
  useEffect(() => {
    if (part && !(part in tabs)) document.getElementById(part)?.scrollIntoView?.();
  }, [part]);
  const wanted = part ? tabOf(part) : 'me';
  // Alone in one's own space there is no team: its use is one's own.
  const tab = wanted === 'team' && !team ? 'me' : wanted;
  if (!tab || (tab === 'platform' && !me.administers)) return <Navigate to="/settings" replace />;
  const link = (id: Tab, label: string, badge?: React.ReactNode) => ({
    to: id === 'me' ? '/settings' : id === 'platform' ? '/admin' : settingsPath(id),
    label,
    current: id === tab,
    badge,
  });
  return (
    <Board
      title={t('settings.title')}
      lead={<Face name={me.name || me.email} />}
      text={[me.name, me.email, team ? `${me.workspace_name} (${t(roleKey[me.is_root ? 'owner' : me.is_admin ? 'admin' : 'member'])})` : t('shell.personal')]
        .filter(Boolean)
        .join(' · ')}
      tabs={[
        link('me', t('settings.me')),
        ...(team ? [link('team', t('settings.workspace'))] : []),
        link(
          'assistant',
          t(assistant ? 'settings.assistant' : 'received.title'),
          assistant && attention > 0 && (
            <span className="grid min-w-5 place-items-center rounded-full bg-highlight px-1.5 text-xs text-deep" title={t('connectors.needsSignIn')}>
              {attention}
            </span>
          ),
        ),
        ...(me.administers ? [link('platform', t('settings.platform'))] : []),
      ]}
    >
      {tab === 'me' && (
        <>
          <LookSection />
          <div className={columns}>
            <div>
              <Security />
            </div>
            <div>
              {!team && assistant && <Usage />}
              <Notifications />
            </div>
          </div>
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
      {tab === 'assistant' &&
        (assistant ? (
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
        ) : (
          <Received open={open} />
        ))}
    </Board>
  );
}

type Kind = { kind: string; app: string; title: string; send_email: boolean; muted: boolean };

/** Notifications is which kinds of message also come by e-mail; not there while none do. */
function Notifications() {
  const t = useT();
  const client = useQueryClient();
  const key = ['email-kinds'];
  const list = useQuery({ queryKey: key, queryFn: () => request<{ kinds: Kind[] }>('GET', '/me/notifications/email-kinds') });
  const mute = useMutation({
    mutationFn: (k: Kind) => request(k.muted ? 'DELETE' : 'PUT', `/me/notifications/email-mutes/${encodeURIComponent(k.kind)}`),
    onSuccess: () => void client.invalidateQueries({ queryKey: key }),
  });
  const kinds = (list.data?.kinds ?? []).filter((k) => k.send_email);
  if (kinds.length === 0 && !list.error) return null;
  return (
    <Section id="notifications" title={t('settings.notifications')} hint={t('settings.notificationsHint')}>
      <Failure error={list.error ?? mute.error} />
      <ul className={rows}>
        {kinds.map((k) => (
          <Row
            key={k.kind}
            title={k.title || k.kind}
            text={k.app}
            deed={<Switch label={k.title || k.kind} checked={!k.muted} disabled={mute.isPending} onChange={() => mute.mutate(k)} />}
          />
        ))}
      </ul>
    </Section>
  );
}

/** metric names a limit; one this screen does not know keeps its own name. */
const metric = (t: ReturnType<typeof useT>, m: string) => (m === 'users' || m === 'storage_mb' || m === 'ai_calls' ? t(`usage.${m}`) : m);

/** Usage is where the workspace stands against its limits this month. */
function Usage() {
  const t = useT();
  const plan = usePlan();
  return (
    <Section id="usage" title={t('settings.usage')} action={<span className="text-sm text-ink-muted">{t('usage.renews', { date: renews() })}</span>}>
      {plan.isLoading && <Loading />}
      <Failure error={plan.error} />
      <div className="grid gap-x-8 gap-y-4 sm:grid-cols-[repeat(auto-fit,minmax(9rem,1fr))]">
        {plan.data?.limits?.map((l) => {
          const part = share(l);
          return (
            <div key={l.metric}>
              <h3 className="text-sm text-ink-muted">{metric(t, l.metric)}</h3>
              <p className="text-xl font-bold tabular-nums">{l.max === null ? `${l.used}` : `${l.used} / ${l.max}`}</p>
              {part !== null && (
                <div
                  className="mt-1.5 h-2 overflow-hidden rounded-full bg-muted"
                  role="progressbar"
                  aria-label={metric(t, l.metric)}
                  aria-valuenow={part}
                  aria-valuemin={0}
                  aria-valuemax={100}
                >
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
