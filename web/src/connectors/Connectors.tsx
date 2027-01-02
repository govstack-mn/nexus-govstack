import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { useAtomValue } from 'jotai';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Me } from '../lib/types';
import { request } from '../lib/api';
import { langAtom, useT } from '../lib/i18n';
import { settingsPath } from '../settings/path';
import { Icon } from '../shell/icons';
import { Failure, Loading, Popup, Row, Section, Sure, Switch, primary, rows } from '../ui';
import { Logo } from './logos';
import { usePageAction } from '../home/page';

export type Connector = {
  id: string;
  kind: 'catalog' | 'mine';
  auth?: 'oauth' | 'none' | 'token';
  name: string;
  description: string;
  installed: boolean;
  connected: boolean;
  enabled: boolean;
  /** Whether it can be connected here: an administrator sets the service's keys first. */
  ready: boolean;
};

const key = ['connectors'];

/** callback is the page a connector's sign-in returns to; the server accepts only this one. */
const callback = () => `${window.location.origin}/connectors/callback`;

const useList = () => {
  const lang = useAtomValue(langAtom);
  return useQuery({ queryKey: [...key, lang], queryFn: () => request<{ items: Connector[] }>('GET', `/me/connectors?lang=${lang}`) });
};

/** lapsed is a connector of the person's that has to be signed in to again before it works. */
const lapsed = (c: Connector) => c.installed && c.auth === 'oauth' && !c.connected;

/** useAttention is how many of the person's connectors need them to sign in again. */
export function useAttention(): number {
  const list = useList();
  return (list.data?.items ?? []).filter(lapsed).length;
}

/**
 * Connectors are the services the person lets their assistant use, a row each:
 * one button to connect it with their own account, then a switch. What it does
 * and the way to disconnect it are in its popup.
 */
export function Connectors({ me }: { me: Me }) {
  const t = useT();
  const list = useList();
  // One way to the keys for all of them; they are on one page.
  const unset = me.administers && list.data?.items.some((c) => !c.ready && !c.installed);
  const items = list.data?.items ?? [];
  // Action offers the first few of those that are not connected yet; the list has them all.
  const offered = items.filter((c) => c.ready && !c.installed).slice(0, 3);
  usePageAction({ deeds: [unset && { href: '/admin?part=keys', icon: 'key', text: t('connectors.setUp') }] });
  return (
    <Section
      id="connectors"
      title={t('connectors.title')}
      hint={t('connectors.hint')}
      action={
        unset && (
          <Link to="/admin?part=keys" className={primary}>
            {t('connectors.setUp')}
          </Link>
        )
      }
    >
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <ul className={rows}>
        {items.map((c) => (
          <One key={c.id} c={c} offered={offered.includes(c)} />
        ))}
      </ul>
    </Section>
  );
}

function One({ c, offered }: { c: Connector; offered: boolean }) {
  const t = useT();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const onSuccess = () => void client.invalidateQueries({ queryKey: key });
  const path = `/me/connectors/${encodeURIComponent(c.id)}`;
  const connect = useMutation({
    mutationFn: () => request<{ authorization_url?: string }>('POST', `${path}/connect`, { redirect: callback() }),
    onSuccess: (res) => (res.authorization_url ? window.location.assign(res.authorization_url) : onSuccess()),
  });
  const toggle = useMutation({ mutationFn: (enabled: boolean) => request('PATCH', path, { enabled }), onSuccess });
  const remove = useMutation({
    mutationFn: () => request('DELETE', path),
    onSuccess: () => {
      onSuccess();
      setOpen(false);
    },
  });
  const busy = connect.isPending || toggle.isPending || remove.isPending;
  const again = lapsed(c);
  const word = t(again ? 'connectors.reconnect' : 'connectors.connect');
  const about = c.description || t('connectors.custom');
  const failed = connect.error ?? toggle.error ?? remove.error;
  const go = () => !busy && connect.mutate();
  usePageAction({
    todo: [again && { icon: 'plug', text: t('action.again', { name: c.name }), onPress: go }],
    deeds: [offered && { icon: 'plug', text: t('action.connect', { name: c.name }), onPress: go }],
  });
  return (
    <>
      <Row
        lead={<Logo id={c.id} />}
        title={c.name}
        text={again ? <span className="font-medium text-danger">{t('connectors.needsSignIn')}</span> : about}
        tone={again ? 'bad' : undefined}
        onOpen={() => setOpen(true)}
        deed={
          c.installed && !again ? (
            <Switch label={`${t('connectors.on')}: ${c.name}`} checked={c.enabled} disabled={busy} onChange={(on) => toggle.mutate(on)} />
          ) : c.ready ? (
            <button type="button" className={primary} disabled={busy} aria-label={`${word}: ${c.name}`} onClick={() => connect.mutate()}>
              {word}
            </button>
          ) : (
            <span className="flex items-center gap-1.5 text-sm font-semibold text-ink-muted">
              <Icon name="lock" className="size-4" />
              {t('connectors.notReady')}
            </span>
          )
        }
      />
      {failed && !open && (
        <li data-tone="bad">
          <Failure error={failed} />
        </li>
      )}
      {open && (
        <Popup title={c.name} hint={about} onClose={() => setOpen(false)}>
          <p>
            {t(
              again
                ? 'connectors.needsSignIn'
                : c.installed
                  ? c.enabled
                    ? 'connectors.connected'
                    : 'connectors.off'
                  : c.ready
                    ? 'connectors.hint'
                    : 'connectors.askAdmin',
            )}
          </p>
          <Failure error={failed} />
          {c.installed && (
            <Sure label={t('connectors.remove')} question={t('connectors.removeConfirm', { name: c.name })} disabled={busy} onYes={() => remove.mutate()} />
          )}
        </Popup>
      )}
    </>
  );
}

/** Callback finishes a connector's sign-in with the answer in the address, then goes back to the list; so does a person who changed their mind there. */
export function ConnectorCallback() {
  const t = useT();
  const navigate = useNavigate();
  const client = useQueryClient();
  const [error, setError] = useState<unknown>(null);
  const sent = useRef(false);
  useEffect(() => {
    if (sent.current) return;
    sent.current = true;
    const back = () => {
      void client.invalidateQueries({ queryKey: key });
      navigate(settingsPath('connectors'), { replace: true });
    };
    const q = new URLSearchParams(window.location.search);
    const code = q.get('code');
    if (!code) return back();
    request('POST', '/me/connectors/callback', { state: q.get('state') ?? '', code })
      .then(back)
      .catch(setError);
  }, [client, navigate]);
  return (
    <div className="mx-auto max-w-5xl space-y-3 p-4 md:p-8">
      {error ? (
        <>
          <Failure error={error} className="" />
          <Link to={settingsPath('connectors')} className="text-link underline">
            {t('connectors.title')}
          </Link>
        </>
      ) : (
        <Loading className="" />
      )}
    </div>
  );
}
