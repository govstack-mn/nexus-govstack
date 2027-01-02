import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { errorText, useT } from '../lib/i18n';
import { ApiError, request } from '../lib/api';
import { Empty, Failure, Labelled, Loading, Popup, Row, Section, Sure, field, pill, primary, rowsWide } from '../ui';
import { ForAction } from '../home/page';

type Key = { id: string; name: string; expires_at: string; key?: string };
type Block = { id: string; available: boolean; keys: Key[] };
type Sandbox = { url: string; blocks: Block[] };
const names = ['messaging', 'consent', 'registries', 'workflow'] as const;

const day = (iso: string) => iso.slice(0, 10).replaceAll('-', '.');

/** SandboxKeys is where a developer takes a trial key without asking anybody. A deployment without a sandbox says so. */
export function SandboxKeys() {
  const t = useT();
  const client = useQueryClient();
  const sandbox = useQuery({ queryKey: ['sandbox-keys'], queryFn: () => request<Sandbox>('GET', '/sandbox-keys'), retry: false });
  const [block, setBlock] = useState('');
  const [name, setName] = useState('');
  const [open, setOpen] = useState<string | null>(null);
  const close = () => setOpen(null);
  const [made, setMade] = useState<{ block: string; key: string } | null>(null);
  const again = () => client.invalidateQueries({ queryKey: ['sandbox-keys'] });
  const take = useMutation({
    mutationFn: (body: { block: string; name: string }) => request<Key>('POST', '/sandbox-keys', body),
    onSuccess: (key, { block }) => {
      setMade({ block, key: key.key ?? '' });
      setName('');
      close();
      void again();
    },
  });
  const revoke = useMutation({
    mutationFn: ({ block, id }: { block: string; id: string }) => request<void>('DELETE', `/sandbox-keys/${block}/${encodeURIComponent(id)}`),
    onSuccess: again,
  });

  const blocks = sandbox.data?.blocks ?? [];
  if (sandbox.isPending) return <Loading />;
  if (sandbox.error && !(sandbox.error instanceof ApiError && sandbox.error.status === 404)) return <Failure error={sandbox.error} />;
  if (!sandbox.data || blocks.length === 0) return <p className="text-ink-muted">{t('sandbox.nowhere')}</p>;
  const label = (id: string) => {
    const known = names.find((n) => n === id);
    return known ? t(`sandbox.${known}`) : id;
  };
  const chosen = block || blocks[0].id;
  const failure = take.error ?? revoke.error;
  const words = failure && (failure instanceof ApiError && failure.status === 409 ? t('sandbox.full') : errorText(t, failure));
  const said = words && (
    <p role="alert" className="text-sm text-danger">
      {words}
    </p>
  );
  const keys = blocks.flatMap((b) => b.keys.map((k) => ({ ...k, block: b.id })));
  const one = keys.find((k) => k.id === open);
  const until = (k: (typeof keys)[number]) => `${label(k.block)} · ${t('sandbox.until', { date: day(k.expires_at) })}`;
  return (
    <Section
      title={t('sandbox.title')}
      hint={t('sandbox.hint')}
      action={
        <button type="button" className={primary} onClick={() => setOpen('new')}>
          {t('sandbox.take')}
        </button>
      }
    >
      <ForAction
        todo={keys
          .filter((k) => Date.parse(k.expires_at) - Date.now() < 7 * 86_400_000)
          .slice(0, 3)
          .map((k) => ({ icon: 'key', text: until(k), onPress: () => setOpen(k.id) }))}
        deeds={[{ icon: 'key', text: t('sandbox.take'), onPress: () => setOpen('new') }]}
      />
      {made && (
        <div role="status" className="my-2 rounded-2xl border border-primary bg-accent p-4 text-sm">
          <p className="font-semibold">{t('sandbox.once')}</p>
          <p className="mt-2 font-mono break-all select-all">{made.key}</p>
          <p className="mt-1 font-mono text-xs break-all">{`${sandbox.data.url}/${made.block}`}</p>
          <button type="button" className={`${pill} mt-2`} onClick={() => setMade(null)}>
            {t('dev.saved')}
          </button>
        </div>
      )}
      {blocks
        .filter((b) => !b.available)
        .map((b) => (
          <p key={b.id} className="py-1 text-sm text-ink-muted">
            {t('sandbox.down', { block: label(b.id) })}
          </p>
        ))}
      {keys.length === 0 && blocks.every((b) => b.available) && <Empty>{t('sandbox.none')}</Empty>}
      <ul className={rowsWide}>
        {keys.map((k) => (
          <Row key={k.id} title={k.name} text={until(k)} onOpen={() => setOpen(k.id)} />
        ))}
      </ul>
      {one && (
        <Popup title={one.name} hint={until(one)} onClose={close}>
          {said}
          <Sure
            label={t('sandbox.revoke')}
            question={t('sandbox.revokeConfirm', { name: one.name })}
            disabled={revoke.isPending}
            onYes={() => revoke.mutate({ block: one.block, id: one.id })}
          />
        </Popup>
      )}
      {open === 'new' && (
        <Popup title={t('sandbox.take')} onClose={close}>
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              take.mutate({ block: chosen, name: name.trim() });
            }}
          >
            <Labelled text={t('sandbox.block')}>
              <select className={field} value={chosen} onChange={(e) => setBlock(e.target.value)}>
                {blocks.map((b) => (
                  <option key={b.id} value={b.id}>
                    {label(b.id)}
                  </option>
                ))}
              </select>
            </Labelled>
            <Labelled text={t('sandbox.name')}>
              <input className={field} required maxLength={200} value={name} onChange={(e) => setName(e.target.value)} />
            </Labelled>
            {said}
            <button type="submit" disabled={take.isPending} className={primary}>
              {t('sandbox.take')}
            </button>
          </form>
        </Popup>
      )}
    </Section>
  );
}
