import { useState, type ReactNode } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, request } from '../lib/api';
import { day, stamp } from '../lib/date';
import { useT, type Key } from '../lib/i18n';
import { Icon } from '../shell/icons';
import { Badge, Failure, Labelled, Loading, Popup, Sure, Switcher, field, pill, primary } from '../ui';
import { Report } from './Report';

export type Status = 'open' | 'checking' | 'queued' | 'deploying' | 'landing' | 'done' | 'cancelled';
export type Task = {
  id: string;
  number: number;
  project: string;
  /** The project's name. */
  system: string;
  title: string;
  goal: string;
  priority: 'high' | 'medium' | 'low';
  /** The assistant's name; empty when a person wrote it here. */
  source: string;
  status: Status;
  summary: string;
  pull: number;
  person: string;
  /** How many times the checks or a deployment sent it back. */
  failures: number;
  created_at: string;
  finished_at: string | null;
};
type Project = { id: string; name: string; site: string };
type Overview = { tasks: Task[]; projects: Project[]; connect_url: string; github: boolean; deployer: boolean; telegram: boolean };
type Event = { id: number; at: string; kind: string; person: string; detail: string };
type Opened = { task: Task; events: Event[]; repo: string; site: string; can_undo: boolean };

const listKey = ['develop'];

/** Develop is a Developer's place: the tasks, with the one the address names open over them, or the report. */
export function Develop() {
  const { part } = useParams();
  if (part === 'report') return <Report />;
  return (
    <>
      <List />
      {part && <One key={part} number={part} />}
    </>
  );
}

/** The groups a person looks for, each with one colour everywhere it is seen. */
const groups = [
  { id: 'open', title: 'develop.open', of: ['open'], edge: 'border-l-primary' },
  { id: 'moving', title: 'develop.moving', of: ['checking', 'queued', 'deploying', 'landing'], edge: 'border-l-highlight' },
  { id: 'done', title: 'develop.done', of: ['done'], edge: 'border-l-success' },
  { id: 'cancelled', title: 'develop.cancelled', of: ['cancelled'], edge: 'border-l-line-strong' },
] as const;
const groupOf = (s: Status) => groups.find((g) => (g.of as readonly string[]).includes(s))!;
const tone = (s: Status) => (s === 'done' ? 'good' : s === 'cancelled' ? 'quiet' : 'warn');

/** useSpan words a length of time as people say it. */
export function useSpan() {
  const t = useT();
  return (minutes: number) =>
    minutes < 90
      ? t('develop.minutes', { n: String(Math.max(1, Math.round(minutes))) })
      : minutes < 48 * 60
        ? t('develop.hours', { n: String(Math.round(minutes / 60)) })
        : t('develop.days', { n: String(Math.round(minutes / 1440)) });
}

function List() {
  const t = useT();
  const [group, setGroup] = useState<(typeof groups)[number]['id'] | 'all'>('all');
  const [open, setOpen] = useState<'new' | 'connect' | null>(null);
  const close = () => setOpen(null);
  const all = useQuery({ queryKey: listKey, queryFn: () => request<Overview>('GET', '/develop/tasks'), refetchInterval: 10_000 });
  const data = all.data;
  const shown = data?.tasks.filter((x) => group === 'all' || groupOf(x.status).id === group) ?? [];
  return (
    <>
      {data && !data.github && <Warn>{t('develop.noGithub')}</Warn>}
      {data && !data.deployer && <Warn>{t('develop.noDeployer')}</Warn>}
      {all.isPending && <Loading />}
      <Failure error={all.error} />
      {data && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <Switcher
              label={t('develop.state')}
              value={group}
              onChange={setGroup}
              options={[
                { id: 'all' as typeof group, text: t('develop.all'), count: data.tasks.length },
                ...groups.map((g) => ({ id: g.id, text: t(g.title), count: data.tasks.filter((x) => groupOf(x.status) === g).length })),
              ]}
            />
            <div className="flex flex-wrap gap-2">
              <button type="button" className={pill} onClick={() => setOpen('connect')}>
                {t('develop.connect')}
              </button>
              <button type="button" className={primary} onClick={() => setOpen('new')}>
                {t('develop.new')}
              </button>
            </div>
          </div>
          {shown.length === 0 && <p className="text-ink-muted">{t('develop.empty')}</p>}
          <ul className="space-y-2">
            {shown.map((x) => (
              <li key={x.id}>
                <Link
                  to={`/develop/${x.number}`}
                  className={`flex flex-wrap items-center gap-x-4 gap-y-1 rounded-card border border-l-6 border-line bg-card px-4 py-3 hover:bg-accent ${groupOf(x.status).edge}`}
                >
                  <span className="min-w-0 flex-1 basis-60">
                    <span className="block font-bold wrap-anywhere">
                      #{x.number} {x.title}
                    </span>
                    <span className="block text-sm text-ink-muted">
                      {x.system} · {x.person} · {day(x.created_at)}
                    </span>
                  </span>
                  {x.priority === 'high' && !x.finished_at && <Badge tone="bad">{t('develop.high')}</Badge>}
                  <Badge tone={tone(x.status)}>{t(`develop.${x.status}`)}</Badge>
                </Link>
              </li>
            ))}
          </ul>
          <p className="text-sm text-ink-muted">{t(data.telegram ? 'develop.telegram' : 'develop.noTelegram')}</p>
          {open === 'new' && <New projects={data.projects} onClose={close} />}
          {open === 'connect' && <Connect address={data.connect_url} project={data.projects[0]?.name ?? ''} onClose={close} />}
        </>
      )}
    </>
  );
}

