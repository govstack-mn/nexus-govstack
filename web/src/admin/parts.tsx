import { useState, type ReactNode } from 'react';
import { useT } from '../lib/i18n';
import { Up, pill } from '../ui';

/** Reason asks why before a protective act, and keeps it with the act. */
export function Reason({ label, onSubmit }: { label: string; onSubmit: (reason: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState('');
  if (!open) {
    return (
      <button type="button" className={pill} onClick={() => setOpen(true)}>
        {label}
      </button>
    );
  }
  return (
    <form
      className="flex w-full flex-wrap gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(reason.trim());
        setOpen(false);
        setReason('');
      }}
    >
      <input
        autoFocus
        aria-label={t('admin.reason')}
        placeholder={t('admin.reason')}
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        className="w-full min-w-0 rounded-xl border border-line-strong bg-card px-3 py-2 text-sm"
      />
      <button type="submit" className={pill} disabled={!reason.trim()}>
        {label}
      </button>
      <button type="button" className={pill} onClick={() => setOpen(false)}>
        {t('common.cancel')}
      </button>
    </form>
  );
}

/** Head is a part's name, with the way back to the cards it was chosen from. */
export function Head({ title, hint, up }: { title: string; hint?: string; up?: ReactNode }) {
  const t = useT();
  return (
    <header>
      {up ?? <Up to="/admin">{t('admin.title')}</Up>}
      <h1 className="mt-1 text-3xl font-extrabold tracking-tight">{title}</h1>
      {hint && <p className="mt-1 text-ink-muted">{hint}</p>}
    </header>
  );
}
