import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { useAtomValue } from 'jotai';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { langAtom, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Badge, Failure, Loading, Switch, Up, Way, cards, pill, primary, risky, tile, useAct } from '../ui';
import { Icon } from '../shell/icons';
import { Head } from './parts';
import { groups, providers, settingWords, type Provider } from './words';

type Setting = {
  key: string;
  kind: 'bool' | 'int' | 'duration' | 'string' | 'enum';
  default: string;
  options?: string[];
  description: string;
  current: string;
  source: string;
};
type Credential = { name: string; env: string; description: string; source: string; hint?: string };

const field = 'w-full min-w-0 rounded-xl border border-line-strong bg-card px-3 py-2';

/**
 * Settings are the deployment's switches and values: a card for each kind of
 * them, and in it a card for each, said in plain words. A search looks through
 * all. A change is kept with its reason and asks for a recent sign-in.
 */
export function Settings() {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const [params] = useSearchParams();
  const [q, setQ] = useState('');
  const list = useQuery({ queryKey: ['settings'], queryFn: () => request<{ settings: Setting[] }>('GET', '/admin/settings') });
  const all = (list.data?.settings ?? []).map((s) => ({ ...s, words: settingWords[s.key] }));
  const groupOf = (s: (typeof all)[number]) => s.words?.group ?? 'other';
  const needle = q.trim().toLowerCase();
  const group = groups.find((g) => g.id === params.get('group'));
  const shown = needle
    ? all.filter((s) => [s.key, s.description, s.words?.title[lang], s.words?.text[lang]].some((x) => x?.toLowerCase().includes(needle)))
    : group
      ? all.filter((s) => groupOf(s) === group.id)
      : [];
  return (
    <>
      {group && !needle ? (
        <Head title={group.title[lang]} hint={group.text[lang]} up={<Up to="/admin?part=settings">{t('admin.settings')}</Up>} />
      ) : (
        <Head title={t('admin.settings')} />
      )}
      <input
        type="search"
        aria-label={t('admin.settingsSearch')}
        placeholder={t('admin.settingsSearch')}
        value={q}
        onChange={(e) => setQ(e.target.value)}
        className={field}
      />
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <div className={cards}>
        {!needle && !group
          ? groups
              .filter((g) => all.some((s) => groupOf(s) === g.id))
              .map((g) => <Way key={g.id} to={`/admin?part=settings&group=${g.id}`} icon={g.icon} title={g.title[lang]} text={g.text[lang]} />)
          : shown.map((s) => <SettingCard key={s.key} setting={s} />)}
      </div>
      {needle && list.isSuccess && shown.length === 0 && <p className="text-ink-muted">{t('admin.nothing')}</p>}
    </>
  );
}

function SettingCard({ setting }: { setting: Setting }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const act = useAct(['settings']);
  const [value, setValue] = useState(setting.current);
  const [reason, setReason] = useState('');
  const [round, setRound] = useState(0);
  const words = settingWords[setting.key];
  const title = words?.title[lang] ?? setting.key;
  const changed = value !== setting.current;
  const id = `setting-${setting.key}`;
  return (
    <form
      className={tile}
      onSubmit={(e) => {
        e.preventDefault();
        act.mutate(
          { method: 'PUT', path: `/admin/settings/${encodeURIComponent(setting.key)}`, body: { value, reason: reason.trim() } },
          { onSuccess: () => setReason('') },
        );
      }}
    >
      <div className="flex items-start justify-between gap-3">
        <h3 className="min-w-0 font-bold wrap-anywhere">{setting.kind === 'bool' ? title : <label htmlFor={id}>{title}</label>}</h3>
        {setting.kind === 'bool' && <Switch label={title} checked={value === 'true'} disabled={act.isPending} onChange={(on) => setValue(String(on))} />}
      </div>
      {words && <p className="text-sm text-ink-muted">{words.text[lang]}</p>}
      {setting.kind === 'enum' ? (
        <select id={id} value={value} onChange={(e) => setValue(e.target.value)} className={field}>
          {(setting.options ?? []).map((o) => (
            <option key={o} value={o}>
              {words?.options?.[o]?.[lang] ?? o}
            </option>
          ))}
        </select>
      ) : setting.kind === 'duration' && lasting(setting.current) ? (
        <Lasting key={round} id={id} value={value} onChange={setValue} />
      ) : setting.kind === 'bool' ? null : (
        <input id={id} inputMode={setting.kind === 'int' ? 'numeric' : undefined} value={value} onChange={(e) => setValue(e.target.value)} className={field} />
      )}
      {changed && (
        <div className="space-y-2">
          <input aria-label={t('admin.reason')} placeholder={t('admin.reason')} value={reason} onChange={(e) => setReason(e.target.value)} className={field} />
          <div className="flex flex-wrap gap-2">
            <button type="submit" className={primary} disabled={act.isPending || !reason.trim()}>
              {t('admin.save')}
            </button>
            <button
              type="button"
              className={pill}
              onClick={() => {
                setValue(setting.current);
                setRound((n) => n + 1);
              }}
            >
              {t('common.cancel')}
            </button>
          </div>
        </div>
      )}
      <Failure error={act.error} />
      <details className="mt-auto text-sm text-ink-muted">
        <summary className="cursor-pointer py-1">{t('admin.more')}</summary>
        <p className="wrap-anywhere">{setting.description}</p>
        <p className="mt-1 font-mono text-xs wrap-anywhere">
          {setting.key} · {t(`admin.source.${setting.source}` as 'admin.source.default')}
        </p>
      </details>
    </form>
  );
}

