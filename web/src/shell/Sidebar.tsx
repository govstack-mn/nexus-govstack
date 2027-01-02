import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { Me, Workspace } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { useWorn } from '../look/wear';
import { Places } from '../gerege/Places';
import { Menu } from './Menu';
import { Invites } from './Invites';
import { Icon } from './icons';
import { Failure, pill, primary } from '../ui';

/** Sidebar is the menu of a phone: the places. With the assistant it is the assistant's own (chat/Panel.tsx). */
export function Sidebar({ me }: { me: Me }) {
  const gerege = useWorn().look === 'gerege';
  return <div className="flex h-full flex-col gap-3 overflow-y-auto p-3">{gerege ? <Places me={me} /> : <Menu me={me} />}</div>;
}

/** Offers are the invitations to other workspaces; joining one moves there. */
export function Offers() {
  const client = useQueryClient();
  return <Invites onJoined={(id) => switchTo(id, () => client.clear())} />;
}

/** switchTo makes another workspace the session's and starts the shell afresh there. */
async function switchTo(id: string, clear: () => void) {
  await request('POST', '/auth/workspace', { workspace_id: id });
  // Everything shown belonged to the other workspace.
  clear();
  window.location.assign('/');
}

/** useTeams are the person's teams and the way into another one. */
export function useTeams(me: Me) {
  const t = useT();
  const client = useQueryClient();
  const [error, setError] = useState<unknown>(null);
  const { data } = useQuery({
    queryKey: ['workspaces'],
    queryFn: () => request<{ current: string; workspaces: Workspace[] }>('GET', '/me/workspaces'),
  });
  const listed = data?.workspaces ?? [];
  const workspaces = listed.length > 0 ? listed : [{ id: me.workspace_id, name: me.workspace_name, type: me.workspace_type }];
  const enter = (id: string) => switchTo(id, () => client.clear());
  return {
    teams: workspaces.map((w) => ({ id: w.id, type: w.type, name: w.type === 'personal' ? t('shell.personal') : w.name })),
    enter,
    change: (id: string) => {
      setError(null);
      enter(id).catch(setError);
    },
    error,
  };
}

/** WorkspaceSwitcher is the part of the person's menu with their teams: a press goes into another one, and the last line starts a new one. */
export function WorkspaceSwitcher({ me, close }: { me: Me; close: () => void }) {
  const t = useT();
  const [creating, setCreating] = useState(false);
  const { teams, enter, change, error } = useTeams(me);
  return (
    <div className="frame-teams" role="group" aria-label={t('shell.workspace')}>
      <p aria-hidden>{t('shell.teams')}</p>
      <div>
        {teams.map((one) => {
          const here = one.id === me.workspace_id;
          return (
            <button key={one.id} type="button" role="menuitemradio" tabIndex={-1} aria-checked={here} onClick={() => (here ? close() : change(one.id))}>
              <Icon name={one.type === 'personal' ? 'home' : 'building'} />
              <span title={one.name}>{one.name}</span>
              {here && <Icon name="check" />}
            </button>
          );
        })}
      </div>
      {creating ? (
        <NewTeam onClose={() => setCreating(false)} onCreated={enter} />
      ) : (
        <button type="button" role="menuitem" tabIndex={-1} onClick={() => setCreating(true)}>
          <Icon name="plus" />
          <span>{t('shell.newTeam')}</span>
        </button>
      )}
      {error !== null && <Failure error={error} />}
    </div>
  );
}

/** NewTeam starts a team: a name, and the person who starts it is its owner. */
export function NewTeam({ onClose, onCreated }: { onClose: () => void; onCreated: (id: string) => Promise<void> }) {
  const t = useT();
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  return (
    <form
      className="frame-sheet"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError(null);
        try {
          const made = await request<{ workspace_id: string }>('POST', '/me/workspaces', { name: name.trim() });
          await onCreated(made.workspace_id);
        } catch (err) {
          setError(err);
          setBusy(false);
        }
      }}
    >
      <input
        autoFocus
        aria-label={t('shell.teamName')}
        placeholder={t('shell.teamName')}
        maxLength={100}
        value={name}
        onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => e.key === 'Escape' && onClose()}
        className="w-full rounded-xl border border-line-strong bg-card px-3 py-2 text-sm"
      />
      <div className="flex gap-2">
        <button type="submit" disabled={busy || !name.trim()} className={primary}>
          {t('shell.createTeam')}
        </button>
        <button type="button" onClick={onClose} className={pill}>
          {t('common.cancel')}
        </button>
      </div>
      <Failure error={error} />
    </form>
  );
}
