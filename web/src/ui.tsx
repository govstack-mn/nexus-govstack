import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { errorText, useT } from './lib/i18n';
import { request } from './lib/api';
import { needsSignIn, signInAgain } from './auth/again';
import { Icon, type IconName } from './shell/icons';

/** The shared looks: one card, one list row and three buttons for the whole app. */
export const card = 'space-y-3 rounded-card border border-line bg-card p-5 md:p-6';
export const row = 'flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line py-2.5 last:border-0';
export const pill =
  'shrink-0 rounded-xl border border-line-strong bg-card px-3.5 py-1.5 text-sm font-semibold text-link hover:bg-accent disabled:border-line disabled:bg-muted disabled:text-ink-muted';
/** risky is a small button for a deed that takes something away. */
export const risky =
  'shrink-0 rounded-xl border border-line-strong bg-card px-3.5 py-1.5 text-sm font-semibold text-danger hover:bg-danger-soft disabled:border-line disabled:bg-muted disabled:text-ink-muted';
export const primary = 'rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-white hover:bg-primary-strong disabled:bg-muted disabled:text-ink-muted';

/** useAct sends one request and refreshes the queries it touched. */
export function useAct(keys: string[]) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ method, path, body }: { method: string; path: string; body?: unknown }) => request(method, path, body),
    onSuccess: () => keys.forEach((k) => void client.invalidateQueries({ queryKey: [k] })),
  });
}

/**
 * Failure says what went wrong, in the reader's language; nothing when nothing
 * did. One that a new sign-in answers has the button for it.
 */
export function Failure({ error, className = 'text-sm' }: { error: unknown; className?: string }) {
  const t = useT();
  if (!error) return null;
  return (
    <>
      <p role="alert" className={`${className} text-danger`}>
        {errorText(t, error)}
      </p>
      {needsSignIn((error as { code?: string }).code) && (
        <button type="button" className={pill} onClick={() => void signInAgain()}>
          {t('signin.again')}
        </button>
      )}
    </>
  );
}

/** Page is one settings page: a title, a hint under it, and its cards. */
export function Page({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-6xl space-y-6 px-4 pt-1 pb-8 md:px-6">
        <header>
          <h1 className="text-3xl font-extrabold tracking-tight wrap-anywhere">{title}</h1>
          {hint && <p className="mt-1 text-ink-muted">{hint}</p>}
        </header>
        {children}
      </div>
    </div>
  );
}

export function Loading({ className = 'text-sm' }: { className?: string }) {
  const t = useT();
  return <p className={`${className} text-ink-muted`}>{t('common.loading')}</p>;
}

/** cards lays cards side by side, as many as fit. */
export const cards = 'grid gap-3 sm:grid-cols-2 xl:grid-cols-3';
/** tile is one card of many: smaller than card, its action at the bottom. */
export const tile = 'flex min-w-0 flex-col gap-3 rounded-card border border-line bg-card p-5';

/** Badge is a card's state in a word or two; the colour only repeats it. */
export function Badge({ tone = 'quiet', children }: { tone?: 'good' | 'warn' | 'bad' | 'quiet'; children: ReactNode }) {
  const look = { good: 'bg-success-soft text-success', warn: 'bg-warn-soft text-warn', bad: 'bg-danger-soft text-danger', quiet: 'bg-muted text-ink-muted' }[
    tone
  ];
  return <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-sm font-medium ${look}`}>{children}</span>;
}

/** Way is a card that is the way to a page: an icon, a name and a line on what is there. */
export function Way({ to, icon, title, text, badge }: { to: string; icon: IconName; title: string; text?: string; badge?: ReactNode }) {
  return (
    <Link to={to} className={`${tile} hover:border-link hover:ring-1 hover:ring-link`}>
      <span className="flex items-start justify-between gap-2">
        <span className="grid size-11 place-items-center rounded-full bg-primary text-white">
          <Icon name={icon} className="size-[22px]" />
        </span>
        {badge}
      </span>
      <span>
        <span className="block font-head text-lg font-bold">{title}</span>
        {text && <span className="block text-sm text-ink-muted">{text}</span>}
      </span>
    </Link>
  );
}

/** Up is the way from a page back to the cards it was chosen from. */
export function Up({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="-ml-2 inline-flex items-center gap-2 rounded-xl px-2 py-2 font-medium text-link hover:bg-accent">
      <Icon name="back" className="size-[18px]" />
      {children}
    </Link>
  );
}

/** Switch is on or off, with what it is for as its label. */
export function Switch({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  return (
    <input
      type="checkbox"
      role="switch"
      aria-label={label}
      checked={checked}
      disabled={disabled}
      onChange={(e) => onChange(e.target.checked)}
      className="relative h-7 w-12 shrink-0 cursor-pointer appearance-none rounded-full bg-line-strong transition-colors before:absolute before:top-1 before:left-1 before:size-5 before:rounded-full before:bg-white before:transition-transform checked:bg-primary checked:before:translate-x-5 disabled:opacity-50"
    />
  );
}

/** Face is a person's or a team's round sign: up to two letters of the name. */
export function Face({ name }: { name: string }) {
  return (
    <span aria-hidden className="grid size-11 shrink-0 place-items-center rounded-full bg-accent font-semibold text-link">
      {letters(name)}
    </span>
  );
}

/** letters are up to two first letters of a name. */
export const letters = (name: string) =>
  name
    .trim()
    .split(/[\s@._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]!.toUpperCase())
    .join('');
