import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { errorText, useT } from './lib/i18n';
import { request } from './lib/api';
import { needsSignIn, signInAgain } from './auth/again';
import { Icon, type IconName } from './shell/icons';

/** The shared looks: one card, one list row and three buttons for the whole app. */
export const card = 'space-y-3 rounded-card border border-line bg-card p-5 md:p-6';
export const pill =
  'ui-button shrink-0 rounded-xl border border-line-strong bg-card px-3.5 py-1.5 text-sm font-semibold text-link hover:bg-accent disabled:border-line disabled:bg-muted disabled:text-ink-muted';
/** risky is a small button for a deed that takes something away. */
export const risky =
  'ui-button shrink-0 rounded-xl border border-line-strong bg-card px-3.5 py-1.5 text-sm font-semibold text-danger hover:bg-danger-soft disabled:border-line disabled:bg-muted disabled:text-ink-muted';
export const primary =
  'ui-button rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-white hover:bg-primary-strong disabled:bg-muted disabled:text-ink-muted';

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

export function Loading({ className = 'text-sm' }: { className?: string }) {
  const t = useT();
  return <p className={`${className} text-ink-muted`}>{t('common.loading')}</p>;
}

/** Empty stands where there is nothing yet, and says so. */
export function Empty({ children }: { children: ReactNode }) {
  return <p className="ui-empty">{children}</p>;
}

/** Note is a message that waits for the reader: a sign and its words, and what they can do about it. */
export function Note({ tone = 'warn', role = 'status', children }: { tone?: 'warn' | 'bad'; role?: 'status' | 'alert'; children: ReactNode }) {
  return (
    <div role={role} data-tone={tone} className="ui-note">
      <div className="space-y-3">{children}</div>
    </div>
  );
}

/** Badge is a card's state in a word or two; the colour only repeats it. */
export function Badge({ tone = 'quiet', children }: { tone?: 'good' | 'warn' | 'bad' | 'quiet'; children: ReactNode }) {
  const look = { good: 'bg-success-soft text-success', warn: 'bg-warn-soft text-warn', bad: 'bg-danger-soft text-danger', quiet: 'bg-muted text-ink-muted' }[
    tone
  ];
  return (
    <span data-tone={tone} className={`ui-badge shrink-0 rounded-full px-2.5 py-0.5 text-sm font-medium ${look}`}>
      {children}
    </span>
  );
}

const segment = 'ui-tab flex min-h-10 items-center gap-2 rounded-xl px-2 sm:px-3.5 text-sm font-semibold';
const chosen = 'bg-primary text-white';

/** Switcher shows one of several lists of the same kind, in the same place. */
export function Switcher<T extends string>({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: { id: T; text: string; count?: number }[];
  value: T;
  onChange: (id: T) => void;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className="ui-tabs flex w-fit max-w-full flex-wrap gap-0.5 rounded-2xl sm:gap-1 border border-line bg-card p-1 print:hidden"
    >
      {options.map((o) => (
        <button
          key={o.id}
          type="button"
          aria-pressed={o.id === value}
          className={`${segment} ${o.id === value ? chosen : 'hover:bg-accent'}`}
          onClick={() => onChange(o.id)}
        >
          {o.text} {o.count !== undefined && <span className="ui-count tabular-nums">{o.count}</span>}
        </button>
      ))}
    </div>
  );
}

export type TabLink = { to: string; label: string; current: boolean; badge?: ReactNode };

/** Tabs are the ways to the parts of a screen; the address says which one is open. */
export function Tabs({ label, tabs }: { label: string; tabs: TabLink[] }) {
  return (
    <nav aria-label={label} className="ui-tabs flex w-fit max-w-full flex-wrap gap-0.5 rounded-2xl sm:gap-1 border border-line bg-card p-1 print:hidden">
      {tabs.map((tab) => (
        <Link key={tab.to} to={tab.to} aria-current={tab.current ? 'page' : undefined} className={`${segment} ${tab.current ? chosen : 'hover:bg-accent'}`}>
          {tab.label}
          {tab.badge}
        </Link>
      ))}
    </nav>
  );
}

