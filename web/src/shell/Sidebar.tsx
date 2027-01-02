import { useState } from 'react';
import { useLocation } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { Conversation, Me, Workspace } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { conversationKey, conversationsKey } from '../chat/keys';
import { useWorn } from '../look/wear';
import { Places } from '../gerege/Places';
import { Menu } from './Menu';
import { Invites } from './Invites';
import { Icon } from './icons';
import { Failure, Popup, pill, primary } from '../ui';

/** SHOWN is how many recent conversations the sidebar lists before «show all». */
const SHOWN = 8;

/** Sidebar is the menu of a phone: the places. The conversations are with the assistant (Talks). */
export function Sidebar({ me }: { me: Me }) {
  const gerege = useWorn().look === 'gerege';
  return <div className="flex h-full flex-col gap-3 overflow-y-auto p-3">{gerege ? <Places me={me} /> : <Menu me={me} />}</div>;
}

/** Talks is the way to the earlier conversations where there is no room for them beside the assistant. Without any, there is no button. */
export function Talks({ current, onOpen }: { current: string | null; onOpen: (id: string | null) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const { data } = useQuery({
    queryKey: [...conversationsKey, ''],
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
  });
  if (!data?.conversations?.length && !open) return null;
  return (
    <div className="flex justify-end px-4 pt-3">
      <button type="button" className={`${pill} inline-flex min-h-11 items-center gap-2`} onClick={() => setOpen(true)}>
        <Icon name="chat" className="size-[18px]" />
        {t('shell.recent')}
      </button>
      {open && (
        <Popup title={t('shell.recent')} onClose={() => setOpen(false)}>
          <Conversations
            current={current}
            onOpen={(id) => {
              setOpen(false);
              onOpen(id);
            }}
          />
        </Popup>
      )}
    </div>
  );
}

/** Offers are the invitations to other workspaces; joining one moves there. */
export function Offers() {
  const client = useQueryClient();
  return <Invites onJoined={(id) => switchTo(id, () => client.clear())} />;
}

/** Conversations are the person's own in this workspace: pinned first, then the newest. */
export function Conversations(props: { current: string | null; onOpen: (id: string | null) => void }) {
  const t = useT();
  const client = useQueryClient();
  const [q, setQ] = useState('');
  const [all, setAll] = useState(false);
  const { pathname } = useLocation();
  const list = useQuery({
    queryKey: [...conversationsKey, q],
    queryFn: () =>
      q
        ? request<{ conversations: Conversation[] }>('POST', '/conversations/search', { q })
        : request<{ conversations: Conversation[] }>('GET', '/conversations'),
  });
  const conversations = list.data?.conversations ?? [];
  const pinned = conversations.filter((c) => c.pinned);
  const recent = conversations.filter((c) => !c.pinned);

  return (
    <section aria-label={t('shell.recent')} className="flex flex-col gap-1">
      <button
        type="button"
        onClick={() => props.onOpen(null)}
        aria-current={props.current === null && pathname === '/chat' ? 'page' : undefined}
        className="mb-1 flex min-h-12 w-full items-center justify-center gap-2.5 rounded-xl bg-primary px-4 font-semibold text-white hover:bg-primary-strong"
      >
        <Icon name="plus" className="size-5" />
        {t('shell.new')}
      </button>
      <label className="mt-1 flex min-h-11 items-center gap-2 rounded-xl border border-line-strong px-3 text-ink-subtle focus-within:border-link focus-within:text-ink">
        <Icon name="search" className="size-[18px]" />
        <input
          type="search"
          aria-label={t('shell.search')}
          placeholder={t('shell.search')}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="min-w-0 flex-1 bg-transparent text-ink outline-none placeholder:text-ink-subtle"
        />
      </label>
      <div className="mt-2">
        {list.isError && <p className="px-3 text-sm text-danger">{errorText(t, list.error)}</p>}
        {list.isSuccess && conversations.length === 0 && <p className="px-3 text-sm text-ink-subtle">{t('shell.empty')}</p>}
        {[
          [t('shell.pinned'), pinned, false],
          [t('shell.recent'), recent, true],
        ].map(([title, items, folds]) => {
          const shown = folds && !all ? (items as Conversation[]).slice(0, SHOWN) : (items as Conversation[]);
          return shown.length === 0 ? null : (
            <section key={title as string} className="mb-4">
              <h2 className="px-3 pb-1 font-sans text-sm font-medium text-ink-subtle">{title as string}</h2>
              <ul>
                {shown.map((c) => (
                  <Item
                    key={c.id}
                    conversation={c}
                    active={c.id === props.current}
                    onOpen={() => props.onOpen(c.id)}
                    onChanged={(gone) => {
                      void client.invalidateQueries({
                        queryKey: conversationsKey,
                      });
                      void client.invalidateQueries({
                        queryKey: conversationKey(c.id),
                      });
                      if (gone && c.id === props.current) props.onOpen(null);
                    }}
                  />
                ))}
              </ul>
              {folds && (items as Conversation[]).length > SHOWN && (
                <button type="button" className="px-3 py-1.5 text-sm text-ink-muted hover:text-ink" onClick={() => setAll((a) => !a)}>
                  {all ? t('shell.fewer') : t('shell.all')}
                </button>
              )}
            </section>
          );
        })}
      </div>
    </section>
  );
}

function Item(props: { conversation: Conversation; active: boolean; onOpen: () => void; onChanged: (gone: boolean) => void }) {
  const t = useT();
  const { conversation: c } = props;
  const [renaming, setRenaming] = useState(false);
  const [title, setTitle] = useState(c.title);
  const [menu, setMenu] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const act = async (method: string, body?: object, gone = false) => {
    setError(null);
    try {
      await request(method, `/conversations/${c.id}`, body);
      props.onChanged(gone);
    } catch (err) {
      setError(err);
    }
  };
  if (renaming) {
    return (
      <li>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            setRenaming(false);
            void act('PATCH', { title });
          }}
        >
          <input
            aria-label={t('chat.rename')}
            autoFocus
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            onBlur={() => setRenaming(false)}
            className="w-full rounded-xl border border-primary bg-card px-3 py-2"
          />
        </form>
      </li>
    );
  }
  return (
    <li className="group relative">
      <button
        type="button"
        onClick={props.onOpen}
        aria-current={props.active ? 'page' : undefined}
        className={`flex w-full items-center gap-3 rounded-pin px-3 py-2.5 pr-9 text-left hover:bg-muted ${props.active ? 'bg-accent font-semibold text-link' : ''}`}
      >
        <Icon name={c.pinned ? 'pin' : 'chat'} className="size-[18px] text-ink-subtle" />
        <span className="min-w-0 flex-1 truncate">{c.title || t('shell.new')}</span>
      </button>
      <button
        type="button"
        aria-label={t('shell.menu')}
        aria-expanded={menu}
        onClick={() => setMenu((m) => !m)}
        className="absolute top-2 right-1.5 rounded-lg p-1 text-ink-subtle opacity-100 hover:bg-muted md:opacity-0 md:group-hover:opacity-100 md:focus:opacity-100"
      >
        <Icon name="more" className="size-[18px]" />
      </button>
      {menu && (
        <div role="menu" className="absolute right-0 z-10 mt-1 w-44 rounded-2xl border border-line bg-card p-1.5 shadow-xl">
          {[
            [t('chat.rename'), () => (setTitle(c.title), setRenaming(true))],
            [c.pinned ? t('chat.unpin') : t('chat.pin'), () => void act('PATCH', { pinned: !c.pinned })],
            [t('chat.archive'), () => void act('PATCH', { archived: true }, true)],
            [t('chat.delete'), () => void (window.confirm(t('chat.delete_confirm')) && act('DELETE', undefined, true))],
          ].map(([label, choose]) => (
            <button
              key={label as string}
              type="button"
              role="menuitem"
              className="block w-full rounded-lg px-3 py-1.5 text-left hover:bg-muted"
              onClick={() => {
                setMenu(false);
                (choose as () => void)();
              }}
            >
              {label as string}
            </button>
          ))}
        </div>
      )}
      {error !== null && (
        <div className="px-3 pb-2">
          <Failure error={error} />
        </div>
      )}
    </li>
  );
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