const units = { m: 1, h: 60, d: 1440 } as const;
type Unit = keyof typeof units;

/** lasting reads a Go duration of whole minutes as the largest unit it is whole in; null when it is not one. */
export function lasting(raw: string): { n: number; unit: Unit } | null {
  if (raw === '0') return { n: 0, unit: 'm' };
  const read = /^(?:(\d+)h)?(?:(\d+)m)?(?:0s)?$/.exec(raw);
  if (!read || (!read[1] && !read[2])) return null;
  const minutes = Number(read[1] ?? 0) * 60 + Number(read[2] ?? 0);
  const unit: Unit = minutes === 0 ? 'm' : minutes % 1440 === 0 ? 'd' : minutes % 60 === 0 ? 'h' : 'm';
  return { n: minutes / units[unit], unit };
}

/** spell writes it for the server, which knows hours and minutes. */
const spell = (n: number, unit: Unit) => (unit === 'm' ? `${n}m` : `${n * (units[unit] / 60)}h`);

/** Lasting is a length of time: a number and its unit. */
function Lasting({ id, value, onChange }: { id: string; value: string; onChange: (raw: string) => void }) {
  const t = useT();
  const [unit, setUnit] = useState<Unit>(lasting(value)?.unit ?? 'm');
  const minutes = lasting(value);
  const n = minutes ? (minutes.n * units[minutes.unit]) / units[unit] : 0;
  return (
    <div className="flex gap-2">
      <input
        id={id}
        type="number"
        min={0}
        step={1}
        value={n}
        onChange={(e) => onChange(spell(Math.max(0, Math.round(Number(e.target.value))), unit))}
        className={field}
      />
      <select
        aria-label={t('admin.unit')}
        value={unit}
        onChange={(e) => {
          setUnit(e.target.value as Unit);
          onChange(spell(n, e.target.value as Unit));
        }}
        className={field}
      >
        <option value="m">{t('admin.unit.m')}</option>
        <option value="h">{t('admin.unit.h')}</option>
        <option value="d">{t('admin.unit.d')}</option>
      </select>
    </div>
  );
}

/**
 * Credentials are the keys the platform holds, a card for each service. Their
 * values are never shown back: only whether they are set, where one comes from
 * and its last four characters.
 */
export function Credentials() {
  const t = useT();
  const list = useQuery({ queryKey: ['credentials'], queryFn: () => request<{ credentials: Credential[] }>('GET', '/admin/credentials') });
  const all = list.data?.credentials ?? [];
  const known = new Set(providers.flatMap((p) => Object.keys(p.fields)));
  // A platform's own key has no words here: a card by the server's.
  const own = all
    .filter((c) => !known.has(c.name))
    .map((c): Provider => ({
      id: c.name,
      icon: 'key',
      title: { mn: c.name, en: c.name },
      text: { mn: c.description, en: c.description },
      fields: { [c.name]: c.name },
    }));
  return (
    <>
      <Head title={t('admin.credentials')} hint={t('admin.credentialsHint')} />
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <div className={cards}>
        {[...providers, ...own].map((p) => {
          const held = all.filter((c) => c.name in p.fields);
          return held.length > 0 && <ProviderCard key={p.id} provider={p} held={held} />;
        })}
      </div>
    </>
  );
}

