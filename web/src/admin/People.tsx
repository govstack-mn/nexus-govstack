import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Badge, Face, Failure, Loading, Popup, Row, Section, Sure, Switcher, field, pill, risky, rowsWide, useAct } from '../ui';
import { Reason } from './Reason';

type Holder = { id: string; email: string; name: string };
type Person = Holder & { active: boolean; is_admin: boolean };

/** The deployment's two rights, each with the list of who has it. */
const rights = [
  { id: 'admins', name: 'admin.rightAdmin', text: 'admin.rightAdminText' },
  { id: 'developers', name: 'admin.rightDeveloper', text: 'admin.rightDeveloperText' },
] as const;
type Right = (typeof rights)[number]['id'];

const useHolders = (of: Right) =>
  useQuery({ queryKey: [of], queryFn: () => request<Partial<Record<Right, Holder[]>>>('GET', `/admin/${of}`), retry: false, select: (d) => d[of] ?? [] });

/** useFound is who a search finds: by name in either alphabet, whole registration number or address. */
const useFound = (q: string) =>
  useQuery({
    queryKey: ['people', q.trim()],
    queryFn: () => request<{ users: Person[] }>('POST', '/admin/users/search', { q: q.trim() }),
    enabled: q.trim().length >= 2,
  });

/**
 * People are the accounts of the platform in one list: those with a right until
 * something is typed, then whoever is found. A row opens the person: their
 * rights, given and taken there, and the lock of their account.
 */
export function People({ first }: { first?: string | null }) {
  const t = useT();
  const [q, setQ] = useState('');
  const [show, setShow] = useState<Right | 'all'>(rights.find((r) => r.id === first)?.id ?? 'all');
  const [open, setOpen] = useState<Holder | null>(null);
  const lists = { admins: useHolders('admins'), developers: useHolders('developers') };
  const found = useFound(q);
  const searching = q.trim().length >= 2;
  const held = (p: Holder) => rights.filter((r) => lists[r.id].data?.some((h) => h.id === p.id));
  const all: Holder[] = [...(lists.admins.data ?? []), ...(lists.developers.data ?? [])].filter((p, i, every) => every.findIndex((o) => o.id === p.id) === i);
  const listed: (Holder & { active?: boolean })[] = searching ? (found.data?.users ?? []) : show === 'all' ? all : (lists[show].data ?? []);
  return (
    <Section title={t(searching ? 'admin.found' : 'admin.holders')}>
      <div className="space-y-3">
        <input
          type="search"
          aria-label={t('admin.findPerson')}
          placeholder={t('admin.findPerson')}
          title={t('admin.typeToFind')}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className={field}
        />
        {!searching && (
          <Switcher
            label={t('admin.holders')}
            value={show}
            onChange={setShow}
            options={[
              { id: 'all', text: t('develop.all'), count: all.length },
              ...rights.map((r) => ({ id: r.id, text: t(r.name), count: lists[r.id].data?.length ?? 0 })),
            ]}
          />
        )}
        <Failure error={lists.admins.error ?? lists.developers.error ?? found.error} />
        {(searching ? found.isLoading : lists.admins.isLoading) && <Loading />}
        {searching && listed.length === 0 && found.isSuccess && <p className="text-ink-muted">{t('admin.nothing')}</p>}
        <ul className={rowsWide}>
          {listed.map((p) => (
            <Row
              key={p.id}
              lead={<Face name={p.name || p.email} />}
              title={p.name || p.email}
              text={
                <>
                  {p.email}
                  {(p.active === false || held(p).length > 0) && (
                    <span className="mt-1 flex flex-wrap gap-1">
                      {p.active === false && <Badge tone="bad">{t('admin.locked')}</Badge>}
                      {held(p).map((r) => (
                        <Badge key={r.id} tone="good">
                          {t(r.name)}
                        </Badge>
                      ))}
                    </span>
                  )}
                </>
              }
              onOpen={() => setOpen(p)}
            />
          ))}
        </ul>
      </div>
      {open && <One person={open} holds={held(open).map((r) => r.id)} onClose={() => setOpen(null)} />}
    </Section>
  );
}

function One({ person, holds, onClose }: { person: Holder; holds: Right[]; onClose: () => void }) {
  const t = useT();
  const act = useAct(['admins', 'developers', 'people']);
  // Who holds a right is listed without the state of the account.
  const account = useFound(person.email);
  const now = account.data?.users.find((p) => p.id === person.id);
  return (
    <Popup title={person.name || person.email} hint={person.email} onClose={onClose}>
      <Failure error={act.error ?? account.error} />
      <ul className="space-y-3">
        {rights.map((r) => {
          const has = holds.includes(r.id);
          return (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-3 border-b border-line pb-3">
              <div className="min-w-0 flex-1 basis-48">
                <h3 className="font-semibold">
                  {t(r.name)} {has && <Badge tone="good">{t('admin.holds')}</Badge>}
                </h3>
                <p className="text-sm text-ink-muted">{t(r.text)}</p>
              </div>
              {(has || now?.active) && (
                <Sure
                  key={String(has)}
                  label={t(has ? 'admin.revoke' : 'admin.grant')}
                  question={t(has ? 'admin.revokeSure' : 'admin.grantSure', { right: t(r.name) })}
                  look={has ? risky : pill}
                  disabled={act.isPending}
                  onYes={() =>
                    act.mutate(
                      has
                        ? { method: 'DELETE', path: `/admin/${r.id}/${person.id}` }
                        : { method: 'POST', path: `/admin/${r.id}`, body: { email: person.email } },
                    )
                  }
                />
              )}
            </li>
          );
        })}
      </ul>
      {account.isLoading && <Loading />}
      {now && (
        <section className="space-y-2">
          <h3 className="font-semibold">
            {t('admin.account')} <Badge tone={now.active ? 'good' : 'bad'}>{t(now.active ? 'admin.active' : 'admin.locked')}</Badge>
          </h3>
          {now.active ? (
            <Reason
              label={t('admin.lock')}
              busy={act.isPending}
              onSubmit={(reason) => act.mutate({ method: 'POST', path: `/admin/users/${now.id}/lock`, body: { reason } })}
            />
          ) : (
            <button
              type="button"
              className={pill}
              disabled={act.isPending}
              onClick={() => act.mutate({ method: 'DELETE', path: `/admin/users/${now.id}/lock` })}
            >
              {t('admin.unlock')}
            </button>
          )}
        </section>
      )}
    </Popup>
  );
}
