import type { Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import type { Entry } from '../apps/store';
import { useAttention } from '../connectors/Connectors';
import { settingsPath } from '../settings/path';
import type { Deed } from './page';

export type { Deed };

/** useTodo is what waits for the person, each with the way to it. */
export function useTodo(me: Me, entries: Entry[], people: Member[]): Deed[] {
  const t = useT();
  const attention = useAttention();
  const team = me.workspace_type === 'team';
  const addable = entries.filter((a) => a.manifest?.block && !a.installed).length;
  return [
    ...(attention > 0 ? [{ href: settingsPath('connectors'), icon: 'plug' as const, text: t('home.attention', { n: String(attention) }) }] : []),
    ...(addable > 0 && (!team || me.is_admin)
      ? [{ href: '/blocks', icon: 'blocks' as const, text: `${t('shell.blocks')}: ${t('home.canAdd', { n: String(addable) }).toLowerCase()}` }]
      : []),
    ...(team && me.is_admin && people.length === 1 ? [{ href: settingsPath('members'), icon: 'users' as const, text: t('home.invite') }] : []),
  ];
}

/** useDeeds is what the person can do beside the assistant: give it services, instructions and what they ask often. */
export function useDeeds(_: Me): Deed[] {
  const t = useT();
  return [
    { href: settingsPath('connectors'), icon: 'plug', text: t('home.connect') },
    { href: settingsPath('instructions'), icon: 'note', text: t('action.instruct') },
    { href: settingsPath('prompts'), icon: 'chat', text: t('prompts.add') },
  ];
}
