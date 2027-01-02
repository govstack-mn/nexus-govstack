import { useEffect } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useParams } from 'react-router';
import type { Me } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { Security } from '../security/Security';
import { Board, Face, Failure, Row, Section, Switch, columns, rows } from '../ui';
import { roleKey } from './Members';

/** Profile is the person: who they are here, how they sign in and what comes to them by e-mail. */
export function Profile({ me }: { me: Me }) {
  const t = useT();
  const { part } = useParams();
  useEffect(() => {
    if (part) document.getElementById(part)?.scrollIntoView?.();
  }, [part]);
  const facts = [
    [t('prompts.name'), me.name],
    [t('members.email'), me.email],
    ...(me.workspace_type === 'team'
      ? [
          [t('settings.workspace'), me.workspace_name],
          [t('members.role'), t(roleKey[me.is_root ? 'owner' : me.is_admin ? 'admin' : 'member'])],
        ]
      : []),
  ].filter(([, value]) => value);
  return (
    <Board title={t('shell.profile')} lead={<Face name={me.name || me.email} />} tabs={[]}>
      <div className={columns}>
        <div>
          <Section title={t('profile.about')}>
            <dl className="divide-y divide-line">
              {facts.map(([name, value]) => (
                <div key={name} className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-3">
                  <dt className="text-ink-muted">{name}</dt>
                  <dd className="font-semibold wrap-anywhere">{value}</dd>
                </div>
              ))}
            </dl>
          </Section>
          <Notifications />
        </div>
        <div>
          <Security />
        </div>
      </div>
    </Board>
  );
}

type Kind = { kind: string; app: string; title: string; send_email: boolean; muted: boolean };

/** Notifications is which kinds of message also come by e-mail; not there while none do. */
function Notifications() {
  const t = useT();
  const client = useQueryClient();
  const key = ['email-kinds'];
  const list = useQuery({ queryKey: key, queryFn: () => request<{ kinds: Kind[] }>('GET', '/me/notifications/email-kinds') });
  const mute = useMutation({
    mutationFn: (k: Kind) => request(k.muted ? 'DELETE' : 'PUT', `/me/notifications/email-mutes/${encodeURIComponent(k.kind)}`),
    onSuccess: () => void client.invalidateQueries({ queryKey: key }),
  });
  const kinds = (list.data?.kinds ?? []).filter((k) => k.send_email);
  if (kinds.length === 0 && !list.error) return null;
  return (
    <Section id="notifications" title={t('settings.notifications')} hint={t('settings.notificationsHint')}>
      <Failure error={list.error ?? mute.error} />
      <ul className={rows}>
        {kinds.map((k) => (
          <Row
            key={k.kind}
            title={k.title || k.kind}
            text={k.app}
            deed={<Switch label={k.title || k.kind} checked={!k.muted} disabled={mute.isPending} onChange={() => mute.mutate(k)} />}
          />
        ))}
      </ul>
    </Section>
  );
}
