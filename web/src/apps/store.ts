import { useQuery } from '@tanstack/react-query';
import type { Me, StoreApp } from '../lib/types';
import { request } from '../lib/api';

export type Entry = StoreApp & { store: 'me' | 'workspace' };

/** useStore is every app the person can open or add here: their own, and in a team the team's. */
export function useStore(me: Pick<Me, 'workspace_type'>, enabled = true) {
  const team = me.workspace_type === 'team';
  const mine = useQuery({ queryKey: ['apps', 'me'], queryFn: () => request<StoreApp[]>('GET', '/me/apps'), enabled });
  const theirs = useQuery({ queryKey: ['apps', 'workspace'], queryFn: () => request<StoreApp[]>('GET', '/catalog/apps'), enabled: enabled && team });
  const list = (data: StoreApp[] | undefined, store: Entry['store']): Entry[] => (Array.isArray(data) ? data : []).map((a) => ({ ...a, store }));
  return {
    entries: [...list(mine.data, 'me'), ...list(theirs.data, 'workspace')],
    loading: mine.isLoading || (team && theirs.isLoading),
    error: mine.error ?? theirs.error,
  };
}

export const has = (a: StoreApp) => a.installed && a.enabled;
export const opens = (a: StoreApp) => has(a) && !!a.manifest?.external?.launch_url;
