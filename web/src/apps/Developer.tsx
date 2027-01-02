import { useState } from 'react';
import { useMutation, useQuery, useQueryClient, type UseMutationResult } from '@tanstack/react-query';
import { useAtomValue } from 'jotai';
import type { Me, Scope } from '../lib/types';
import { langAtom, useT } from '../lib/i18n';
import { ApiError, request } from '../lib/api';
import { ForEverybody } from './Apps';
import { Empty, Failure, Labelled, Loading, Popup, Row, Section, Sure, field, pill, primary, rowsWide } from '../ui';
import { usePageAction } from '../home/page';

type Client = {
  client_id: string;
  client_name: string;
  client_uri?: string;
  client_type: string;
  redirect_uris: string[];
  scopes: string[];
  client_secret?: string;
};
type Vocabulary = { scopes: Scope[] };
type Endpoints = Record<string, string>;

/**
 * Developer is where anybody registers an app in the workspace they are in
 * (their own one always; a team's with its permission): a sign-in client
 * the platform knows by id, its redirect addresses and the scopes it may ask
 * for. The platform keeps the registration and the consent, never the code.
 */
export function Developer({ me }: { me: Me }) {
  const t = useT();
  const client = useQueryClient();
  const list = useQuery({
    queryKey: ['clients'],
    queryFn: () => request<Client[]>('GET', '/oauth-clients/'),
    retry: false,
  });
  const endpoints = useQuery({
    queryKey: ['endpoints'],
    queryFn: () => request<Endpoints>('GET', '/oauth-clients/endpoints'),
    retry: false,
  });
  const [secret, setSecret] = useState<{ id: string; secret: string } | null>(null);
  const done = (c?: Client) => {
    if (c?.client_secret) setSecret({ id: c.client_id, secret: c.client_secret });
    void client.invalidateQueries({ queryKey: ['clients'] });
  };
  const act = useMutation({
    mutationFn: ({ method, path, body }: { method: string; path: string; body?: unknown }) => request<Client | undefined>(method, path, body),
    onSuccess: done,
  });

  // What is open over the list: a new app, the addresses, or the id of an app.
  const [open, setOpen] = useState<string | null>(null);
  const close = () => setOpen(null);
  const one = list.data?.find((c) => c.client_id === open);
  const forbidden = list.error instanceof ApiError && list.error.status === 403;
  usePageAction({
    deeds: forbidden
      ? []
      : [
          { icon: 'plus', text: t('dev.new'), onPress: () => setOpen('new') },
          !!endpoints.data && { icon: 'site', text: t('dev.endpoints'), onPress: () => setOpen('addresses') },
        ],
  });
  return (
    <Section
      title={t('dev.title')}
      hint={t('dev.hint')}
      action={
        !forbidden && (
          <div className="flex flex-wrap gap-2">
            {endpoints.data && (
              <button type="button" className={pill} onClick={() => setOpen('addresses')}>
                {t('dev.endpoints')}
              </button>
            )}
            <button type="button" className={primary} onClick={() => setOpen('new')}>
              {t('dev.new')}
            </button>
          </div>
        )
      }
    >
      {secret && (
        <div role="status" className="my-2 rounded-2xl border border-primary bg-accent p-4 text-sm">
          <p className="font-semibold">{t('dev.secretOnce')}</p>
          <p className="mt-2 font-mono break-all">client_id: {secret.id}</p>
          <p className="font-mono break-all">client_secret: {secret.secret}</p>
          <button type="button" className={`${pill} mt-2`} onClick={() => setSecret(null)}>
            {t('dev.saved')}
          </button>
        </div>
      )}
      {forbidden ? <p>{t('dev.forbidden')}</p> : <Failure error={list.error} />}
      {list.isLoading && <Loading />}
      {list.isSuccess && list.data.length === 0 && <Empty>{t('dev.empty')}</Empty>}
      <ul className={rowsWide}>
        {list.data?.map((c) => (
          <Row key={c.client_id} title={c.client_name} text={c.client_id} onOpen={() => setOpen(c.client_id)} />
        ))}
      </ul>
      {one && (
        <Popup title={one.client_name} hint={t(one.client_type === 'confidential' ? 'dev.server' : 'dev.browser')} onClose={close}>
          <dl className="space-y-2 text-sm">
            {[
              ['client_id', one.client_id],
              [t('dev.redirects.short'), one.redirect_uris.join(' · ')],
              [t('dev.scopes'), one.scopes.join(', ')],
            ].map(([k, v]) => (
              <div key={k}>
                <dt className="text-ink-muted">{k}</dt>
                <dd className="font-mono break-all select-all">{v}</dd>
              </div>
            ))}
          </dl>
          <Failure error={act.error} />
          <div className="flex flex-wrap gap-2">
            {me.workspace_type === 'team' && me.is_admin && <ForEverybody client={one.client_id} scopes={one.scopes} />}
            {one.client_type === 'confidential' && (
              <Sure
                label={t('dev.rotate')}
                question={t('dev.rotateConfirm')}
                look={pill}
                disabled={act.isPending}
                onYes={() => act.mutate({ method: 'POST', path: `/oauth-clients/${encodeURIComponent(one.client_id)}/rotate-secret` }, { onSuccess: close })}
              />
            )}
            <Sure
              label={t('dev.delete')}
              question={t('dev.deleteConfirm', { name: one.client_name })}
              disabled={act.isPending}
              onYes={() => act.mutate({ method: 'DELETE', path: `/oauth-clients/${encodeURIComponent(one.client_id)}` }, { onSuccess: close })}
            />
          </div>
        </Popup>
      )}
      {open === 'new' && <New act={act} onClose={close} />}
      {open === 'addresses' && (
        <Popup title={t('dev.endpoints')} wide onClose={close}>
          <dl className="space-y-2 text-sm">
            {[...Object.entries(endpoints.data ?? {}), [t('dev.sdk'), `${window.location.origin}/app-sdk.js`]].map(([k, v]) => (
              <div key={k}>
                <dt className="text-ink-muted">{k}</dt>
                <dd className="font-mono break-all select-all">{v}</dd>
              </div>
            ))}
          </dl>
        </Popup>
      )}
    </Section>
  );
}

