import { useState, type ReactNode } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { useT, type Key } from '../lib/i18n';
import { ApiError, request } from '../lib/api';
import { Badge, Face, Failure, Way, cards, pill, primary, risky, tile, useAct } from '../ui';
import { Head, Reason } from './parts';
import { Credentials, Settings } from './Settings';
import { Store } from './Store';

type Admin = { id: string; email: string; name: string };
type Workspace = {
  id: string;
  name: string;
  slug: string;
  root: boolean;
  members: number;
  suspended_at: string | null;
  suspension_reason: string;
  scheduled_for_deletion: boolean;
};
type Person = {
  id: string;
  email: string;
  name: string;
  active: boolean;
  is_admin: boolean;
};

// Closed by its founder's deletion alone, with the reason the platform writes
// for that: an administrator may still suspend it, and has nothing to lift.
const closedByFounder = (w: Workspace) => w.scheduled_for_deletion && ['', 'deleted by its founder'].includes(w.suspension_reason);

const sections = [
  ['admins', 'shield', 'admin.admins', 'admin.adminsText', Admins],
  ['developers', 'code', 'admin.developers', 'admin.developersText', Developers],
  ['people', 'users', 'admin.users', 'admin.usersText', People],
  ['workspaces', 'building', 'admin.workspaces', 'admin.workspacesText', Workspaces],
  ['store', 'store', 'admin.store', 'admin.storeText', Store],
  ['settings', 'sliders', 'admin.settings', 'admin.settingsText', Settings],
  ['keys', 'key', 'admin.credentials', 'admin.credentialsText', Credentials],
] as const;

/**
 * Admin is the deployment administrator's screen: a card for each part, and
 * the part chosen in the address (?part=), so a reload or a shared link lands
 * on it.
 */
export function Admin() {
  const t = useT();
  const [params] = useSearchParams();
  const Part = sections.find(([id]) => id === params.get('part'))?.[4];
  // The administration's own gate: a password alone, or a sign-in a working
  // day old, is turned away before any part loads.
  const gate = useQuery({
    queryKey: ['admin-gate'],
    queryFn: () => request<{ admins: Admin[] }>('GET', '/admin/admins'),
    retry: false,
  });
  const code = gate.error instanceof ApiError ? gate.error.code : '';
  return (
    <main className="h-full overflow-y-auto bg-page">
      <div className="mx-auto max-w-6xl space-y-6 p-4 md:p-6">
        {code === 'second_factor_required' ? (
          <div role="alert" className="space-y-3 rounded-card border border-highlight bg-warn-soft p-5">
            <p>{t('admin.secondFactor')}</p>
            <Link to="/settings/security" className="inline-block rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-white hover:bg-primary-strong">
              {t('admin.secondFactorAction')}
            </Link>
          </div>
        ) : code === 'fresh_sign_in_required' ? (
          <p role="alert" className="rounded-card border border-highlight bg-warn-soft p-5">
            {t('admin.signInAgain')}
          </p>
        ) : Part ? (
          <Part />
        ) : (
          <>
            <h1 className="text-3xl font-extrabold tracking-tight">{t('admin.title')}</h1>
            <nav aria-label={t('admin.title')} className={cards}>
              {sections.map(([id, icon, label, text]) => (
                <Way key={id} to={`/admin?part=${id}`} icon={icon} title={t(label)} text={t(text)} />
              ))}
            </nav>
          </>
        )}
      </div>
    </main>
  );
}

const search = 'w-full rounded-xl border border-line-strong bg-card px-3 py-2';

/** Who is the top of a person's or a team's card. */
function Who({ name, text, badge }: { name: string; text: string; badge?: ReactNode }) {
  return (
    <div className="flex items-start gap-3">
      <Face name={name} />
      <div className="min-w-0 flex-1">
        <p className="truncate font-bold">{name}</p>
        <p className="truncate text-sm text-ink-muted">{text}</p>
        {badge && <p className="mt-2">{badge}</p>}
      </div>
    </div>
  );
}

function Admins() {
  return <Holders of="admins" title="admin.admins" text="admin.adminsText" />;
}
function Developers() {
  return <Holders of="developers" title="admin.developers" text="admin.developersText" />;
}

