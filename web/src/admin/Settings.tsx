import { useState } from 'react';
import { useAtomValue } from 'jotai';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { langAtom, useT } from '../lib/i18n';
import { request } from '../lib/api';
import { finds } from '../lib/find';
import { Badge, Failure, Loading, Popup, Row, Section, Sure, Switch, field, primary, rows, rowsWide, useAct } from '../ui';
import { Icon } from '../shell/icons';
import { groups, providers, settingWords, type GroupId, type Provider } from './words';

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

/**
 * Settings are the deployment's switches and values, each with what it is now,
 * all on one screen by kind, with a search through them. A row opens the setting; a change is kept with its reason and
 * asks for a recent sign-in.
 */
export function Settings() {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const [q, setQ] = useState('');
  const [open, setOpen] = useState<string | null>(null);
  const list = useQuery({ queryKey: ['settings'], queryFn: () => request<{ settings: Setting[] }>('GET', '/admin/settings') });
  const all = (list.data?.settings ?? []).map((s) => ({ ...s, words: settingWords[s.key], group: settingWords[s.key]?.group ?? ('other' as GroupId) }));
  const needle = q.trim();
  const found = needle ? all.filter((s) => finds(needle, s.key, s.description, s.words?.title[lang], s.words?.text[lang])) : all;
  const shown = groups.filter((g) => found.some((s) => s.group === g.id));
  const one = all.find((s) => s.key === open);
  return (
    <>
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
      {list.isSuccess && shown.length === 0 && <p className="text-ink-muted">{t('admin.nothing')}</p>}
      <div className={shown.length > 1 ? 'gap-4 lg:columns-2 [&>section]:mb-4' : ''}>
        {shown.map((g) => (
          <Section key={g.id} title={g.title[lang]}>
            <ul className={shown.length > 1 ? rows : rowsWide}>
              {found
                .filter((s) => s.group === g.id)
                .map((s) => (
                  <Row key={s.key} title={s.words?.title[lang] ?? s.key} end={<Now setting={s} />} onOpen={() => setOpen(s.key)} />
                ))}
            </ul>
          </Section>
        ))}
      </div>
      {one && <Change key={one.key} setting={one} onClose={() => setOpen(null)} />}
    </>
  );
}

/** Now is what a setting is at present, in words. */
function Now({ setting }: { setting: Setting }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const { kind, current } = setting;
  if (kind === 'bool') return <Badge tone={current === 'true' ? 'good' : 'quiet'}>{t(current === 'true' ? 'connectors.on' : 'connectors.off')}</Badge>;
  const time = kind === 'duration' ? lasting(current) : null;
  const text = time ? `${time.n} ${t(`admin.unit.${time.unit}`)}` : (settingWords[setting.key]?.options?.[current]?.[lang] ?? current);
  return <span className="max-w-[45%] truncate text-sm text-ink-muted">{text || t('admin.empty')}</span>;
}

