import { Navigate, useParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { ComponentType } from 'react';
import type { Me } from '../lib/types';
import type { IconName } from '../shell/icons';
import { errorText, useT } from '../lib/i18n';
import type { Key } from '../lib/i18n';
import { Preferences } from '../preferences/Preferences';
import { Connectors, useAttention } from '../connectors/Connectors';
import { Security } from '../security/Security';
import { Archive } from '../archive/Archive';
import { renews, share, usePlan } from './plan';
import { usePlatform, type Place } from '../lib/platform';
import { request } from '../lib/api';
import { settingsPath } from './path';
import { Badge, Face, Loading, Page, Switch, Up, Way, card, cards, tile } from '../ui';
import { Members, roleKey } from './Members';
import { LookPage } from './Look';

/** of is the place a part belongs to: a platform without it does not have the part either. */
type Section = { id: string; icon: IconName; label: Key; text: Key; group: Key | ''; Page: ComponentType<{ me: Me }>; of?: Place };

/** sections are the parts of the settings, in the order and groups the left side lists them. */
const sections: Section[] = [
  { id: 'general', icon: 'sliders', label: 'settings.general', text: 'settings.generalText', group: '', Page: General },
  { id: 'look', icon: 'palette', label: 'settings.look', text: 'settings.lookText', group: '', Page: LookPage },
  { id: 'notifications', icon: 'bell', label: 'settings.notifications', text: 'settings.notificationsText', group: '', Page: Notifications },
  { id: 'members', icon: 'users', label: 'settings.members', text: 'settings.membersText', group: '', Page: Members },
  { id: 'usage', icon: 'gauge', label: 'settings.usage', text: 'settings.usageText', group: '', Page: Usage, of: 'assistant' },
  { id: 'security', icon: 'key', label: 'shell.security', text: 'settings.securityText', group: '', Page: () => <Security /> },
  {
    id: 'instructions',
    icon: 'note',
    label: 'settings.instructions',
    text: 'settings.instructionsText',
    group: 'settings.assistant',
    Page: Preferences,
    of: 'assistant',
  },
  {
    id: 'connectors',
    icon: 'plug',
    label: 'shell.connectors',
    text: 'settings.connectorsText',
    group: 'settings.assistant',
    Page: Connectors,
    of: 'assistant',
  },
  {
    id: 'archive',
    icon: 'archive',
    label: 'archive.title',
    text: 'settings.archiveText',
    group: 'settings.assistant',
    Page: () => <Archive />,
    of: 'assistant',
  },
];

/**
 * Settings is everything about the person and their assistant: a card for
 * each part, in groups, and the part chosen in the address (/settings/:part).
 */
export function Settings({ me }: { me: Me }) {
  const t = useT();
  const { part } = useParams();
  const attention = useAttention();
  const platform = usePlatform();
  // Members is a team's: a personal workspace has nobody else in it.
  const mine = sections.filter((s) => (s.id !== 'members' || me.workspace_type === 'team') && (!s.of || platform.has(s.of)));
  const current = mine.find((s) => s.id === part);
  if (part && !current) return <Navigate to="/settings" replace />;
  if (current) {
    return (
      <main className="flex h-full flex-col bg-page">
        <div className="mx-auto w-full max-w-6xl shrink-0 px-4 pt-3 md:px-6">
          <Up to="/settings">{t('settings.title')}</Up>
        </div>
        <div className="min-h-0 flex-1">
          <current.Page me={me} />
        </div>
      </main>
    );
  }
  return (
    <main className="h-full overflow-y-auto bg-page">
      <div className="mx-auto max-w-6xl space-y-6 p-4 md:p-6">
        <header className="flex items-center gap-4">
          <Face name={me.name || me.email} />
          <div className="min-w-0">
            <h1 className="text-3xl font-extrabold tracking-tight">{t('settings.title')}</h1>
            <p className="truncate text-ink-muted">
              {me.name || me.email}
              {' · '}
              {me.workspace_type === 'personal'
                ? t('shell.personal')
                : `${me.workspace_name} · ${t(roleKey[me.is_root ? 'owner' : me.is_admin ? 'admin' : 'member'])}`}
            </p>
          </div>
        </header>
        {[...new Set(mine.map((s) => s.group))].map((g) => (
          <nav key={g} aria-label={t(g || 'settings.title')} className="space-y-3">
            {g !== '' && <h2 className="text-lg font-bold">{t(g)}</h2>}
            <div className={cards}>
              {mine
                .filter((s) => s.group === g)
                .map((s) => (
                  <Way
                    key={s.id}
                    to={settingsPath(s.id)}
                    icon={s.icon}
                    title={t(s.label)}
                    text={t(s.text)}
                    badge={s.id === 'connectors' && attention > 0 && <Badge tone="warn">{t('connectors.needsSignIn')}</Badge>}
                  />
                ))}
              {g === '' && <Way to="/account/received" icon="download" title={t('received.title')} text={t('settings.receivedText')} />}
              {g === '' && me.administers && <Way to="/admin" icon="shield" title={t('shell.admin')} text={t('settings.adminText')} />}
            </div>
          </nav>
        ))}
      </div>
    </main>
  );
}

/** General is who is signed in. */
function General({ me }: { me: Me }) {
  const t = useT();
  return (
    <Page title={t('settings.general')}>
      <section className={card} aria-label={t('shell.account')}>
        <dl className="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[10rem_1fr]">
          <dt className="text-ink-muted">{t('settings.name')}</dt>
          <dd>{me.name || '—'}</dd>
          <dt className="text-ink-muted">{t('settings.email')}</dt>
          <dd className="break-all">{me.email}</dd>
          <dt className="text-ink-muted">{t('settings.workspace')}</dt>
          <dd>{me.workspace_type === 'personal' ? t('shell.personal') : me.workspace_name}</dd>
        </dl>
      </section>
    </Page>
  );
}

type Kind = { kind: string; app: string; title: string; send_email: boolean; muted: boolean };

/** Notifications is which kinds of message also come by e-mail. */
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
  return (
    <Page title={t('settings.notifications')} hint={t('settings.notificationsHint')}>
      {list.isLoading && <Loading />}
      {(list.error ?? mute.error) && <p className="text-sm text-danger">{errorText(t, list.error ?? mute.error)}</p>}
      {list.isSuccess && kinds.length === 0 && <p className="text-ink-muted">{t('settings.notificationsEmpty')}</p>}
      <ul className={cards}>
        {kinds.map((k) => (
          <li key={k.kind} className={tile}>
            <div className="flex items-start justify-between gap-3">
              <h2 className="min-w-0 font-bold wrap-anywhere">{k.title || k.kind}</h2>
              <Switch label={k.title || k.kind} checked={!k.muted} disabled={mute.isPending} onChange={() => mute.mutate(k)} />
            </div>
            <p className="text-sm text-ink-muted">{k.app}</p>
          </li>
        ))}
      </ul>
    </Page>
  );
}

/** metric names a limit; one this screen does not know keeps its own name. */
const metric = (t: ReturnType<typeof useT>, m: string) => (m === 'users' || m === 'storage_mb' || m === 'ai_calls' ? t(`usage.${m}`) : m);

/** Usage is where the workspace stands against its limits this month. */
function Usage() {
  const t = useT();
  const plan = usePlan();
  return (
    <Page title={t('settings.usage')} hint={t('settings.usageHint', { date: renews() })}>
      {plan.isLoading && <Loading />}
      {plan.error && <p className="text-sm text-danger">{errorText(t, plan.error)}</p>}
      <section className={cards} aria-label={t('settings.usage')}>
        {plan.data?.limits.map((l) => {
          const part = share(l);
          return (
            <div key={l.metric} className={tile}>
              <div>
                <h2 className="text-ink-muted">{metric(t, l.metric)}</h2>
                <p className="mt-1 text-2xl font-bold tabular-nums">{l.max === null ? `${l.used}` : `${l.used} / ${l.max}`}</p>
              </div>
              {part !== null && (
                <div
                  className="h-2.5 overflow-hidden rounded-full bg-muted"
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
      </section>
    </Page>
  );
}
