import type { ReactNode } from 'react';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { Board } from '../ui';

/** useWorkshop are the lists of somebody who builds: of anybody where the platform is for that, and of a Developer. */
export function useWorkshop(me: Me) {
  const t = useT();
  const platform = usePlatform();
  return [
    ...(platform.has('developer')
      ? [
          { to: '/keys', label: t('sandbox.title') },
          { to: '/developer', label: t('dev.apps') },
        ]
      : []),
    ...(me.develops
      ? [
          { to: '/develop', label: t('develop.tasks') },
          { to: '/develop/report', label: t('develop.report') },
        ]
      : []),
  ];
}

/** Workshop is the one screen of development: trial keys, registered apps, tasks and their report. */
export function Workshop({ me, at, children }: { me: Me; at: string; children: ReactNode }) {
  const t = useT();
  return (
    <Board title={t('develop.title')} tabs={useWorkshop(me).map((tab) => ({ ...tab, current: tab.to === at }))}>
      {children}
    </Board>
  );
}
