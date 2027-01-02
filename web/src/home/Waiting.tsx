import { useQuery } from '@tanstack/react-query';
import type { Me, Member } from '../lib/types';
import { request } from '../lib/api';
import { useT } from '../lib/i18n';
import { usePlatform } from '../lib/platform';
import { useStore } from '../apps/store';
import { settingsPath } from '../settings/path';
import { usePageAction } from './page';
import { useDeeds, useTodo } from './todo';

function useAll(me: Me) {
  const store = useStore(me, usePlatform().has('apps'));
  const members = useQuery({
    queryKey: ['members'],
    queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'),
    enabled: me.workspace_type === 'team',
  });
  return useTodo(me, store.entries, members.data?.members ?? []);
}

/** Everything is the Action beside the assistant: all that waits for the person, wherever it is, and what the assistant can be given. */
export function Everything({ me }: { me: Me }) {
  usePageAction({ todo: useAll(me), deeds: useDeeds(me) });
  return null;
}

/** AtHome is the Action of the home of the platform: what waits for the person in their systems and their team. The assistant's own is with the assistant. */
export function AtHome({ me }: { me: Me }) {
  const t = useT();
  const team = me.workspace_type === 'team';
  usePageAction({
    todo: useAll(me).filter((one) => one.href !== settingsPath('connectors')),
    deeds: [
      (!team || me.is_admin) && { href: '/blocks', icon: 'blocks', text: t('home.seeBlocks') },
      team && me.is_admin && { href: settingsPath('members'), icon: 'users', text: t('home.inviteOne') },
      { href: settingsPath('look'), icon: 'palette', text: t('action.look') },
    ],
  });
  return null;
}
