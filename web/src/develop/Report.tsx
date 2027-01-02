import { useState } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { useT } from '../lib/i18n';
import { Icon } from '../shell/icons';
import { Empty, Failure, Loading, Switcher, card, pill, rows } from '../ui';
import { usePageAction } from '../home/page';
import { TableTwoTone } from '../parts/table/two-tone';
import { useSpan, type Task } from './Develop';

type Sums = { begun: number; done: number; cancelled: number; open: number; failures: number; minutes: number | null };
type Line = Sums & { name: string };
type Made = { from: string; to: string; total: Sums; projects: Line[]; people: Line[]; tasks: Task[] };

const today = () => day(new Date().toISOString()).replaceAll('.', '-');
const input = 'rounded-xl border border-line-strong bg-card px-3 py-2';

/** Report is what was done in a period, to read, print or take away as a table. */
export function Report() {
  const t = useT();
  const span = useSpan();
  const [from, setFrom] = useState(() => `${today().slice(0, 7)}-01`);
  const [to, setTo] = useState(today);
  const [view, setView] = useState<'projects' | 'people' | 'tasks'>('projects');
  const made = useQuery({
    queryKey: ['develop', 'report', from, to],
    queryFn: () => request<Made>('GET', `/develop/report?from=${from}&to=${to}`),
    enabled: !!from && !!to,
    retry: false,
  });
  const r = made.data;
  const time = (s: Sums) => (s.minutes === null ? '–' : span(s.minutes));
  const download = (tasks: Task[]) => {
    const head = [
      '#',
      t('develop.project'),
      t('develop.name'),
      t('develop.state'),
      t('develop.byPerson'),
      t('develop.begun'),
      t('develop.done'),
      t('develop.sentBack'),
      t('develop.summary'),
    ];
    const rows = tasks.map((x) => [
      x.number,
      x.system,
      x.title,
      t(`develop.${x.status}`),
      x.person,
      day(x.created_at),
      x.finished_at ? day(x.finished_at) : '',
      x.failures,
      x.summary,
    ]);
    const link = document.createElement('a');
    link.href = URL.createObjectURL(new Blob(['\ufeff' + [head, ...rows].map((row) => row.map(cell).join(',')).join('\r\n')], { type: 'text/csv' }));
    link.download = `report-${from}-${to}.csv`;
    link.click();
    URL.revokeObjectURL(link.href);
  };
  usePageAction({
    deeds: [
      !!r && { icon: 'file', text: t('develop.print'), onPress: () => window.print() },
      !!r && { icon: 'download', text: t('develop.csv'), onPress: () => download(r.tasks) },
    ],
  });
  return (
    <>
      <div className="flex flex-wrap items-end gap-3 print:hidden">
        <label className="text-sm font-semibold">
          <span className="block">{t('develop.from')}</span>
          <input type="date" className={input} value={from} max={to} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="text-sm font-semibold">
          <span className="block">{t('develop.to')}</span>
          <input type="date" className={input} value={to} min={from} onChange={(e) => setTo(e.target.value)} />
        </label>
        {r && (
          <>
            <button type="button" className={pill} onClick={() => window.print()}>
              {t('develop.print')}
            </button>
            <button type="button" className={pill} onClick={() => download(r.tasks)}>
              {t('develop.csv')}
            </button>
          </>
        )}
      </div>
      {made.isLoading && <Loading />}
      <Failure error={made.error} />
      {r && (
        <>
          <p className="hidden font-semibold print:block">
            {r.from} – {r.to}
          </p>
          <dl className="grid grid-cols-[repeat(auto-fit,minmax(10rem,1fr))] gap-3">
            {(
              [
                ['develop.done', r.total.done, 'check'],
                ['develop.begun', r.total.begun, 'plus'],
                ['develop.left', r.total.open, 'clock'],
                ['develop.cancelled', r.total.cancelled, 'close'],
                ['develop.sentBack', r.total.failures, 'alert'],
                ['develop.median', time(r.total), 'gauge'],
              ] as const
            ).map(([k, figure, sign], i) => (
              <div key={k} className="ui-figure" data-main={i === 0 || undefined}>
                <span className="ui-figure-sign">
                  <Icon name={sign} className="size-5" />
                </span>
                <div className="flex min-w-0 flex-col-reverse">
                  <dt className="text-sm text-ink-muted">{t(k)}</dt>
                  <dd className="text-xl/tight font-extrabold whitespace-nowrap tabular-nums">{figure}</dd>
                </div>
              </div>
            ))}
          </dl>
          <Switcher
            label={t('develop.report')}
            value={view}
            onChange={setView}
            options={[
              { id: 'projects', text: t('develop.bySystem') },
              { id: 'people', text: t('develop.byPerson') },
              { id: 'tasks', text: t('develop.tasks'), count: r.tasks.length },
            ]}
          />
          {/* On paper all three are there. */}
          <div className={view === 'projects' ? '' : 'hidden print:block'}>
            <Lines title={t('develop.bySystem')} lines={r.projects} time={time} />
          </div>
          <div className={view === 'people' ? '' : 'hidden print:block'}>
            <Lines title={t('develop.byPerson')} lines={r.people} time={time} />
          </div>
          <section className={`${card} ${view === 'tasks' ? '' : 'hidden print:block'}`}>
            <h2 className="text-lg font-extrabold">{t('develop.tasks')}</h2>
            {r.tasks.length === 0 && <Empty>{t('develop.empty')}</Empty>}
            <ul className={rows}>
              {r.tasks.map((x) => (
                <li key={x.id}>
                  <Link to={`/develop/${x.number}`} className="font-semibold wrap-anywhere hover:underline">
                    #{x.number} {x.title}
                  </Link>
                  <p className="text-sm text-ink-muted">
                    {t(`develop.${x.status}`)} · {x.system} · {x.person} · {day(x.finished_at ?? x.created_at)}
                  </p>
                  {x.summary && <p className="text-sm whitespace-pre-wrap wrap-anywhere">{x.summary}</p>}
                </li>
              ))}
            </ul>
          </section>
        </>
      )}
    </>
  );
}

/** cell is one value of a CSV: quoted, and never a formula to the program that opens it. */
const cell = (v: string | number) => {
  const s = String(v);
  return `"${(typeof v === 'string' && /^[=+\-@\t\r]/.test(s) ? `'${s}` : s).replaceAll('"', '""')}"`;
};

function Lines({ title, lines, time }: { title: string; lines: Line[]; time: (s: Sums) => string }) {
  const t = useT();
  if (lines.length === 0) return null;
  return (
    <div className="ui-sums">
      <TableTwoTone<Line>
        locale="mn"
        title={title}
        note={t('home.count', { n: String(lines.length) })}
        rowKey="name"
        selectable={false}
        rows={lines.map((l) => ({ ...l, name: l.name || '–' }))}
        columns={[
          { key: 'name', title: t('develop.name') },
          { key: 'done', title: t('develop.done'), type: 'number' },
          { key: 'begun', title: t('develop.begun'), type: 'number', wide: true },
          { key: 'open', title: t('develop.left'), type: 'number' },
          { key: 'cancelled', title: t('develop.cancelled'), type: 'number', wide: true },
          { key: 'failures', title: t('develop.sentBack'), type: 'number', wide: true },
          { key: 'minutes', title: t('develop.median'), type: 'number', wide: true, render: (l) => time(l) },
        ]}
      />
    </div>
  );
}
