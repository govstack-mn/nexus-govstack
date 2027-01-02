import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useAtom } from 'jotai';
import { atomWithStorage } from 'jotai/utils';
import type { Conversation, Project } from '../lib/types';
import { errorText, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Icon, type IconName } from '../shell/icons';
import { Failure } from '../ui';
import { conversationKey, conversationsKey, projectsKey } from './keys';
import './panel.css';

/** SHOWN is how many recent conversations are listed before «show all». */
const SHOWN = 12;

const foldedAtom = atomWithStorage('nexus.chat.folded', false);
const openAtom = atomWithStorage<string[]>('nexus.chat.projects', []);

/** useProjects are the folders the person keeps their conversations in. */
export function useProjects(): Project[] {
  const { data } = useQuery({ queryKey: projectsKey, queryFn: () => request<{ projects: Project[] }>('GET', '/me/projects') });
  return data?.projects ?? [];
}

/**
 * Panel is the assistant's own menu at its left: a new conversation, a search
 * in all that was said, the projects with what is in them, and the newest
 * conversations. In the menu of a phone (onGo) it does not fold.
 */
export function Panel({ current, onGo }: { current: string | null; onGo?: () => void }) {
  const t = useT();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [folded, setFolded] = useAtom(foldedAtom);
  const [opened, setOpened] = useAtom(openAtom);
  const [finding, setFinding] = useState(false);
  const [q, setQ] = useState('');
  const [all, setAll] = useState(false);
  const [naming, setNaming] = useState(false);
  const projects = useProjects();
  const list = useQuery({
    queryKey: [...conversationsKey, q.trim()],
    queryFn: () =>
      q.trim()
        ? request<{ conversations: Conversation[] }>('POST', '/conversations/search', { q: q.trim() })
        : request<{ conversations: Conversation[] }>('GET', '/conversations'),
  });
  const conversations = list.data?.conversations ?? [];
  const start = (project?: string) => {
    onGo?.();
    void navigate('/', { state: { focus: true, project } });
  };
  const find = () => {
    setFinding(!finding);
    setQ('');
  };

  if (folded && !onGo)
    return (
      <nav className="talks" data-folded aria-label={t('chat.panel')}>
        <Press icon="side" label={t('shell.unfold')} onClick={() => setFolded(false)} />
        <Press icon="compose" label={t('shell.new')} onClick={() => start()} />
      </nav>
    );

  const row = (c: Conversation) => (
    <Talk
      key={c.id}
      conversation={c}
      projects={projects}
      active={c.id === current}
      onGo={onGo}
      onChanged={(gone) => {
        void client.invalidateQueries({ queryKey: conversationsKey });
        void client.invalidateQueries({ queryKey: conversationKey(c.id) });
        if (gone && c.id === current) start();
      }}
    />
  );
  const inside = (id: string) => conversations.filter((c) => c.project_id === id);
  const loose = conversations.filter((c) => !projects.some((p) => p.id === c.project_id));
  const pinned = loose.filter((c) => c.pinned);
  const recent = loose.filter((c) => !c.pinned);

  return (
    <nav className="talks" aria-label={t('chat.panel')}>
      <div className="talks-head">
        <h2>{t('shell.assistant')}</h2>
        {!onGo && <Press icon="side" label={t('shell.fold')} onClick={() => setFolded(true)} />}
      </div>
      <div className="talks-begin">
        <button type="button" className="talks-row talks-new" onClick={() => start()}>
          <Icon name="plus" />
          <span>{t('shell.new')}</span>
        </button>
        <Press icon="search" label={t('chat.find')} expanded={finding} onClick={find} />
      </div>
      {finding && (
        <input
          type="search"
          autoFocus
          aria-label={t('chat.find')}
          placeholder={t('chat.find')}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => e.key === 'Escape' && find()}
        />
      )}
      {list.isError && <p className="text-danger">{errorText(t, list.error)}</p>}
      {q.trim() ? (
        <section>
          <h3>{t('home.found')}</h3>
          {list.isSuccess && conversations.length === 0 && <p>{t('shell.noResult')}</p>}
          <ul>{conversations.map(row)}</ul>
        </section>
      ) : (
        <>
          <section>
            <h3>
              {t('chat.projects')}
              <Press icon="plus" label={t('chat.newProject')} onClick={() => setNaming(true)} />
            </h3>
            {naming && (
              <Name
                label={t('chat.projectName')}
                max={80}
                onClose={() => setNaming(false)}
                onName={async (name) => {
                  const made = await request<Project>('POST', '/me/projects', { name });
                  setOpened([...opened, made.id]);
                  await client.invalidateQueries({ queryKey: projectsKey });
                }}
              />
            )}
            {projects.length === 0 && !naming && <p>{t('chat.noProjects')}</p>}
            <ul>
              {projects.map((p) => (
                <Folder
                  key={p.id}
                  project={p}
                  open={opened.includes(p.id)}
                  onOpen={(open) => setOpened(open ? [...opened, p.id] : opened.filter((id) => id !== p.id))}
                  onStart={() => start(p.id)}
                >
                  {inside(p.id).map(row)}
                </Folder>
              ))}
            </ul>
          </section>
          {pinned.length > 0 && (
            <section>
              <h3>{t('shell.pinned')}</h3>
              <ul>{pinned.map(row)}</ul>
            </section>
          )}
          <section>
            <h3>{t('shell.recent')}</h3>
            {list.isSuccess && conversations.length === 0 && <p>{t('shell.empty')}</p>}
            <ul>{(all ? recent : recent.slice(0, SHOWN)).map(row)}</ul>
            {recent.length > SHOWN && (
              <button type="button" className="talks-more" onClick={() => setAll(!all)}>
                {t(all ? 'shell.fewer' : 'shell.all')}
              </button>
            )}
          </section>
        </>
      )}
    </nav>
  );
}

