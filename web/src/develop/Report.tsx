import { useState } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { useT } from '../lib/i18n';
import { Failure, Loading, Switcher, card, pill } from '../ui';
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
          <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {(
              [
                ['develop.done', r.total.done, 'bg-primary text-white'],
                ['develop.begun', r.total.begun, 'bg-pale text-deep'],
                ['develop.left', r.total.open, 'bg-pale text-deep'],
                ['develop.cancelled', r.total.cancelled, 'bg-pale text-deep'],
                ['develop.sentBack', r.total.failures, 'bg-pale text-deep'],
                ['develop.median', time(r.total), 'bg-deep text-white'],
              ] as const
            ).map(([k, figure, look]) => (
              <div key={k} className={`flex flex-col-reverse justify-between gap-1 rounded-card p-4 ${look}`}>
                <dt className="text-sm font-semibold">{t(k)}</dt>
                <dd className="font-head text-2xl font-extrabold tabular-nums">{figure}</dd>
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
            {r.tasks.length === 0 && <p className="text-ink-muted">{t('develop.empty')}</p>}
            <ul className="divide-y divide-line">
              {r.tasks.map((x) => (
                <li key={x.id} className="py-2.5">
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
    <section className={card}>
      <h2 className="text-lg font-extrabold">{title}</h2>
      <div className="overflow-x-auto">
        <table className="w-full min-w-160 text-left text-sm">
          <thead className="text-ink-muted">
            <tr>
              <th className="py-2 pr-3 font-semibold" />
              {(['develop.done', 'develop.begun', 'develop.left', 'develop.cancelled', 'develop.sentBack', 'develop.median'] as const).map((k) => (
                <th key={k} className="px-2 py-2 text-right font-semibold">
                  {t(k)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.name} className="border-t border-line">
                <th className="min-w-32 py-2 pr-3 font-semibold">{l.name || '–'}</th>
                {[l.done, l.begun, l.open, l.cancelled, l.failures, time(l)].map((v, i) => (
                  <td key={i} className="px-2 py-2 text-right tabular-nums">
                    {v}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
