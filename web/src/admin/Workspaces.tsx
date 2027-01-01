import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Badge, Face, Failure, Loading, Popup, Row, Section, field, pill, rowsWide, useAct } from '../ui';
import { Reason } from './Reason';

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

// Closed by its founder's deletion alone, with the reason the platform writes
// for that: an administrator may still suspend it, and has nothing to lift.
const closedByFounder = (w: Workspace) => w.scheduled_for_deletion && ['', 'deleted by its founder'].includes(w.suspension_reason);

/** Workspaces are the teams of the platform; a row opens one, to suspend it or let it go on. */
export function Workspaces() {
  const t = useT();
  const [q, setQ] = useState('');
  const [open, setOpen] = useState<string | null>(null);
  const list = useQuery({
    queryKey: ['workspaces-admin', q],
    queryFn: () => request<{ workspaces: Workspace[] }>('GET', `/admin/workspaces?q=${encodeURIComponent(q)}`),
  });
  const act = useAct(['workspaces-admin']);
  const one = list.data?.workspaces.find((w) => w.id === open);
  const close = () => setOpen(null);
  return (
    <Section title={t('admin.workspaces')}>
      <div className="space-y-3">
        <input
          type="search"
          aria-label={t('admin.findTeam')}
          placeholder={t('admin.findTeam')}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className={field}
        />
        <Failure error={list.error} />
        {list.isLoading && <Loading />}
        {list.data?.workspaces.length === 0 && <p className="text-ink-muted">{t('admin.nothing')}</p>}
        <ul className={rowsWide}>
          {list.data?.workspaces.map((w) => (
            <Row
              key={w.id}
              lead={<Face name={w.name} />}
              title={w.name}
              text={t('admin.members', { count: String(w.members) })}
              end={w.suspended_at && <Badge tone="bad">{t('admin.suspended')}</Badge>}
              onOpen={w.root ? undefined : () => setOpen(w.id)}
            />
          ))}
        </ul>
      </div>
      {one && (
        <Popup title={one.name} hint={`${one.slug} · ${t('admin.members', { count: String(one.members) })}`} onClose={close}>
          <p>
            <Badge tone={one.suspended_at ? 'bad' : 'good'}>{t(one.suspended_at ? 'admin.suspended' : 'admin.active')}</Badge>
          </p>
          {one.suspended_at && one.suspension_reason && <p className="wrap-anywhere">{one.suspension_reason}</p>}
          <Failure error={act.error} />
          {one.suspended_at && !closedByFounder(one) ? (
            <button
              type="button"
              className={pill}
              disabled={act.isPending}
              onClick={() => act.mutate({ method: 'DELETE', path: `/admin/workspaces/${one.id}/suspension` }, { onSuccess: close })}
            >
              {t('admin.resume')}
            </button>
          ) : (
            <Reason
              label={t('admin.suspend')}
              busy={act.isPending}
              onSubmit={(reason) => act.mutate({ method: 'POST', path: `/admin/workspaces/${one.id}/suspension`, body: { reason } }, { onSuccess: close })}
            />
          )}
        </Popup>
      )}
    </Section>
  );
}