const Press = ({ icon, label, expanded, onClick }: { icon: IconName; label: string; expanded?: boolean; onClick: () => void }) => (
  <button type="button" className="talks-press" aria-label={label} title={label} aria-expanded={expanded} onClick={onClick}>
    <Icon name={icon} />
  </button>
);

/** Folder is one project: it opens over what is in it. */
function Folder(props: { project: Project; open: boolean; onOpen: (open: boolean) => void; onStart: () => void; children: ReactNode[] }) {
  const t = useT();
  const client = useQueryClient();
  const [renaming, setRenaming] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const { project: p, open } = props;
  const path = `/me/projects/${p.id}`;
  const again = () => client.invalidateQueries({ queryKey: projectsKey });
  const remove = async () => {
    if (!window.confirm(t('chat.deleteProject'))) return;
    try {
      await request('DELETE', path);
      await Promise.all([again(), client.invalidateQueries({ queryKey: conversationsKey })]);
    } catch (err) {
      setError(err);
    }
  };
  if (renaming)
    return (
      <li>
        <Name
          label={t('chat.projectName')}
          max={80}
          value={p.name}
          onClose={() => setRenaming(false)}
          onName={async (name) => {
            await request('PUT', path, { name });
            await again();
          }}
        />
      </li>
    );
  return (
    <li>
      <div className="talks-line">
        <button type="button" className="talks-row" aria-expanded={open} onClick={() => props.onOpen(!open)}>
          <Icon name={open ? 'folderOpen' : 'folder'} />
          <span title={p.name}>{p.name}</span>
          {props.children.length > 0 && (
            <b className="talks-count" aria-hidden>
              {props.children.length}
            </b>
          )}
        </button>
        <More
          of={p.name}
          deeds={[
            [t('chat.newIn'), props.onStart],
            [t('chat.rename'), () => setRenaming(true)],
            [t('chat.delete'), () => void remove()],
          ]}
        />
      </div>
      {error !== null && <Failure error={error} />}
      {open && (props.children.length > 0 ? <ul className="talks-in">{props.children}</ul> : <p className="talks-in">{t('chat.emptyProject')}</p>)}
    </li>
  );
}