/** Change is one setting opened: what it does, its value and why it changes. */
function Change({ setting, onClose }: { setting: Setting; onClose: () => void }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const act = useAct(['settings']);
  const [value, setValue] = useState(setting.current);
  const [reason, setReason] = useState('');
  const words = settingWords[setting.key];
  const title = words?.title[lang] ?? setting.key;
  return (
    <Popup title={title} hint={words?.text[lang]} onClose={onClose}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          act.mutate(
            { method: 'PUT', path: `/admin/settings/${encodeURIComponent(setting.key)}`, body: { value, reason: reason.trim() } },
            { onSuccess: onClose },
          );
        }}
      >
        {setting.kind === 'enum' ? (
          <select aria-label={title} value={value} onChange={(e) => setValue(e.target.value)} className={field}>
            {(setting.options ?? []).map((o) => (
              <option key={o} value={o}>
                {words?.options?.[o]?.[lang] ?? o}
              </option>
            ))}
          </select>
        ) : setting.kind === 'duration' && lasting(setting.current) ? (
          <Lasting label={title} value={value} onChange={setValue} />
        ) : setting.kind === 'bool' ? (
          <p className="flex items-center gap-3">
            <Switch label={title} checked={value === 'true'} disabled={act.isPending} onChange={(on) => setValue(String(on))} />
            {t(value === 'true' ? 'connectors.on' : 'connectors.off')}
          </p>
        ) : (
          <input
            aria-label={title}
            inputMode={setting.kind === 'int' ? 'numeric' : undefined}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            className={field}
          />
        )}
        <input aria-label={t('admin.reason')} placeholder={t('admin.reason')} value={reason} onChange={(e) => setReason(e.target.value)} className={field} />
        <Failure error={act.error} />
        <button type="submit" className={primary} disabled={act.isPending || value === setting.current || !reason.trim()}>
          {t('admin.save')}
        </button>
      </form>
      <details className="text-sm text-ink-muted">
        <summary className="cursor-pointer py-1">{t('admin.more')}</summary>
        <p className="wrap-anywhere">{setting.description}</p>
        <p className="mt-1 font-mono text-xs wrap-anywhere">
          {setting.key} · {t(`admin.source.${setting.source}` as 'admin.source.default')}
        </p>
      </details>
    </Popup>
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
function Lasting({ label, value, onChange }: { label: string; value: string; onChange: (raw: string) => void }) {
  const t = useT();
  const [unit, setUnit] = useState<Unit>(lasting(value)?.unit ?? 'm');
  const minutes = lasting(value);
  const n = minutes ? (minutes.n * units[minutes.unit]) / units[unit] : 0;
  return (
    <div className="flex gap-2">
      <input
        aria-label={label}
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
 * Credentials are the keys the platform holds, a row for each service. Their
 * values are never shown back: only whether they are set, where one comes from
 * and its last four characters.
 */
export function Credentials() {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const [open, setOpen] = useState<string | null>(null);
  const list = useQuery({ queryKey: ['credentials'], queryFn: () => request<{ credentials: Credential[] }>('GET', '/admin/credentials') });
  const all = list.data?.credentials ?? [];
  const known = new Set(providers.flatMap((p) => Object.keys(p.fields)));
  // A platform's own key has no words here: a row by the server's.
  const own = all
    .filter((c) => !known.has(c.name))
    .map((c): Provider => ({
      id: c.name,
      icon: 'key',
      title: { mn: c.name, en: c.name },
      text: { mn: c.description, en: c.description },
      fields: { [c.name]: c.name },
    }));
  const held = (p: Provider) => all.filter((c) => c.name in p.fields);
  const listed = [...providers, ...own].filter((p) => held(p).length > 0);
  const one = listed.find((p) => p.id === open);
  return (
    <Section title={t('admin.credentials')} hint={t('admin.credentialsHint')}>
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <ul className={rowsWide}>
        {listed.map((p) => {
          const set = held(p).filter((c) => c.source !== 'unset').length;
          const whole = set === held(p).length;
          return (
            <Row
              key={p.id}
              lead={
                <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent text-link">
                  <Icon name={p.icon} className="size-5" />
                </span>
              }
              title={p.title[lang]}
              text={p.text[lang]}
              end={<Badge tone={whole ? 'good' : set > 0 ? 'warn' : 'quiet'}>{t(whole ? 'admin.set' : set > 0 ? 'admin.partlySet' : 'admin.unset')}</Badge>}
              onOpen={() => setOpen(p.id)}
            />
          );
        })}
      </ul>
      {one && <Keys key={one.id} provider={one} held={held(one)} onClose={() => setOpen(null)} />}
    </Section>
  );
}

/** Keys is one service opened: where its keys come from and the boxes for new ones. */
function Keys({ provider, held, onClose }: { provider: Provider; held: Credential[]; onClose: () => void }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const client = useQueryClient();
  const [values, setValues] = useState<Record<string, string>>({});
  const refresh = () => void client.invalidateQueries({ queryKey: ['credentials'] });
  const typed = held.filter((c) => values[c.name]?.trim());
  const save = useMutation({
    mutationFn: async () => {
      for (const c of typed) await request('PUT', `/admin/credentials/${encodeURIComponent(c.name)}`, { value: values[c.name] });
    },
    onSuccess: onClose,
    onSettled: refresh,
  });
  const clear = useAct(['credentials']);
  const title = provider.title[lang];
  const back = provider.back && window.location.origin + provider.back;
  return (
    <Popup title={title} hint={provider.text[lang]} onClose={onClose}>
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
            </div>
            {c.source === 'database' && (
              <div className="mt-2">
                <Sure
                  label={t('admin.clear')}
                  question={t('admin.clearConfirm', { name: `${title}: ${provider.fields[c.name]}` })}
                  disabled={clear.isPending}
                  onYes={() => clear.mutate({ method: 'DELETE', path: `/admin/credentials/${encodeURIComponent(c.name)}` })}
                />
              </div>
            )}
          </div>
        ))}
        <Failure error={save.error ?? clear.error} />
        <button type="submit" className={primary} disabled={save.isPending || typed.length === 0}>
          {t('admin.save')}
        </button>
      </form>
    </Popup>
  );
}
