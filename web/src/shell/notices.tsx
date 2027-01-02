import { useQuery, useQueryClient } from '@tanstack/react-query';
import { request } from '../lib/api';
import { useT } from '../lib/i18n';
import { useAttention } from '../connectors/Connectors';
import { settingsPath } from '../settings/path';
import type { HeaderItem, HeaderNotice } from '../parts/header/shared';
import { Icon } from './icons';

type Notice = { id: string; title: string; link: string; read_at: string | null };

const key = ['notices'];
const MOST = 6;

/** useNotices is what the bell has: what the platform's systems told the person and they have not read, and the connections that wait for them. */
export function useNotices(to: (label: string, href: string) => HeaderItem): HeaderNotice {
  const t = useT();
  const client = useQueryClient();
  const attention = useAttention();
  const counted = useQuery({
    queryKey: [...key, 'count'],
    queryFn: () => request<{ unread: number }>('GET', '/me/notifications/unread-count'),
    refetchInterval: 60_000,
  });
  const unread = counted.data?.unread ?? 0;
  const list = useQuery({ queryKey: [...key, unread], queryFn: () => request<{ items: Notice[] }>('GET', '/me/notifications?limit=50'), enabled: unread > 0 });
  const read = (path: string) =>
    void request('POST', `/me/notifications/${path}`)
      .catch(() => undefined)
      .then(() => client.invalidateQueries({ queryKey: key }));
  const news = unread > 0 ? (list.data?.items ?? []).filter((n) => !n.read_at).slice(0, MOST) : [];
  return {
    count: attention + unread,
    label: t('shell.waiting'),
    emptyText: t('shell.nothing'),
    items: [
      ...(attention > 0 ? [{ ...to(t('home.attention', { n: String(attention) }), settingsPath('connectors')), icon: <Icon name="plug" /> }] : []),
      ...news.map((n): HeaderItem => {
        const way: HeaderItem = n.link ? to(n.title, n.link) : { label: n.title };
        return { ...way, icon: <Icon name="bell" />, onClick: (e) => (read(`${n.id}/read`), way.onClick?.(e)) };
      }),
      ...(unread > 1 ? [{ label: t('shell.readAll'), icon: <Icon name="check" />, onClick: () => read('read-all') }] : []),
    ],
  };
}
