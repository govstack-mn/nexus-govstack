import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { Invitation, Me, Member, Role, Workspace } from '../lib/types';
import type { Key } from '../lib/i18n';
import { Badge, Face, Failure, Loading, Page, card, cards, pill, primary, risky, tile, useAct } from '../ui';
import { request } from '../lib/api';
import { stamp } from '../lib/date';
import { useT } from '../lib/i18n';

/** roleKey is a role's name. */
export const roleKey: Record<Role, Key> = { owner: 'members.owner', admin: 'members.admin', member: 'members.member' };

const field = 'rounded-xl border border-line-strong bg-card px-3 py-2';
const day = (iso: string) => stamp(iso).slice(0, 10);

/**
 * Members is a team's people, as Claude's organization settings show them:
 * who is in it and with which role, the pending invitations, and an invite
 * form. An admin changes a role between admin and member, removes somebody
 * and revokes an invitation; the owner's row is fixed. Anybody else reads it
 * and may leave the team.
 */
export function Members({ me }: { me: Me }) {
  const t = useT();
  const client = useQueryClient();
  const list = useQuery({
    queryKey: ['members'],
    queryFn: () => request<{ members: Member[]; invitations?: Invitation[] }>('GET', '/workspace/members'),
  });
  const act = useAct(['members']);
  const [leaving, setLeaving] = useState<unknown>(null);
  const members = list.data?.members ?? [];
  const invitations = list.data?.invitations ?? [];

  const leave = async () => {
    if (!window.confirm(t('members.leaveConfirm', { name: me.workspace_name }))) return;
    let movedHome = false;
    try {
      // Leaving ends this workspace's sessions, so the session moves home first.
      const { workspaces } = await request<{ workspaces: Workspace[] }>('GET', '/me/workspaces');
      const home = workspaces.find((w) => w.type === 'personal');
      if (home) {
        await request('POST', '/auth/workspace', { workspace_id: home.id });
        movedHome = true;
      }
      await request('POST', `/me/workspaces/${encodeURIComponent(me.workspace_id)}/leave`);
      client.clear();
      window.location.assign('/');
    } catch (err) {
      // Refused (the last admin, say): the person is still in the team, so the
      // session goes back to it rather than staying home behind this screen.
      if (movedHome) await request('POST', '/auth/workspace', { workspace_id: me.workspace_id }).catch(() => undefined);
      setLeaving(err);
    }
  };

  return (
    <Page title={t('settings.members')} hint={t('members.hint')}>
      {me.is_admin && <Rename current={me.workspace_name} />}
      {me.is_admin && <Invite />}
      <section className="space-y-3" aria-label={t('settings.members')}>
        {list.isLoading && <Loading />}
        <Failure error={list.error ?? act.error} />
        <ul className={cards}>
          {members.map((m) => {
            const fixed = !me.is_admin || m.role === 'owner' || m.user_id === me.id;
            return (
              <li key={m.member_id} className={tile}>
                <span className="flex min-w-0 items-center gap-3">
                  <Face name={m.name || m.email} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium">
                      {m.name || m.email}
                      {m.user_id === me.id && <span className="text-ink-subtle"> ({t('members.you')})</span>}
                    </span>
                    <span className="block truncate text-sm text-ink-muted">{m.email}</span>
                    <span className="block truncate text-sm text-ink-muted">{t('members.joined', { date: day(m.joined_at) })}</span>
                  </span>
                </span>
                {fixed ? (
                  <span className="mt-auto">
                    <Badge>{t(roleKey[m.role])}</Badge>
                  </span>
                ) : (
                  <div className="mt-auto flex flex-wrap items-center justify-between gap-2">
                    <select
                      aria-label={t('members.roleOf', { name: m.name || m.email })}
                      className={field}
                      value={m.role}
                      disabled={act.isPending}
                      onChange={(e) => act.mutate({ method: 'PUT', path: `/members/${m.member_id}/role`, body: { role: e.target.value } })}
                    >
                      <option value="admin">{t('members.admin')}</option>
                      <option value="member">{t('members.member')}</option>
                    </select>
                    <button
                      type="button"
                      className={risky}
                      disabled={act.isPending}
                      onClick={() => {
                        if (window.confirm(t('members.removeConfirm', { name: m.name || m.email }))) {
                          act.mutate({ method: 'DELETE', path: `/members/${m.member_id}` });
                        }
                      }}
                    >
                      {t('members.remove')}
                    </button>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      </section>
      {invitations.length > 0 && (
        <section className="space-y-3" aria-labelledby="pending-title">
          <h2 id="pending-title" className="text-lg font-extrabold tracking-tight">
            {t('members.pending')}
          </h2>
          <ul className={cards}>
            {invitations.map((i) => (
              <li key={i.id} className={tile}>
                <span className="min-w-0">
                  <span className="block truncate font-medium">{i.email}</span>
                  <span className="block truncate text-sm text-ink-muted">
                    {t(roleKey[i.role])} · {t('members.expires', { date: day(i.expires_at) })}
                  </span>
                </span>
                <button
                  type="button"
                  className={`${risky} mt-auto self-start`}
                  disabled={act.isPending}
                  onClick={() => act.mutate({ method: 'DELETE', path: `/invitations/${i.id}` })}
                >
                  {t('members.revoke')}
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
      {!me.is_root && (
        <section className={card} aria-label={t('members.leave')}>
          <button type="button" className={`${pill} text-danger`} onClick={() => void leave()}>
            {t('members.leave')}
          </button>
          <Failure error={leaving} />
        </section>
      )}
    </Page>
  );
}

/** Rename changes the team's name, the one thing a team is besides its people. */
function Rename({ current }: { current: string }) {
  const t = useT();
  const act = useAct(['me', 'workspaces']);
  const [name, setName] = useState(current);
  const next = name.trim();
  return (
    <form
      className={card}
      aria-labelledby="team-name-title"
      onSubmit={(e) => {
        e.preventDefault();
        act.mutate({ method: 'PUT', path: '/workspace', body: { name: next } });
      }}
    >
      <h2 id="team-name-title" className="text-lg font-extrabold tracking-tight">
        {t('shell.teamName')}
      </h2>
      <div className="flex flex-wrap gap-2">
        <input
          required
          maxLength={100}
          aria-label={t('shell.teamName')}
          value={name}
          onChange={(e) => setName(e.target.value)}
          className={`${field} min-w-0 flex-1`}
        />
        <button type="submit" className={primary} disabled={act.isPending || !next || next === current}>
          {t('members.save')}
        </button>
      </div>
      <Failure error={act.error} />
    </form>
  );
}

/** Invite asks a person to join by e-mail, as an admin or a member. */
function Invite() {
  const t = useT();
  const act = useAct(['members']);
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<Role>('member');
  return (
    <form
      className={card}
      aria-labelledby="invite-title"
      onSubmit={(e) => {
        e.preventDefault();
        act.mutate({ method: 'POST', path: '/invitations', body: { email: email.trim(), role } }, { onSuccess: () => setEmail('') });
      }}
    >
      <h2 id="invite-title" className="text-lg font-extrabold tracking-tight">
        {t('members.inviteTitle')}
      </h2>
      <div className="flex flex-wrap gap-2">
        <input
          type="email"
          required
          aria-label={t('members.email')}
          placeholder={t('members.email')}
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          className={`${field} min-w-0 flex-1`}
        />
        <select aria-label={t('members.inviteRole')} className={field} value={role} onChange={(e) => setRole(e.target.value as Role)}>
          <option value="member">{t('members.member')}</option>
          <option value="admin">{t('members.admin')}</option>
        </select>
        <button type="submit" className={primary} disabled={act.isPending || !email.trim()}>
          {t('members.invite')}
        </button>
      </div>
      {act.isSuccess && <p className="text-sm text-ink-muted">{t('members.invited')}</p>}
      <Failure error={act.error} />
    </form>
  );
}