function Warn({ children }: { children: ReactNode }) {
  return (
    <p role="status" className="flex items-start gap-3 rounded-card bg-warn-soft px-5 py-3 font-medium">
      <Icon name="alert" className="mt-0.5 size-5 shrink-0 text-warn" />
      {children}
    </p>
  );
}

function New({ projects, onClose }: { projects: Project[]; onClose: () => void }) {
  const t = useT();
  const navigate = useNavigate();
  const client = useQueryClient();
  const first = { project: projects[0]?.id ?? '', title: '', goal: '', priority: 'medium' };
  const [draft, setDraft] = useState(first);
  const set = (part: Partial<typeof draft>) => setDraft({ ...draft, ...part });
  const create = useMutation({
    mutationFn: () => request<Opened>('POST', '/develop/tasks', draft),
    onSuccess: ({ task }) => {
      void client.invalidateQueries({ queryKey: listKey });
      onClose();
      navigate(`/develop/${task.number}`);
    },
  });
  return (
    <Popup title={t('develop.new')} hint={t('develop.newText')} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          create.mutate();
        }}
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <Labelled text={t('develop.project')}>
            <select className={field} value={draft.project} onChange={(e) => set({ project: e.target.value })}>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </Labelled>
          <Labelled text={t('develop.priority')}>
            <select className={field} value={draft.priority} onChange={(e) => set({ priority: e.target.value })}>
              {(['high', 'medium', 'low'] as const).map((p) => (
                <option key={p} value={p}>
                  {t(`develop.${p}`)}
                </option>
              ))}
            </select>
          </Labelled>
        </div>
        <Labelled text={t('develop.name')}>
          <input className={field} maxLength={200} required value={draft.title} onChange={(e) => set({ title: e.target.value })} />
        </Labelled>
        <Labelled text={t('develop.goal')}>
          <textarea className={field} rows={4} maxLength={8000} required value={draft.goal} onChange={(e) => set({ goal: e.target.value })} />
        </Labelled>
        <button type="submit" className={primary} disabled={!draft.title.trim() || !draft.goal.trim() || create.isPending}>
          {t('develop.create')}
        </button>
        <Failure error={create.error} />
      </form>
    </Popup>
  );
}

function Connect({ address, project, onClose }: { address: string; project: string; onClose: () => void }) {
  const t = useT();
  const prompt = t('develop.prompt', { project });
  return (
    <Popup title={t('develop.connect')} hint={t('develop.lede')} onClose={onClose}>
      <ol className="list-decimal space-y-1.5 pl-5">
        {(['develop.step1', 'develop.step2', 'develop.step3', 'develop.step4'] as const).map((k) => (
          <li key={k}>{t(k)}</li>
        ))}
      </ol>
      <Copied title={t('develop.address')} text={address} code />
      <Copied title={t('develop.example')} text={prompt} />
    </Popup>
  );
}

function Copied({ title, text, code = false }: { title: string; text: string; code?: boolean }) {
  const t = useT();
  const [done, setDone] = useState(false);
  return (
    <div className="rounded-xl bg-muted p-3">
      <div className="mb-1 flex items-center justify-between gap-2">
        <span className="text-sm font-semibold">{title}</span>
        <button
          type="button"
          className={pill}
          aria-label={`${t('develop.copy')}: ${title}`}
          onClick={() => void navigator.clipboard.writeText(text).then(() => setDone(true))}
        >
          {t(done ? 'develop.copied' : 'develop.copy')}
        </button>
      </div>
      <p className={`wrap-anywhere select-all ${code ? 'font-mono text-sm' : 'text-sm'}`}>{text}</p>
    </div>
  );
}

const stages = ['develop.stage1', 'develop.stage2', 'develop.stage3', 'develop.stage4'] as const;
const at: Record<Status, number> = { open: 0, checking: 1, queued: 2, deploying: 2, landing: 3, done: 4, cancelled: -1 };

