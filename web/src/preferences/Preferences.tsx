import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Me } from '../lib/types';
import { request } from '../lib/api';
import { useT } from '../lib/i18n';
import { Failure, Popup, Row, Section, field, primary, rows } from '../ui';
import { usePageAction } from '../home/page';

type Instructions = { content: string };

/**
 * Preferences is what the assistant keeps in mind: the person's own
 * instructions in this workspace and, for its administrators, the workspace's.
 */
export function Preferences({ me }: { me: Me }) {
  const t = useT();
  return (
    <Section id="instructions" title={t('preferences.title')}>
      <ul className={rows}>
        <Editor path="/me/instructions" title={t('preferences.mine')} hint={t('preferences.mineHint')} limit={3000} editable />
        {me.workspace_type === 'team' && (
          <Editor
            path="/workspace/instructions"
            title={t('preferences.workspace')}
            hint={me.is_admin ? t('preferences.workspaceHint') : t('preferences.workspaceReadOnly')}
            limit={6000}
            editable={me.is_admin}
          />
        )}
      </ul>
    </Section>
  );
}

/** Editor is one instruction: how it begins on the page, and the whole of it to read or write in a popup. */
function Editor({ path, title, hint, limit, editable }: { path: string; title: string; hint: string; limit: number; editable: boolean }) {
  const t = useT();
  const client = useQueryClient();
  const key = ['instructions', path];
  const { data, error } = useQuery({ queryKey: key, queryFn: () => request<Instructions>('GET', path) });
  const [draft, setDraft] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const save = useMutation({
    mutationFn: (content: string) => request<Instructions>('PUT', path, { content }),
    onSuccess: (saved) => {
      client.setQueryData(key, saved);
      close();
    },
  });
  const close = () => {
    setOpen(false);
    setDraft(null);
  };
  const text = draft ?? data?.content ?? '';
  usePageAction({ deeds: [editable && !!data && { icon: 'note', text: `${title}: ${t('action.write')}`, onPress: () => setOpen(true) }] });
  return (
    <>
      <Row title={title} text={data?.content || t('preferences.none')} onOpen={() => setOpen(true)} />
      {open && (
        <Popup title={title} hint={hint} wide onClose={close}>
          <Failure error={error ?? save.error} />
          {editable ? (
            <>
              <textarea
                aria-label={title}
                className={`${field} min-h-56`}
                maxLength={limit}
                value={text}
                disabled={!data}
                onChange={(e) => setDraft(e.target.value)}
              />
              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-ink-muted tabular-nums">
                  {text.length}/{limit}
                </span>
                <button type="button" className={primary} disabled={draft === null || save.isPending} onClick={() => save.mutate(text)}>
                  {t('common.save')}
                </button>
              </div>
            </>
          ) : (
            <p className="whitespace-pre-wrap wrap-anywhere">{data?.content || t('preferences.none')}</p>
          )}
        </Popup>
      )}
    </>
  );
}
