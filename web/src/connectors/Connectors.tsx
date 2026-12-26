import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { useAtomValue } from 'jotai';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Me } from '../lib/types';
import { request } from '../lib/api';
import { langAtom, useT } from '../lib/i18n';
import { settingsPath } from '../settings/path';
import { Badge, Failure, Loading, Page, Switch, Up, cards, pill, primary, risky, tile } from '../ui';
import { Logo } from './logos';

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
 * Connectors are the services the person lets their assistant use, a card
 * each: what it does, and one button to connect it with their own account.
 * Each is theirs alone, switched on or off, and disconnected at will.
 */
export function Connectors({ me }: { me: Me }) {
  const t = useT();
  const list = useList();
  return (
    <Page title={t('connectors.title')} hint={t('connectors.hint')}>
      {list.isLoading && <Loading />}
      <Failure error={list.error} />
      <ul className={cards}>
        {(list.data?.items ?? []).map((c) => (
          <Card key={c.id} c={c} administers={me.administers} />
        ))}
      </ul>
    </Page>
  );
}

function Card({ c, administers }: { c: Connector; administers: boolean }) {
  const t = useT();
  const client = useQueryClient();
  const onSuccess = () => void client.invalidateQueries({ queryKey: key });
  const path = `/me/connectors/${encodeURIComponent(c.id)}`;
  const connect = useMutation({
    mutationFn: () => request<{ authorization_url?: string }>('POST', `${path}/connect`, { redirect: callback() }),
    onSuccess: (res) => (res.authorization_url ? window.location.assign(res.authorization_url) : onSuccess()),
  });
  const toggle = useMutation({ mutationFn: (enabled: boolean) => request('PATCH', path, { enabled }), onSuccess });
  const remove = useMutation({ mutationFn: () => request('DELETE', path), onSuccess });
  const busy = connect.isPending || toggle.isPending || remove.isPending;
  const again = lapsed(c);
  return (
    <li className={tile}>
      <div className="flex items-start justify-between gap-2">
        <Logo id={c.id} />
        {again ? (
          <Badge tone="warn">{t('connectors.needsSignIn')}</Badge>
        ) : c.installed ? (
          <Badge tone={c.enabled ? 'good' : 'quiet'}>{t(c.enabled ? 'connectors.connected' : 'connectors.off')}</Badge>
        ) : (
          !c.ready && <Badge>{t('connectors.notReady')}</Badge>
        )}
      </div>
      <div className="flex-1">
        <h2 className="text-lg font-bold wrap-anywhere">{c.name}</h2>
        <p className="text-sm text-ink-muted">{c.description || t('connectors.custom')}</p>
      </div>
      <Failure error={connect.error ?? toggle.error ?? remove.error} />
      <div className="flex min-h-9 flex-wrap items-center gap-3">
        {c.installed && !again && (
          <Switch label={`${t('connectors.on')}: ${c.name}`} checked={c.enabled} disabled={busy} onChange={(on) => toggle.mutate(on)} />
        )}
        {(!c.installed || again) &&
          (c.ready ? (
            <button
              type="button"
              className={primary}
              disabled={busy}
              aria-label={`${t(again ? 'connectors.reconnect' : 'connectors.connect')}: ${c.name}`}
              onClick={() => connect.mutate()}
            >
              {t(again ? 'connectors.reconnect' : 'connectors.connect')}
            </button>
          ) : administers ? (
            <Link to="/admin?part=keys" className={pill}>
              {t('connectors.setUp')}
            </Link>
          ) : (
            <p className="text-sm text-ink-muted">{t('connectors.askAdmin')}</p>
          ))}
        {c.installed && (
          <button
            type="button"
            className={`${risky} ml-auto`}
            disabled={busy}
            aria-label={`${t('connectors.remove')}: ${c.name}`}
            onClick={() => window.confirm(t('connectors.removeConfirm', { name: c.name })) && remove.mutate()}
          >
            {t('connectors.remove')}
          </button>
        )}
      </div>
    </li>
  );
}

/** Callback finishes a connector's sign-in with the answer in the address, then goes back to the cards; so does a person who changed their mind there. */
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
          <Up to={settingsPath('connectors')}>{t('connectors.title')}</Up>
        </>
      ) : (
        <Loading className="" />
      )}
    </div>
  );
}
