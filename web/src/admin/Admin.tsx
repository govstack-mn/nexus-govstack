import { Link, useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { useT } from '../lib/i18n';
import { ApiError, request } from '../lib/api';
import { Note, Tabs, primary } from '../ui';
import { usePageAction } from '../home/page';
import { Credentials, Settings } from './Settings';
import { People } from './People';
import { Store } from './Store';
import { Workspaces } from './Workspaces';

const tabs = [
  ['people', 'admin.users'],
  ['workspaces', 'admin.workspaces'],
  ['store', 'admin.store'],
  ['settings', 'admin.settings'],
  ['keys', 'admin.credentials'],
] as const;

/**
 * Admin is the platform's tab of the settings, a deployment administrator's:
 * its parts beside each other, the open one in the address (?part=), so a
 * reload or a shared link lands on it. Nothing leads deeper: a row opens over
 * the page. ?part=admins and
 * ?part=developers, pages of their own once, are the people with that right.
 */
export function Admin() {
  const t = useT();
  const [params] = useSearchParams();
  const asked = params.get('part');
  const part = tabs.find(([id]) => id === asked)?.[0] ?? 'people';
  // The administration's own gate: a password alone, or a sign-in a working
  // day old, is turned away before any part loads.
  const gate = useQuery({ queryKey: ['admins'], queryFn: () => request('GET', '/admin/admins'), retry: false });
  const code = gate.error instanceof ApiError ? gate.error.code : '';
  const shut = code === 'second_factor_required' || code === 'fresh_sign_in_required';
  usePageAction({ todo: [code === 'second_factor_required' && { href: '/settings/security', icon: 'shield', text: t('admin.secondFactorAction') }] });
  return (
    <>
      {!shut && <Tabs label={t('settings.platform')} tabs={tabs.map(([id, label]) => ({ to: `/admin?part=${id}`, label: t(label), current: id === part }))} />}
      {code === 'second_factor_required' ? (
        <Note role="alert">
          <p>{t('admin.secondFactor')}</p>
          <Link to="/settings/security" className={`${primary} inline-block`}>
            {t('admin.secondFactorAction')}
          </Link>
        </Note>
      ) : code === 'fresh_sign_in_required' ? (
        <Note role="alert">{t('admin.signInAgain')}</Note>
      ) : part === 'people' ? (
        <People key={asked} first={asked} />
      ) : part === 'workspaces' ? (
        <Workspaces />
      ) : part === 'store' ? (
        <Store />
      ) : part === 'settings' ? (
        <Settings />
      ) : (
        <Credentials />
      )}
    </>
  );
}
