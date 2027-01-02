import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { Invitation, Me, Member, Role, Workspace } from '../lib/types';
import type { Key } from '../lib/i18n';
import { Badge, Face, Failure, Labelled, Loading, Popup, Row, Section, Sure, field, pill, primary, risky, rowsWide, useAct } from '../ui';
import { request } from '../lib/api';
import { stamp } from '../lib/date';
import { useT } from '../lib/i18n';
import { usePageAction } from '../home/page';

/** roleKey is a role's name. */
export const roleKey: Record<Role, Key> = { owner: 'members.owner', admin: 'members.admin', member: 'members.member' };

const day = (iso: string) => stamp(iso).slice(0, 10);

/**
 * Members is a team's people and those invited, in one list. An admin opens a
 * row to change a role between admin and member, to remove somebody or to take
 * an invitation back; the owner's row is fixed. Anybody else reads it and may
 * leave the team.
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
  // What is open over the list: a deed, or the id of a member or an invitation.
  const [open, setOpen] = useState<string | null>(null);
  const close = () => setOpen(null);
  const members = list.data?.members ?? [];
  const invitations = list.data?.invitations ?? [];
  const fixed = (m: Member) => !me.is_admin || m.role === 'owner' || m.user_id === me.id;
  const member = members.find((m) => m.member_id === open);
  const invited = invitations.find((i) => i.id === open);

  const leave = async () => {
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

  usePageAction({
    todo: [
      me.is_admin && members.length === 1 && { icon: 'users', text: t('home.invite'), onPress: () => setOpen('invite') },
      ...invitations.slice(0, 3).map((i) => ({ icon: 'clock' as const, text: t('action.invited', { name: i.email }), onPress: () => setOpen(i.id) })),
    ],
    deeds: me.is_admin
      ? [
          members.length > 1 && { icon: 'users', text: t('members.inviteTitle'), onPress: () => setOpen('invite') },
          { icon: 'building', text: t('action.rename'), onPress: () => setOpen('name') },
        ]
      : [],
  });

  return (
    <Section
      id="members"
      title={t('settings.members')}
      action={
        <div className="flex flex-wrap gap-2">
          {!me.is_root && (
            <button type="button" className={risky} onClick={() => setOpen('leave')}>
              {t('members.leave')}
            </button>
          )}
          {me.is_admin && (
            <>
              <button type="button" className={pill} onClick={() => setOpen('name')}>
                {t('shell.teamName')}
              </button>
              <button type="button" className={primary} onClick={() => setOpen('invite')}>
                {t('members.inviteTitle')}
              </button>
            </>
          )}
        </div>
      }
    >
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <ul className={rowsWide}>
        {members.map((m) => (
          <Row
            key={m.member_id}
            lead={<Face name={m.name || m.email} />}
            title={`${m.name || m.email}${m.user_id === me.id ? ` (${t('members.you')})` : ''}`}
            text={m.email}
            end={<Badge>{t(roleKey[m.role])}</Badge>}
            onOpen={fixed(m) ? undefined : () => setOpen(m.member_id)}
          />
        ))}
        {invitations.map((i) => (
          <Row
            key={i.id}
            lead={<Face name={i.email} />}
            title={i.email}
            text={`${t(roleKey[i.role])} · ${t('members.expires', { date: day(i.expires_at) })}`}
            end={<Badge tone="warn">{t('members.pending')}</Badge>}
            onOpen={me.is_admin ? () => setOpen(i.id) : undefined}
          />
        ))}
      </ul>
      {member && (
        <Popup title={member.name || member.email} hint={`${member.email} · ${t('members.joined', { date: day(member.joined_at) })}`} onClose={close}>
          <Labelled text={t('members.role')}>
            <select
              className={field}
              value={member.role}
              disabled={act.isPending}
              onChange={(e) => act.mutate({ method: 'PUT', path: `/members/${member.member_id}/role`, body: { role: e.target.value } })}
            >
              <option value="admin">{t('members.admin')}</option>
              <option value="member">{t('members.member')}</option>
            </select>
          </Labelled>
          <Failure error={act.error} />
          <Sure
            label={t('members.remove')}
            question={t('members.removeConfirm', { name: member.name || member.email })}
            disabled={act.isPending}
            onYes={() => act.mutate({ method: 'DELETE', path: `/members/${member.member_id}` }, { onSuccess: close })}
          />
        </Popup>
      )}
      {invited && (
        <Popup title={invited.email} hint={`${t(roleKey[invited.role])} · ${t('members.expires', { date: day(invited.expires_at) })}`} onClose={close}>
          <Failure error={act.error} />
          <button
            type="button"
            className={risky}
            disabled={act.isPending}
            onClick={() => act.mutate({ method: 'DELETE', path: `/invitations/${invited.id}` }, { onSuccess: close })}
          >
            {t('members.revoke')}
          </button>
        </Popup>
      )}
      {open === 'invite' && <Invite onClose={close} />}
      {open === 'name' && <Rename current={me.workspace_name} onClose={close} />}
      {open === 'leave' && (
        <Popup title={t('members.leave')} hint={t('members.leaveConfirm', { name: me.workspace_name })} onClose={close}>
          <Failure error={leaving} />
          <div className="flex gap-2">
            <button type="button" className={risky} onClick={() => void leave()}>
              {t('members.leaveYes')}
            </button>
            <button type="button" className={pill} onClick={close}>
              {t('common.cancel')}
            </button>
          </div>
        </Popup>
      )}
    </Section>
  );
}

/** Rename changes the team's name, the one thing a team is besides its people. */
function Rename({ current, onClose }: { current: string; onClose: () => void }) {
  const t = useT();
  const act = useAct(['me', 'workspaces']);
  const [name, setName] = useState(current);
  const next = name.trim();
  return (
    <Popup title={t('shell.teamName')} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          act.mutate({ method: 'PUT', path: '/workspace', body: { name: next } }, { onSuccess: onClose });
        }}
      >
        <input required maxLength={100} aria-label={t('shell.teamName')} value={name} onChange={(e) => setName(e.target.value)} className={field} />
        <Failure error={act.error} />
        <button type="submit" className={primary} disabled={act.isPending || !next || next === current}>
          {t('members.save')}
        </button>
      </form>
    </Popup>
  );
}

/** Invite asks a person to join by e-mail, as an admin or a member; it stays open for the next one. */
function Invite({ onClose }: { onClose: () => void }) {
  const t = useT();
  const act = useAct(['members']);
  const [email, setEmail] = useState('');
  const [role, setRole] = useState<Role>('member');
  return (
    <Popup title={t('members.inviteTitle')} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          act.mutate({ method: 'POST', path: '/invitations', body: { email: email.trim(), role } }, { onSuccess: () => setEmail('') });
        }}
      >
        <Labelled text={t('members.email')}>
          <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} className={field} />
        </Labelled>
        <Labelled text={t('members.role')}>
          <select className={field} value={role} onChange={(e) => setRole(e.target.value as Role)}>
            <option value="member">{t('members.member')}</option>
            <option value="admin">{t('members.admin')}</option>
          </select>
        </Labelled>
        {act.isSuccess && <p role="status">{t('members.invited')}</p>}
        <Failure error={act.error} />
        <button type="submit" className={primary} disabled={act.isPending || !email.trim()}>
          {t('members.invite')}
        </button>
      </form>
    </Popup>
  );
}
