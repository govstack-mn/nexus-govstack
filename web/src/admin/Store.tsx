import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Badge, Failure, Loading, Popup, Row, Section, Switch, rowsWide, useAct } from '../ui';

type StoreApp = {
  id: string;
  slug: string;
  name: string;
  description: string;
  type: string;
  surfaces: string[];
  tools: boolean;
  offered: boolean;
  shipped: boolean;
};

/**
 * Store is what this deployment's App Store offers: people and teams install
 * only from it. An app that ships with the deployment is always there.
 */
export function Store() {
  const t = useT();
  const list = useQuery({ queryKey: ['admin-apps'], queryFn: () => request<{ apps: StoreApp[] }>('GET', '/admin/apps') });
  const act = useAct(['admin-apps', 'apps']);
  const apps = list.data?.apps ?? [];
  const [open, setOpen] = useState<string | null>(null);
  const one = apps.find((a) => a.id === open);
  return (
    <Section title={t('admin.store')} hint={t('admin.storeHint')}>
      <Failure error={list.error ?? act.error} />
      {list.isLoading && <Loading />}
      {list.isSuccess && apps.length === 0 && <p className="text-ink-muted">{t('admin.storeEmpty')}</p>}
      <ul className={rowsWide}>
        {apps.map((a) => (
          <Row
            key={a.id}
            title={a.name}
            text={a.description || (a.tools ? t('admin.storeTools') : undefined)}
            onOpen={() => setOpen(a.id)}
            deed={
              a.shipped ? (
                <Badge>{t('admin.storeShipped')}</Badge>
              ) : (
                <Switch
                  label={`${t('admin.storeOffer')}: ${a.name}`}
                  checked={a.offered}
                  disabled={act.isPending}
                  onChange={(on) => act.mutate({ method: on ? 'PUT' : 'DELETE', path: `/admin/apps/${encodeURIComponent(a.id)}` })}
                />
              )
            }
          />
        ))}
      </ul>
      {one && (
        <Popup title={one.name} hint={one.id} onClose={() => setOpen(null)}>
          {one.description && <p className="wrap-anywhere">{one.description}</p>}
          <p className="flex flex-wrap gap-2">
            <Badge tone={one.offered ? 'good' : 'quiet'}>
              {t(one.shipped ? 'admin.storeShipped' : one.offered ? 'admin.storeOffered' : 'admin.storeNotOffered')}
            </Badge>
            {one.tools && <Badge>{t('admin.storeTools')}</Badge>}
          </p>
        </Popup>
      )}
    </Section>
  );
}
