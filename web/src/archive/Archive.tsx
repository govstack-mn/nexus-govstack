import { Link } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Conversation } from '../lib/types';
import { request } from '../lib/api';
import { useT } from '../lib/i18n';
import { conversationsKey } from '../chat/keys';
import { Failure, Few, Row, Section, pill } from '../ui';

const archivedKey = ['conversations', 'archived'] as const;

/** Archive lists the conversations put away from the sidebar, to open or bring back; not there while it is empty. */
export function Archive() {
  const t = useT();
  const client = useQueryClient();
  const { data, error } = useQuery({
    queryKey: archivedKey,
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations?archived=true'),
  });
  const restore = useMutation({
    mutationFn: (id: string) => request('PATCH', `/conversations/${id}`, { archived: false }),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: archivedKey });
      void client.invalidateQueries({ queryKey: conversationsKey });
    },
  });
  const list = data?.conversations ?? [];
  const failed = error ?? restore.error;
  if (list.length === 0 && !failed) return null;
  return (
    <Section id="archive" title={t('archive.title')} hint={t('archive.hint')}>
      <Failure error={failed} />
      <Few items={list}>
        {(c) => (
          <Row
            key={c.id}
            title={c.title || t('shell.new')}
            deed={
              <>
                <Link to={`/c/${c.id}`} className={pill} aria-label={`${t('apps.open')}: ${c.title || t('shell.new')}`}>
                  {t('apps.open')}
                </Link>
                <button type="button" className={pill} disabled={restore.isPending} onClick={() => restore.mutate(c.id)}>
                  {t('archive.restore')}
                </button>
              </>
            }
          />
        )}
      </Few>
    </Section>
  );
}
