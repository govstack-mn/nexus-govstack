import { useState } from 'react';
import { useT } from '../lib/i18n';
import { field, risky } from '../ui';

/** Reason asks why before a protective act, and keeps it with the act. */
export function Reason({ label, busy, onSubmit }: { label: string; busy: boolean; onSubmit: (reason: string) => void }) {
  const t = useT();
  const [reason, setReason] = useState('');
  return (
    <form
      className="flex gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit(reason.trim());
      }}
    >
      <input aria-label={t('admin.reason')} placeholder={t('admin.reason')} value={reason} onChange={(e) => setReason(e.target.value)} className={field} />
      <button type="submit" className={risky} disabled={busy || !reason.trim()}>
        {label}
      </button>
    </form>
  );
}