type Send = UseMutationResult<Client | undefined, Error, { method: string; path: string; body?: unknown }>;

/** New registers an app. */
function New({ act, onClose }: { act: Send; onClose: () => void }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const vocabulary = useQuery({
    queryKey: ['scopes'],
    queryFn: () => request<Vocabulary>('GET', '/oauth-clients/scopes'),
    retry: false,
  });
  const [name, setName] = useState('');
  const [home, setHome] = useState('');
  const [redirects, setRedirects] = useState('');
  const [kind, setKind] = useState<'confidential' | 'public'>('confidential');
  const [scopes, setScopes] = useState<string[]>(['openid', 'profile', 'email']);
  const create = (e: React.FormEvent) => {
    e.preventDefault();
    act.mutate(
      {
        method: 'POST',
        path: '/oauth-clients/',
        body: {
          client_name: name.trim(),
          client_uri: home.trim(),
          client_type: kind,
          redirect_uris: redirects
            .split('\n')
            .map((s) => s.trim())
            .filter(Boolean),
          grant_types: ['authorization_code', 'refresh_token'],
          scopes,
        },
      },
      { onSuccess: onClose },
    );
  };

  return (
    <Popup title={t('dev.new')} wide onClose={onClose}>
      <form onSubmit={create} className="space-y-4">
        <Labelled text={t('dev.name')}>
          <input required maxLength={200} value={name} onChange={(e) => setName(e.target.value)} className={field} />
        </Labelled>
        <Labelled text={t('dev.home')}>
          <input type="url" value={home} onChange={(e) => setHome(e.target.value)} placeholder="https://example.mn" className={field} />
        </Labelled>
        <Labelled text={t('dev.redirects')} hint={t('dev.redirectsHint')}>
          <textarea
            required
            rows={2}
            value={redirects}
            onChange={(e) => setRedirects(e.target.value)}
            placeholder="https://example.mn/callback"
            className={field}
          />
        </Labelled>
        <fieldset className="text-sm">
          <legend className="font-semibold">{t('dev.kind')}</legend>
          <div className="mt-1 grid gap-2 sm:grid-cols-2">
            <label className="ui-choice">
              <input type="radio" name="kind" checked={kind === 'confidential'} onChange={() => setKind('confidential')} /> {t('dev.server')}
            </label>
            <label className="ui-choice">
              <input type="radio" name="kind" checked={kind === 'public'} onChange={() => setKind('public')} /> {t('dev.browser')}
            </label>
          </div>
        </fieldset>
        <fieldset className="text-sm">
          <legend className="font-semibold">{t('dev.scopes')}</legend>
          <div className="mt-1 grid gap-2 sm:grid-cols-2">
            {vocabulary.data?.scopes.map((s) => (
              <label key={s.name} className="ui-choice font-normal!">
                <input
                  type="checkbox"
                  checked={scopes.includes(s.name)}
                  onChange={(e) => setScopes((all) => (e.target.checked ? [...all, s.name] : all.filter((x) => x !== s.name)))}
                />
                <span>
                  <span className="font-mono">{s.name}</span> — {lang === 'mn' ? s.description_mn || s.description : s.description}
                </span>
              </label>
            ))}
          </div>
        </fieldset>
        <Failure error={act.error} />
        <button type="submit" disabled={act.isPending} className={primary}>
          {t('dev.register')}
        </button>
      </form>
    </Popup>
  );
}
