import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, request } from '../lib/api';
import { stamp } from '../lib/date';
import { useT } from '../lib/i18n';
import { Markdown } from '../chat/Markdown';
import { settingsPath } from '../settings/path';
import { usePageAction } from '../home/page';
import { Badge, Failure, Few, Loading, Popup, Row, Section, Sure } from '../ui';

/** Item is one thing an assistant sent (GET /me/received); body only when it is opened. */
type Item = { id: string; source: string; title: string; body?: string; created_at: string; read_at: string | null };

const listKey = ['received'];
/** LISTED is how many the server lists at once. */
const LISTED = 200;

/** Received is what the person's AI assistants sent here. open is the one a link names (/account/received/:id). */
export function Received({ open: linked }: { open?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const [chosen, setChosen] = useState<string | null>(null);
  const open = chosen ?? linked;
  const list = useQuery({ queryKey: listKey, queryFn: () => request<{ items: Item[] | null }>('GET', '/me/received') });
  const meta = useQuery({ queryKey: ['mcp-metadata'], queryFn: () => request<{ connect_url?: string }>('GET', '/mcp/metadata'), retry: false });
  const items = list.data?.items ?? [];
  const close = () => {
    setChosen(null);
    if (linked) navigate(settingsPath('received'), { replace: true });
  };
  usePageAction({
    todo: items
      .filter((one) => !one.read_at)
      .slice(0, 3)
      .map((one) => ({ icon: 'file', text: `${one.source}: ${one.title}`, onPress: () => setChosen(one.id) })),
  });
  return (
    <Section id="received" title={t('received.title')} hint={t('received.hint')}>
      {meta.data?.connect_url && <p className="rounded-xl bg-muted px-3 py-2 font-mono text-sm break-all select-all">{meta.data.connect_url}</p>}
      <Failure error={list.error} />
      <Few items={items}>
        {(item) => (
          <Row
            key={item.id}
            title={item.title}
            text={`${item.source} · ${stamp(item.created_at)}`}
            end={!item.read_at && <Badge tone="good">{t('received.new')}</Badge>}
            onOpen={() => setChosen(item.id)}
          />
        )}
      </Few>
      {items.length >= LISTED && <p className="mt-2 text-sm text-ink-muted">{t('received.full', { count: String(LISTED) })}</p>}
      {open && <One key={open} id={open} onClose={close} />}
    </Section>
  );
}

function One({ id, onClose }: { id: string; onClose: () => void }) {
  const t = useT();
  const client = useQueryClient();
  const item = useQuery({
    queryKey: [...listKey, id],
    queryFn: async () => {
      const got = await request<Item>('GET', `/me/received/${encodeURIComponent(id)}`);
      // Opened, it is no longer new in the list.
      void client.invalidateQueries({ queryKey: listKey, exact: true });
      return got;
    },
    retry: false,
  });
  const remove = useMutation({
    mutationFn: () => request('DELETE', `/me/received/${encodeURIComponent(id)}`),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: listKey, exact: true });
      onClose();
    },
  });
  const missing = item.error instanceof ApiError && item.error.status === 404;
  return (
    <Popup title={item.data?.title ?? t('received.title')} hint={item.data && `${item.data.source} · ${stamp(item.data.created_at)}`} wide onClose={onClose}>
      {item.isPending && <Loading />}
      {missing ? <p>{t('received.missing')}</p> : <Failure error={item.error ?? remove.error} />}
      {item.data && (
        <>
          <article className="wrap-anywhere">
            <Markdown text={item.data.body ?? ''} />
          </article>
          <Sure
            label={t('received.delete')}
            question={t('received.deleteConfirm', { title: item.data.title })}
            disabled={remove.isPending}
            onYes={() => remove.mutate()}
          />
        </>
      )}
    </Popup>
  );
}
