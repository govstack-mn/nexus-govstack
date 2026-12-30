import { Link, useNavigate, useParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, request } from '../lib/api';
import { stamp } from '../lib/date';
import { useT } from '../lib/i18n';
import { Markdown } from '../chat/Markdown';
import { Badge, Failure, Loading, Page, Up, card, cards, risky, tile } from '../ui';

/** Item is one thing an assistant sent (GET /me/received); body only when it is opened. */
type Item = { id: string; source: string; title: string; body?: string; created_at: string; read_at: string | null };

const listKey = ['received'];
/** LISTED is how many the server lists at once. */
const LISTED = 200;

/** ReceivedPage is what the person's AI assistants sent here: the list, or one opened by its address. */
export function ReceivedPage() {
  const t = useT();
  const { id } = useParams();
  return (
    <div className="flex h-full flex-col bg-page">
      <div className="mx-auto w-full max-w-5xl shrink-0 px-4 pt-3 md:px-8">
        <Up to={id ? '/account/received' : '/settings'}>{t(id ? 'received.title' : 'settings.title')}</Up>
      </div>
      <div className="min-h-0 flex-1">{id ? <One key={id} id={id} /> : <List />}</div>
    </div>
  );
}

function List() {
  const t = useT();
  const list = useQuery({ queryKey: listKey, queryFn: () => request<{ items: Item[] | null }>('GET', '/me/received') });
  const meta = useQuery({ queryKey: ['mcp-metadata'], queryFn: () => request<{ connect_url?: string }>('GET', '/mcp/metadata'), retry: false });
  const items = list.data?.items ?? [];
  return (
    <Page title={t('received.title')} hint={t('received.hint')}>
      {meta.data?.connect_url && (
        <p className="text-sm text-ink-muted">
          {t('received.address')}: <span className="font-mono break-all text-ink select-all">{meta.data.connect_url}</span>
        </p>
      )}
      {list.isPending && <Loading />}
      <Failure error={list.error} />
      {list.isSuccess && items.length === 0 && <p className="text-ink-muted">{t('received.empty')}</p>}
      <ul className={cards}>
        {items.map((item) => (
          <li key={item.id}>
            <Link to={`/account/received/${item.id}`} className={`${tile} h-full hover:border-link hover:ring-1 hover:ring-link`}>
              <span className="flex items-start justify-between gap-2">
                <span className="line-clamp-3 min-w-0 font-bold wrap-anywhere">{item.title}</span>
                {!item.read_at && <Badge tone="good">{t('received.new')}</Badge>}
              </span>
              <span className="mt-auto text-sm text-ink-muted">
                {item.source} · {stamp(item.created_at)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {items.length >= LISTED && <p className="text-sm text-ink-muted">{t('received.full', { count: String(LISTED) })}</p>}
    </Page>
  );
}

function One({ id }: { id: string }) {
  const t = useT();
  const client = useQueryClient();
  const navigate = useNavigate();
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
      navigate('/account/received', { replace: true });
    },
  });
  if (item.isPending) return <Loading className="p-6" />;
  if (!item.data) {
    const missing = item.error instanceof ApiError && item.error.status === 404;
    return <div className="mx-auto max-w-5xl px-4 pt-3 md:px-8">{missing ? <p>{t('received.missing')}</p> : <Failure error={item.error} />}</div>;
  }
  const { title, source, created_at, body } = item.data;
  return (
    <Page title={title} hint={`${source} · ${stamp(created_at)}`}>
      <article className={`${card} wrap-anywhere`}>
        <Markdown text={body ?? ''} />
      </article>
      <button
        type="button"
        className={risky}
        disabled={remove.isPending}
        onClick={() => window.confirm(t('received.deleteConfirm', { title })) && remove.mutate()}
      >
        {t('received.delete')}
      </button>
      <Failure error={remove.error} />
    </Page>
  );
}