/** Talk is one conversation. */
function Talk(props: { conversation: Conversation; projects: Project[]; active: boolean; onGo?: () => void; onChanged: (gone: boolean) => void }) {
  const t = useT();
  const { conversation: c } = props;
  const [renaming, setRenaming] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const title = c.title || t('shell.new');
  const act = async (method: string, body?: object, gone = false) => {
    setError(null);
    try {
      await request(method, `/conversations/${c.id}`, body);
      props.onChanged(gone);
    } catch (err) {
      setError(err);
    }
  };
  if (renaming)
    return (
      <li>
        <Name label={t('chat.rename')} max={200} value={c.title} onClose={() => setRenaming(false)} onName={(name) => act('PATCH', { title: name })} />
      </li>
    );
  const into = props.projects.filter((p) => p.id !== c.project_id);
  return (
    <li>
      <div className="talks-line">
        <Link className="talks-row" to={`/c/${c.id}`} aria-current={props.active ? 'page' : undefined} onClick={props.onGo}>
          <Icon name="chat" />
          <span title={title}>{title}</span>
        </Link>
        <More
          of={title}
          deeds={[
            [t('chat.rename'), () => setRenaming(true)],
            [t(c.pinned ? 'chat.unpin' : 'chat.pin'), () => void act('PATCH', { pinned: !c.pinned })],
            ...(c.project_id ? [[t('chat.outOfProject'), () => void act('PATCH', { project_id: '' })] as Deed] : []),
            [t('chat.archive'), () => void act('PATCH', { archived: true }, true)],
            [t('chat.delete'), () => void (window.confirm(t('chat.delete_confirm')) && act('DELETE', undefined, true))],
          ]}
          more={into.length > 0 ? { title: t('chat.toProject'), deeds: into.map((p) => [p.name, () => void act('PATCH', { project_id: p.id })]) } : undefined}
        />
      </div>
      {error !== null && <Failure error={error} />}
    </li>
  );
}

type Deed = [label: string, choose: () => void];

/** More is the button with what can be done with a row. */
function More({ of, deeds, more }: { of: string; deeds: Deed[]; more?: { title: string; deeds: Deed[] } }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    const list = box.current!.querySelector<HTMLElement>('[role="menu"]')!;
    list.scrollIntoView?.({ block: 'nearest' });
    list.querySelector('button')?.focus();
    const away = (e: Event) => !box.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener('pointerdown', away);
    return () => document.removeEventListener('pointerdown', away);
  }, [open]);
  const keys = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (!open) return;
    if (e.key === 'Tab') return setOpen(false);
    const items = [...e.currentTarget.querySelectorAll<HTMLElement>('[role="menuitem"]')];
    const at = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'ArrowDown') items[(at + 1) % items.length]?.focus();
    else if (e.key === 'ArrowUp') items[(at - 1 + items.length) % items.length]?.focus();
    else if (e.key === 'Escape') {
      e.stopPropagation();
      setOpen(false);
      opener.current?.focus();
    } else return;
    e.preventDefault();
  };
  const item = ([label, choose]: Deed, i: number) => (
    <button
      key={i}
      type="button"
      role="menuitem"
      tabIndex={-1}
      title={label}
      onClick={() => {
        setOpen(false);
        choose();
      }}
    >
      {label}
    </button>
  );
  return (
    <div ref={box} className="talks-more-of" data-open={open || undefined} onKeyDown={keys}>
      <button
        ref={opener}
        type="button"
        className="talks-press"
        aria-label={`${t('shell.menu')}: ${of}`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <Icon name="more" />
      </button>
      {open && (
        <div role="menu" aria-label={of}>
          {deeds.map(item)}
          {more && (
            <div role="group" aria-label={more.title}>
              <p aria-hidden>{more.title}</p>
              {more.deeds.map(item)}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/** Name is the field a name is written in, in the place of the row. Enter keeps it, Escape leaves it. */
function Name(props: { label: string; max: number; value?: string; onName: (name: string) => Promise<void>; onClose: () => void }) {
  const [name, setName] = useState(props.value ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        if (!name.trim() || busy) return;
        setBusy(true);
        try {
          await props.onName(name.trim());
          props.onClose();
        } catch (err) {
          setError(err);
          setBusy(false);
        }
      }}
    >
      <input
        autoFocus
        aria-label={props.label}
        placeholder={props.label}
        maxLength={props.max}
        value={name}
        onChange={(e) => setName(e.target.value)}
        onBlur={() => !busy && error === null && props.onClose()}
        onKeyDown={(e) => e.key === 'Escape' && props.onClose()}
      />
      <Failure error={error} />
    </form>
  );
}