/** Board is a screen that holds everything of its kind: what it is, its parts as tabs, and the part that is open. */
export function Board({ title, lead, text, tabs, children }: { title: string; lead?: ReactNode; text?: string; tabs: TabLink[]; children: ReactNode }) {
  return (
    <div className="h-full overflow-y-auto">
      <div className="space-y-4 p-4 pb-8">
        <header className="flex flex-wrap items-center gap-x-6 gap-y-3">
          <div className="flex min-w-0 items-center gap-3">
            {lead}
            <div className="min-w-0">
              <h1 className="text-2xl font-extrabold tracking-tight">{title}</h1>
              {text && <p className="text-sm text-ink-muted wrap-anywhere">{text}</p>}
            </div>
          </div>
          {tabs.length > 1 && (
            <div className="md:ml-auto">
              <Tabs label={title} tabs={tabs} />
            </div>
          )}
        </header>
        {children}
      </div>
    </div>
  );
}

/** columns are the two stacks of sections of a board; one under the other on a phone. */
export const columns = 'grid items-start gap-4 lg:grid-cols-2 [&>div]:min-w-0 [&>div]:space-y-4';

/** Section is one subject on a board: its name, its own deed beside it, and its rows. An address that ends in its id opens at it. */
export function Section({ id, title, hint, action, children }: { id?: string; title: string; hint?: ReactNode; action?: ReactNode; children: ReactNode }) {
  const own = useId();
  return (
    <section id={id} aria-labelledby={own} className="min-w-0 scroll-mt-4 break-inside-avoid rounded-card border border-line bg-card p-4 md:p-5">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <h2 id={own} className="text-xl font-extrabold">
          {title}
        </h2>
        {action}
      </div>
      {hint && <p className="mt-0.5 text-sm text-ink-muted">{hint}</p>}
      <div className="mt-4 space-y-3">{children}</div>
    </section>
  );
}

/** field is a box to type or choose in. */
export const field = 'ui-field w-full min-w-0 rounded-xl border border-line-strong bg-card px-3 py-2';

/** Labelled is a field with its name over it. */
export function Labelled({ text, hint, children }: { text: string; hint?: string; children: ReactNode }) {
  return (
    <label className="block space-y-1">
      <span className="block text-sm font-semibold">{text}</span>
      {children}
      {hint && <span className="block text-sm text-ink-muted">{hint}</span>}
    </label>
  );
}

/** rows is a list of Row, each a soft block; rowsWide is one in as many columns as there is room for (look/blocks.css). */
export const rows = 'ui-rows';
export const rowsWide = 'ui-rows ui-rows-wide';

/** Row is one thing of a list. What more there is to it, and to do with it, opens over the page (onOpen). */
export function Row({
  lead,
  title,
  text,
  end,
  deed,
  tone,
  onOpen,
}: {
  lead?: ReactNode;
  title: string;
  text?: ReactNode;
  end?: ReactNode;
  /** The one thing done most, a press away: a switch, a way in. */
  deed?: ReactNode;
  /** bad is what does not work until somebody does something; its words say it too. */
  tone?: 'bad';
  onOpen?: () => void;
}) {
  const inside = (
    <>
      {lead && <span className="ui-lead">{lead}</span>}
      <span className="min-w-0 flex-1">
        <span className="line-clamp-2 font-semibold wrap-anywhere">{title}</span>
        {text && <span className="line-clamp-2 text-sm text-ink-muted wrap-anywhere">{text}</span>}
      </span>
      {end && <span className="ui-end">{end}</span>}
    </>
  );
  return (
    <li className="ui-item" data-tone={tone}>
      {onOpen ? (
        <button type="button" aria-haspopup="dialog" className="ui-row" onClick={onOpen}>
          {inside}
          {!deed && <Icon name="next" className="ui-next size-4 shrink-0 text-ink-subtle" />}
        </button>
      ) : (
        <span className="ui-row">{inside}</span>
      )}
      {deed && <span className="ui-deed">{deed}</span>}
    </li>
  );
}