function ProviderCard({ provider, held }: { provider: Provider; held: Credential[] }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const [values, setValues] = useState<Record<string, string>>({});
  const refresh = () => void client.invalidateQueries({ queryKey: ['credentials'] });
  const typed = held.filter((c) => values[c.name]?.trim());
  const save = useMutation({
    mutationFn: async () => {
      for (const c of typed) await request('PUT', `/admin/credentials/${encodeURIComponent(c.name)}`, { value: values[c.name] });
    },
    onSuccess: () => {
      setValues({});
      setOpen(false);
    },
    onSettled: refresh,
  });
  const clear = useAct(['credentials']);
  const set = held.filter((c) => c.source !== 'unset').length;
  const title = provider.title[lang];
  const back = provider.back && window.location.origin + provider.back;
  return (
    <section className={`${tile} ${open ? 'sm:col-span-2 xl:col-span-3' : ''}`} aria-label={title}>
      <div className="flex items-start justify-between gap-2">
        <span className="grid size-11 place-items-center rounded-2xl bg-accent text-link">
          <Icon name={provider.icon} className="size-[22px]" />
        </span>
        <Badge tone={set === held.length ? 'good' : set > 0 ? 'warn' : 'quiet'}>
          {t(set === held.length ? 'admin.set' : set > 0 ? 'admin.partlySet' : 'admin.unset')}
        </Badge>
      </div>
      <div className="flex-1">
        <h3 className="text-lg font-bold wrap-anywhere">{title}</h3>
        <p className="text-sm text-ink-muted">{provider.text[lang]}</p>
      </div>
      {!open ? (
        <button
          type="button"
          className={`${pill} self-start`}
          aria-label={`${t(set > 0 ? 'admin.change' : 'admin.setUp')}: ${title}`}
          onClick={() => setOpen(true)}
        >
          {t(set > 0 ? 'admin.change' : 'admin.setUp')}
        </button>
      ) : (
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          {provider.docs && (
            <p>
              <a href={provider.docs} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 text-link underline">
                {t('admin.getKey')}
                <Icon name="external" className="size-4" />
              </a>
            </p>
          )}
          {back && (
            <div>
              <p className="text-sm text-ink-muted">{t('admin.returnAddress')}</p>
              <p className="mt-1 rounded-xl bg-muted px-3 py-2 font-mono text-sm break-all select-all">{back}</p>
            </div>
          )}
          {held.map((c) => (
            <div key={c.name}>
              <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <label htmlFor={`credential-${c.name}`} className="font-medium">
                  {provider.fields[c.name]}
                </label>
                <span className="text-sm text-ink-muted">
                  {c.source === 'unset' ? t('admin.unset') : `${t(`admin.source.${c.source}` as 'admin.source.default')}${c.hint ? ` · …${c.hint}` : ''}`}
                </span>
              </div>
              <div className="mt-1 flex gap-2">
                <input
                  id={`credential-${c.name}`}
                  type="password"
                  autoComplete="off"
                  value={values[c.name] ?? ''}
                  onChange={(e) => setValues((v) => ({ ...v, [c.name]: e.target.value }))}
                  placeholder={t('admin.newValue')}
                  className={field}
                />
                {c.source === 'database' && (
                  <button
                    type="button"
                    className={risky}
                    disabled={clear.isPending}
                    aria-label={`${t('admin.clear')}: ${provider.fields[c.name]}`}
                    onClick={() =>
                      window.confirm(t('admin.clearConfirm', { name: `${title}: ${provider.fields[c.name]}` })) &&
                      clear.mutate({ method: 'DELETE', path: `/admin/credentials/${encodeURIComponent(c.name)}` })
                    }
                  >
                    {t('admin.clear')}
                  </button>
                )}
              </div>
            </div>
          ))}
          <Failure error={save.error ?? clear.error} />
          <div className="flex gap-2">
            <button type="submit" className={primary} disabled={save.isPending || typed.length === 0}>
              {t('admin.save')}
            </button>
            <button type="button" className={pill} onClick={() => setOpen(false)}>
              {t('common.cancel')}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}
