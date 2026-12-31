import { Navigate, useParams } from 'react-router';
import { useAtom } from 'jotai';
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
import { isLook, lookAtom, looks, themeAtom, type Look, type Theme } from '../lib/theme';
import { usePlatform, type Place } from '../lib/platform';
import { request } from '../lib/api';
import { settingsPath } from './path';
import { Badge, Face, Loading, Page, Switch, Up, Way, card, cards, tile } from '../ui';
import { Members, roleKey } from './Members';

/** of is the place a part belongs to: a platform without it does not have the part either. */
type Section = { id: string; icon: IconName; label: Key; text: Key; group: Key | ''; Page: ComponentType<{ me: Me }>; of?: Place };

/** sections are the parts of the settings, in the order and groups the left side lists them. */
const sections: Section[] = [
  { id: 'general', icon: 'sliders', label: 'settings.general', text: 'settings.generalText', group: '', Page: General },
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

const select = 'rounded-xl border border-line-strong bg-card px-3 py-2';

/** General is who is signed in and how the screen looks. */
function General({ me }: { me: Me }) {
  const t = useT();
  const [theme, setTheme] = useAtom(themeAtom);
  const [own, setOwn] = useAtom(lookAtom);
  const platform = usePlatform();
  const worn = isLook(own) ? own : isLook(platform.look) ? platform.look : 'bold';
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
      <section className={card} aria-label={t('settings.look')}>
        <fieldset>
          <legend>{t('settings.design')}</legend>
          <div className="mt-2 grid gap-3 sm:grid-cols-2">
            {looks.map((l) => (
              <label
                key={l}
                className="cursor-pointer rounded-2xl border border-line-strong p-3 has-checked:border-link has-checked:ring-1 has-checked:ring-link"
              >
                <Sample look={l} />
                <span className="mt-2 flex items-center gap-2 font-medium">
                  <input type="radio" name="look" className="size-5 accent-primary" checked={worn === l} onChange={() => setOwn(l)} />
                  {t(`settings.design.${l}`)}
                </span>
              </label>
            ))}
          </div>
          {own !== '' && (
            <button type="button" className="mt-2 text-sm text-link underline" onClick={() => setOwn('')}>
              {t('settings.designPlatform')}
            </button>
          )}
        </fieldset>
        <label className="flex flex-wrap items-center justify-between gap-3">
          <span>{t('settings.theme')}</span>
          <select className={select} value={theme} onChange={(e) => setTheme(e.target.value as Theme)}>
            <option value="system">{t('settings.themeSystem')}</option>
            <option value="light">{t('settings.themeLight')}</option>
            <option value="dark">{t('settings.themeDark')}</option>
          </select>
        </label>
      </section>
    </Page>
  );
}

/** Sample is a look in small: its band, a card and its button, in its own colours whatever the page wears. */
function Sample({ look }: { look: Look }) {
  const bold = look === 'bold';
  return (
    <svg viewBox="0 0 160 72" aria-hidden className="w-full rounded-lg">
      <rect width="160" height="72" fill={bold ? '#f6f7f9' : '#f5f7fc'} />
      {!bold && <circle cx="150" cy="4" r="36" fill="#e58a00" opacity=".16" />}
      {!bold && <circle cx="4" cy="66" r="34" fill="#1869eb" opacity=".16" />}
      <rect
        width={bold ? 160 : 148}
        height="14"
        x={bold ? 0 : 6}
        y={bold ? 0 : 5}
        rx={bold ? 0 : 5}
        fill={bold ? '#0a43e0' : '#fff'}
        stroke={bold ? 'none' : '#e3e8f3'}
      />
      <path
        d={
          bold
            ? 'M28 24h104a7 7 0 0 1 7 7v27a7 7 0 0 1-7 7H22V31a7 7 0 0 1 6-7Z'
            : 'M29 26h102a7 7 0 0 1 7 7v25a7 7 0 0 1-7 7H29a7 7 0 0 1-7-7V33a7 7 0 0 1 7-7Z'
        }
        fill="#fff"
        stroke={bold ? '#dee0e5' : '#e3e8f3'}
      />
      <rect x="31" y="33" width="56" height="6" rx="3" fill={bold ? '#17181c' : '#0f1a4a'} />
      <rect x="31" y="44" width="40" height="4" rx="2" fill={bold ? '#585c66' : '#5f6989'} />
      <rect x="98" y="47" width="32" height="11" rx={bold ? 4 : 5} fill={bold ? '#0a43e0' : '#1869eb'} />
    </svg>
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