function One({ number }: { number: string }) {
  const t = useT();
  const span = useSpan();
  const navigate = useNavigate();
  const client = useQueryClient();
  const key = [...listKey, number];
  const one = useQuery({
    queryKey: key,
    queryFn: () => request<Opened>('GET', `/develop/tasks/${encodeURIComponent(number)}`),
    retry: false,
    refetchInterval: (q) => (q.state.data && !q.state.data.task.finished_at ? 5_000 : false),
  });
  const act = useMutation({
    mutationFn: (deed: 'cancel' | 'undo') => request<Opened>('POST', `/develop/tasks/${encodeURIComponent(number)}/${deed}`),
    onSuccess: ({ task }) => {
      void client.invalidateQueries({ queryKey: listKey });
      if (String(task.number) !== number) navigate(`/develop/${task.number}`);
    },
  });
  const close = () => navigate('/develop');
  if (!one.data) {
    const missing = one.error instanceof ApiError && one.error.status === 404;
    return (
      <Popup title={`#${number}`} onClose={close}>
        {one.isPending ? <Loading /> : missing ? <p>{t('develop.missing')}</p> : <Failure error={one.error} />}
      </Popup>
    );
  }
  const { task: x, events, repo, site, can_undo } = one.data;
  const n = String(x.number);
  return (
    <Popup
      wide
      onClose={close}
      title={`#${n} ${x.title}`}
      hint={[x.system, x.person, x.source || t('develop.byHand'), stamp(x.created_at)].filter(Boolean).join(' · ')}
    >
      <div className="flex flex-wrap items-center gap-2">
        <Badge tone={tone(x.status)}>{t(`develop.${x.status}`)}</Badge>
        {x.failures > 0 && <Badge>{t('develop.failures', { n: String(x.failures) })}</Badge>}
        {x.finished_at && <Badge>{t('develop.took', { time: span((Date.parse(x.finished_at) - Date.parse(x.created_at)) / 60_000) })}</Badge>}
      </div>
      {x.status !== 'cancelled' && (
        <ol className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {stages.map((s, i) => {
            const state = i < at[x.status] ? 'bg-primary text-white' : i === at[x.status] ? 'bg-highlight text-deep' : 'bg-muted text-ink-muted';
            return (
              <li key={s} aria-current={i === at[x.status] ? 'step' : undefined} className={`rounded-xl px-3 py-2 text-sm font-semibold ${state}`}>
                {i + 1}. {t(s)}
              </li>
            );
          })}
        </ol>
      )}
      <div className="grid items-start gap-4 lg:grid-cols-[3fr_2fr]">
        <section className="space-y-3">
          <h2 className="text-lg font-extrabold">{t('develop.steps')}</h2>
          <ol className="space-y-4 border-l-2 border-line pl-4">
            {[...events].reverse().map((e) => (
              <li key={e.id}>
                <p className="font-semibold">{t(`develop.e.${e.kind}` as Key)}</p>
                <p className="text-sm text-ink-muted">
                  {stamp(e.at)}
                  {e.person && ` · ${e.person}`}
                </p>
                <Detail event={e} />
              </li>
            ))}
          </ol>
        </section>
        <div className="space-y-4">
          <section className="space-y-3">
            <h2 className="text-lg font-extrabold">{t('develop.goalTitle')}</h2>
            <p className="whitespace-pre-wrap wrap-anywhere">{x.goal}</p>
            {x.summary && (
              <>
                <h2 className="text-lg font-extrabold">{t('develop.summary')}</h2>
                <p className="whitespace-pre-wrap wrap-anywhere">{x.summary}</p>
              </>
            )}
          </section>
          <div className="flex flex-wrap gap-2">
            {x.pull > 0 && repo && (
              <a className={pill} href={`https://github.com/${repo}/pull/${x.pull}/files`} target="_blank" rel="noreferrer">
                {t('develop.code')}
              </a>
            )}
            {x.status === 'done' && site && (
              <a className={pill} href={site} target="_blank" rel="noreferrer">
                {t('develop.site')}
              </a>
            )}
            {can_undo && (
              <Sure label={t('develop.undo')} question={t('develop.undoConfirm', { n })} disabled={act.isPending} onYes={() => act.mutate('undo')} />
            )}
            {['open', 'checking', 'queued'].includes(x.status) && (
              <Sure label={t('develop.cancel')} question={t('develop.cancelConfirm', { n })} disabled={act.isPending} onYes={() => act.mutate('cancel')} />
            )}
          </div>
          <Failure error={act.error} />
        </div>
      </div>
    </Popup>
  );
}

/** Detail is what an event says: a log keeps its lines, and a failure is open to read. */
function Detail({ event }: { event: Event }) {
  // The summary is beside the steps, and the address behind its own button.
  if (!event.detail || event.kind === 'done' || event.kind === 'sent') return null;
  if (event.kind.endsWith('_failed'))
    return <pre className="mt-1 max-h-72 overflow-auto rounded-xl bg-muted p-3 text-xs whitespace-pre-wrap wrap-anywhere">{event.detail}</pre>;
  return <p className="mt-0.5 text-sm wrap-anywhere">{event.detail}</p>;
}
