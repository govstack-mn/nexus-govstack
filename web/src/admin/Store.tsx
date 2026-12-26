import { useQuery } from '@tanstack/react-query';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Badge, Failure, Loading, Switch, cards, tile, useAct } from '../ui';
import { Head } from './parts';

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
  return (
    <>
      <Head title={t('admin.store')} hint={t('admin.storeHint')} />
      <Failure error={list.error ?? act.error} />
      {list.isLoading && <Loading />}
      {list.isSuccess && apps.length === 0 && <p className="text-ink-muted">{t('admin.storeEmpty')}</p>}
      <ul className={cards}>
        {apps.map((a) => (
          <li key={a.id} className={tile}>
            <div className="flex items-start justify-between gap-3">
              <h2 className="min-w-0 text-lg font-bold wrap-anywhere">{a.name}</h2>
              {!a.shipped && (
                <Switch
                  label={`${t('admin.storeOffer')}: ${a.name}`}
                  checked={a.offered}
                  disabled={act.isPending}
                  onChange={(on) => act.mutate({ method: on ? 'PUT' : 'DELETE', path: `/admin/apps/${encodeURIComponent(a.id)}` })}
                />
              )}
            </div>
            {a.description && <p className="flex-1 text-sm text-ink-muted">{a.description}</p>}
            <p className="flex flex-wrap gap-2">
              <Badge tone={a.offered ? 'good' : 'quiet'}>
                {t(a.shipped ? 'admin.storeShipped' : a.offered ? 'admin.storeOffered' : 'admin.storeNotOffered')}
              </Badge>
              {a.tools && <Badge>{t('admin.storeTools')}</Badge>}
            </p>
          </li>
        ))}
      </ul>
    </>
  );
}