/** Holders are the people with one of the deployment's rights: given by address, taken away on the card. */
function Holders({ of, title, text }: { of: 'admins' | 'developers'; title: Key; text: Key }) {
  const t = useT();
  const [email, setEmail] = useState('');
  const list = useQuery({
    queryKey: [of],
    queryFn: () => request<Partial<Record<typeof of, Admin[]>>>('GET', `/admin/${of}`),
    retry: false,
  });
  const act = useAct([of, 'people']);
  return (
    <>
      <Head title={t(title)} hint={t(text)} />
      <form
        className="flex flex-wrap gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          act.mutate({ method: 'POST', path: `/admin/${of}`, body: { email: email.trim() } }, { onSuccess: () => setEmail('') });
        }}
      >
        <input
          type="email"
          aria-label={t('signin.email')}
          placeholder="name@example.mn"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className="min-w-48 flex-1 rounded-xl border border-line-strong bg-card px-3 py-2"
        />
        <button type="submit" className={primary} disabled={!email.includes('@') || act.isPending}>
          {t('admin.grant')}
        </button>
      </form>
      <Failure error={list.error ?? act.error} />
      <ul className={cards}>
        {list.data?.[of]?.map((a) => (
          <li key={a.id} className={tile}>
            <Who name={a.name || a.email} text={a.email} />
            <button
              type="button"
              className={`${risky} mt-auto self-start`}
              disabled={act.isPending}
              aria-label={`${t('admin.revoke')}: ${a.name || a.email}`}
              onClick={() => act.mutate({ method: 'DELETE', path: `/admin/${of}/${a.id}` })}
            >
              {t('admin.revoke')}
            </button>
          </li>
        ))}
      </ul>
    </>
  );
}

function Workspaces() {
  const t = useT();
  const [q, setQ] = useState('');
  const list = useQuery({
    queryKey: ['workspaces-admin', q],
    queryFn: () => request<{ workspaces: Workspace[] }>('GET', `/admin/workspaces?q=${encodeURIComponent(q)}`),
  });
  const act = useAct(['workspaces-admin']);
  return (
    <>
      <Head title={t('admin.workspaces')} hint={t('admin.workspacesText')} />
      <input type="search" aria-label={t('admin.search')} placeholder={t('admin.search')} value={q} onChange={(e) => setQ(e.target.value)} className={search} />
      <Failure error={list.error ?? act.error} />
      <ul className={cards}>
        {list.data?.workspaces.map((w) => (
          <li key={w.id} className={tile}>
            <Who
              name={w.name}
              text={t('admin.members', { count: String(w.members) })}
              badge={<Badge tone={w.suspended_at ? 'bad' : 'good'}>{t(w.suspended_at ? 'admin.suspended' : 'admin.active')}</Badge>}
            />
            {w.root ? null : (
              <div className="mt-auto">
                {w.suspended_at && !closedByFounder(w) ? (
                  <button
                    type="button"
                    className={pill}
                    disabled={act.isPending}
                    onClick={() => act.mutate({ method: 'DELETE', path: `/admin/workspaces/${w.id}/suspension` })}
                  >
                    {t('admin.resume')}
                  </button>
                ) : (
                  <Reason
                    label={t('admin.suspend')}
                    onSubmit={(reason) => act.mutate({ method: 'POST', path: `/admin/workspaces/${w.id}/suspension`, body: { reason } })}
                  />
                )}
              </div>
            )}
          </li>
        ))}
      </ul>
    </>
  );
}

function People() {
  const t = useT();
  const [q, setQ] = useState('');
  const list = useQuery({
    queryKey: ['people', q],
    queryFn: () => request<{ users: Person[] }>('POST', '/admin/users/search', { q }),
    enabled: q.trim().length >= 2,
  });
  const act = useAct(['people']);
  return (
    <>
      <Head title={t('admin.users')} hint={t('admin.usersText')} />
      <input type="search" aria-label={t('admin.search')} placeholder={t('admin.search')} value={q} onChange={(e) => setQ(e.target.value)} className={search} />
      <Failure error={list.error ?? act.error} />
      {q.trim().length < 2 && <p className="text-ink-muted">{t('admin.typeToFind')}</p>}
      {list.data?.users.length === 0 && <p className="text-ink-muted">{t('admin.nothing')}</p>}
      <ul className={cards}>
        {list.data?.users.map((p) => (
          <li key={p.id} className={tile}>
            <Who
              name={p.name || p.email}
              text={p.email}
              badge={<Badge tone={p.active ? 'good' : 'bad'}>{t(p.active ? 'admin.active' : 'admin.locked')}</Badge>}
            />
            <div className="mt-auto">
              {p.active ? (
                <Reason label={t('admin.lock')} onSubmit={(reason) => act.mutate({ method: 'POST', path: `/admin/users/${p.id}/lock`, body: { reason } })} />
              ) : (
                <button
                  type="button"
                  className={pill}
                  disabled={act.isPending}
                  onClick={() => act.mutate({ method: 'DELETE', path: `/admin/users/${p.id}/lock` })}
                >
                  {t('admin.unlock')}
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
    </>
  );
}
