import type { StoreApp } from '../lib/types';
import type { Key } from '../lib/i18n';
import type { IconName } from '../shell/icons';

/**
 * known are the building blocks of this repository in words that say what they
 * are for, each with a picture. The catalogue calls them by their GovStack
 * names, which stand beside: «Процесс» and, smaller, «Workflow».
 */
const known: Record<string, { title: Key; icon: IconName }> = {
  workflow: { title: 'block.workflow', icon: 'flow' },
  consent: { title: 'block.consent', icon: 'consent' },
  registries: { title: 'block.registries', icon: 'records' },
  payments: { title: 'block.payments', icon: 'money' },
  scheduler: { title: 'block.scheduler', icon: 'calendar' },
  wallet: { title: 'block.wallet', icon: 'wallet' },
  cms: { title: 'block.cms', icon: 'site' },
  gate: { title: 'block.gate', icon: 'door' },
  messaging: { title: 'block.messaging', icon: 'bell' },
  registration: { title: 'block.registration', icon: 'file' },
  identity: { title: 'block.identity', icon: 'users' },
  esignature: { title: 'block.esignature', icon: 'compose' },
};

/** titled is what an app is called here, its other name when it has one, and its picture. */
export function titled(app: Pick<StoreApp, 'slug' | 'name'> & Partial<Pick<StoreApp, 'manifest'>>, t: (key: Key) => string) {
  const k = app.manifest?.block && Object.hasOwn(known, app.slug) ? known[app.slug] : undefined;
  const title = k ? t(k.title) : app.name;
  return { title, also: title === app.name ? '' : app.name, icon: k?.icon };
}