/** Few shows the first rows of a long list, and the rest when asked. */
export function Few<T>({ items, most = 5, children }: { items: T[]; most?: number; children: (item: T) => ReactNode }) {
  const t = useT();
  const [all, setAll] = useState(false);
  return (
    <>
      <ul className={rows}>{(all ? items : items.slice(0, most)).map(children)}</ul>
      {items.length > most && (
        <button type="button" className={`${pill} mt-3`} onClick={() => setAll(!all)}>
          {all ? t('shell.fewer') : `${t('shell.all')} (${items.length})`}
        </button>
      )}
    </>
  );
}

/**
 * Popup is a thing opened over the page: its details and its deeds. On a phone
 * it comes from the bottom. Esc and the cross close it, and so does a press
 * beside it, unless something was typed that would be lost.
 */
export function Popup({ title, hint, wide, onClose, children }: { title: string; hint?: ReactNode; wide?: boolean; onClose: () => void; children: ReactNode }) {
  const t = useT();
  const box = useRef<HTMLDialogElement>(null);
  const typed = useRef(false);
  const id = useId();
  useEffect(() => {
    const dialog = box.current!;
    dialog.showModal();
    return () => dialog.close(); // gives the focus back to what opened it
  }, []);
  return (
    <dialog
      ref={box}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onInput={() => (typed.current = true)}
      onMouseDown={(e) => e.target === e.currentTarget && !typed.current && onClose()}
      className={`mx-auto mt-auto mb-0 w-full max-w-none rounded-t-3xl border border-line bg-card p-0 text-ink shadow-2xl backdrop:bg-black/45 sm:my-auto sm:rounded-3xl ${wide ? 'sm:max-w-4xl' : 'sm:max-w-lg'}`}
    >
      <div className="flex max-h-[88dvh] flex-col">
        <div className="flex items-start justify-between gap-3 px-5 pt-5">
          <div className="min-w-0">
            <h2 id={id} className="text-xl font-bold wrap-anywhere">
              {title}
            </h2>
            {hint && <p className="mt-0.5 text-sm text-ink-muted wrap-anywhere">{hint}</p>}
          </div>
          <button
            type="button"
            aria-label={t('common.close')}
            className="grid size-11 shrink-0 place-items-center rounded-full text-ink-muted hover:bg-muted"
            onClick={onClose}
          >
            <Icon name="close" className="size-5" />
          </button>
        </div>
        <div className="min-h-0 space-y-4 overflow-y-auto p-5">{children}</div>
      </div>
    </dialog>
  );
}

/** Sure is a deed that asks once more, in its place, before it is done. */
export function Sure({
  label,
  question,
  look = risky,
  disabled,
  onYes,
}: {
  label: string;
  question: string;
  look?: string;
  disabled?: boolean;
  onYes: () => void;
}) {
  const t = useT();
  const [asked, setAsked] = useState(false);
  if (!asked)
    return (
      <button type="button" className={look} disabled={disabled} onClick={() => setAsked(true)}>
        {label}
      </button>
    );
  return (
    <div role="group" aria-label={question} className="w-full space-y-3 rounded-2xl bg-muted p-4">
      <p className="font-medium wrap-anywhere">{question}</p>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          autoFocus
          className={look}
          disabled={disabled}
          onClick={() => {
            setAsked(false);
            onYes();
          }}
        >
          {label}
        </button>
        <button type="button" className={pill} onClick={() => setAsked(false)}>
          {t('common.cancel')}
        </button>
      </div>
    </div>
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
      className="ui-switch relative h-7 w-12 shrink-0 cursor-pointer appearance-none rounded-full transition-colors disabled:opacity-50"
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

/** Sign is a thing's picture in the same disc, where it has no face. */
export function Sign({ name }: { name: IconName }) {
  return (
    <span className="grid size-11 shrink-0 place-items-center rounded-full bg-card text-link">
      <Icon name={name} className="size-5" />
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
