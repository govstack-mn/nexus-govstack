import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { Prompt } from './prompts';
import { request } from '../lib/api';
import { useT } from '../lib/i18n';
import { promptsKey, usePrompts } from './prompts';
import { usePageAction } from '../home/page';
import { Failure, Few, Labelled, Popup, Row, Section, field, pill, primary, risky } from '../ui';

/** Library is the person's saved prompts: add, change, delete. */
export function Library() {
  const t = useT();
  const { data, error } = usePrompts();
  // '' is a new one.
  const [open, setOpen] = useState<string | null>(null);
  const editing = data?.find((p) => p.id === open);
  usePageAction({ deeds: [{ icon: 'chat', text: t('prompts.add'), onPress: () => setOpen('') }] });
  return (
    <Section
      id="prompts"
      title={t('prompts.title')}
      hint={t('prompts.hint')}
      action={
        <button type="button" className={pill} onClick={() => setOpen('')}>
          {t('prompts.add')}
        </button>
      }
    >
      <Failure error={error} />
      <Few items={data ?? []}>{(p) => <Row key={p.id} title={`/${p.name}`} text={p.body} onOpen={() => setOpen(p.id)} />}</Few>
      {(open === '' || editing) && <Form key={open} prompt={editing} onDone={() => setOpen(null)} />}
    </Section>
  );
}

function Form({ prompt, onDone }: { prompt?: Prompt; onDone: () => void }) {
  const t = useT();
  const client = useQueryClient();
  const [name, setName] = useState(prompt?.name ?? '');
  const [body, setBody] = useState(prompt?.body ?? '');
  const onSuccess = () => {
    void client.invalidateQueries({ queryKey: promptsKey });
    onDone();
  };
  const save = useMutation({
    mutationFn: () => (prompt ? request('PUT', `/me/prompts/${prompt.id}`, { name, body }) : request('POST', '/me/prompts', { name, body })),
    onSuccess,
  });
  const remove = useMutation({ mutationFn: () => request('DELETE', `/me/prompts/${prompt!.id}`), onSuccess });
  return (
    <Popup title={prompt ? `/${prompt.name}` : t('prompts.add')} onClose={onDone}>
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <Labelled text={t('prompts.name')}>
          <input className={field} maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        </Labelled>
        <Labelled text={t('prompts.body')}>
          <textarea className={`${field} min-h-36`} maxLength={6000} value={body} onChange={(e) => setBody(e.target.value)} />
        </Labelled>
        <Failure error={save.error ?? remove.error} />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <button type="submit" className={primary} disabled={!name.trim() || !body.trim() || save.isPending}>
            {t('common.save')}
          </button>
          {prompt && (
            <button type="button" className={risky} disabled={remove.isPending} onClick={() => remove.mutate()}>
              {t('chat.delete')}
            </button>
          )}
        </div>
      </form>
    </Popup>
  );
}
