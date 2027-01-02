import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { startRegistration } from '@simplewebauthn/browser';
import type { PublicKeyCredentialCreationOptionsJSON } from '@simplewebauthn/browser';
import { ApiError, request } from '../lib/api';
import { useT } from '../lib/i18n';
import { stamp } from '../lib/date';
import { usePageAction } from '../home/page';
import { Failure, Note, Popup, Row, Section, Sign, Sure, pill, primary, risky, rows } from '../ui';

type Passkey = {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
};
type TwoFactor = { enabled: boolean; recovery_codes_remaining: number };

/** off is a refusal that means this deployment has the method switched off. */
const off = (err: unknown) => err instanceof ApiError && (err.status === 404 || err.code === 'sign_in_method_disabled');

/**
 * Security is how a person proves more than a password: their passkeys and
 * their authenticator app. The deployment's administration asks for one of
 * them, so an administrator is sent here to add one.
 */
export function Security() {
  const t = useT();
  return (
    <Section id="security" title={t('security.title')} hint={t('security.hint')}>
      <ul className={rows}>
        <Passkeys />
        <Authenticator />
      </ul>
    </Section>
  );
}

function Passkeys() {
  const t = useT();
  const client = useQueryClient();
  const [opened, setOpened] = useState<string | null>(null);
  const list = useQuery({
    queryKey: ['passkeys'],
    queryFn: () => request<{ passkeys: Passkey[] }>('GET', '/me/authentication/passkeys'),
  });
  const add = useMutation({
    mutationFn: async () => {
      const begun = await request<{
        ceremony: string;
        options: { publicKey: PublicKeyCredentialCreationOptionsJSON };
      }>('POST', '/me/authentication/passkeys/begin');
      const credential = await startRegistration({
        optionsJSON: begun.options.publicKey,
      });
      await request('POST', '/me/authentication/passkeys', {
        ceremony: begun.ceremony,
        name: navigator.platform || 'Passkey',
        credential,
      });
    },
    onSuccess: () => void client.invalidateQueries({ queryKey: ['passkeys'] }),
  });
  const remove = useMutation({
    mutationFn: (id: string) => request('DELETE', `/me/authentication/passkeys/${encodeURIComponent(id)}`),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['passkeys'] }),
  });
  const passkeys = list.data?.passkeys ?? [];
  const open = passkeys.find((p) => p.id === opened);
  const day = (iso: string) => stamp(iso).slice(0, 10);
  usePageAction({ deeds: [{ icon: 'key', text: t('security.passkeyAdd'), onPress: () => !add.isPending && add.mutate() }] });
  return (
    <>
      <Row
        title={t('security.passkeys')}
        text={t('security.passkeysHint')}
        deed={
          !off(add.error) && (
            <button type="button" className={pill} aria-label={t('security.passkeyAdd')} disabled={add.isPending} onClick={() => add.mutate()}>
              {t('security.add')}
            </button>
          )
        }
      />
      {off(add.error) ? (
        <li className="text-sm text-ink-muted">{t('security.off')}</li>
      ) : (
        (add.error ?? list.error) && (
          <li data-tone="bad">
            <Failure error={add.error ?? list.error} />
          </li>
        )
      )}
      {passkeys.map((p) => (
        <Row key={p.id} lead={<Sign name="key" />} title={p.name} text={day(p.created_at)} onOpen={() => setOpened(p.id)} />
      ))}
      {open && (
        <Popup
          title={open.name}
          hint={[
            t('security.addedOn', { date: day(open.created_at) }),
            open.last_used_at ? t('security.usedOn', { date: day(open.last_used_at) }) : t('security.neverUsed'),
          ].join(' · ')}
          onClose={() => setOpened(null)}
        >
          <Failure error={remove.error} />
          <Sure
            label={t('security.remove')}
            question={t('security.passkeyRemoveConfirm', { name: open.name })}
            disabled={remove.isPending}
            onYes={() => remove.mutate(open.id)}
          />
        </Popup>
      )}
    </>
  );
}

function Authenticator() {
  const t = useT();
  const client = useQueryClient();
  const [code, setCode] = useState('');
  const [codes, setCodes] = useState<string[] | null>(null);
  const [open, setOpen] = useState(false);
  const status = useQuery({
    queryKey: ['totp'],
    queryFn: () => request<TwoFactor>('GET', '/me/authentication/totp'),
  });
  const setup = useMutation({
    mutationFn: () => request<{ secret: string; otpauth_uri: string }>('POST', '/me/authentication/totp/setup'),
  });
  const done = () => {
    setCode('');
    void client.invalidateQueries({ queryKey: ['totp'] });
  };
  const confirm = useMutation({
    mutationFn: () => request<{ recovery_codes: string[] }>('POST', '/me/authentication/totp/confirm', { code: code.trim() }),
    onSuccess: (res) => {
      setCodes(res.recovery_codes);
      setup.reset();
      done();
    },
  });
  const disable = useMutation({
    mutationFn: () => request('POST', '/me/authentication/totp/disable', { code: code.trim() }),
    onSuccess: () => {
      done();
      setOpen(false);
    },
  });
  const enabled = status.data?.enabled ?? false;
  const failed = setup.error ?? confirm.error ?? disable.error;
  const input = (
    <input
      inputMode="numeric"
      autoComplete="one-time-code"
      aria-label={t('security.code')}
      placeholder={t('security.code')}
      value={code}
      onChange={(e) => setCode(e.target.value)}
      className="w-40 rounded-xl border border-line-strong bg-card px-3 py-2"
    />
  );
  const show = () => {
    setOpen(true);
    if (!enabled) setup.mutate();
  };
  const close = () => {
    setOpen(false);
    setCode('');
    setCodes(null);
    setup.reset();
    confirm.reset();
    disable.reset();
  };
  usePageAction({
    todo: [status.data?.enabled === false && { icon: 'shield', text: `${t('security.totp')}: ${t('security.totpSetup').toLowerCase()}`, onPress: show }],
  });
  return (
    <>
      <Row
        title={t('security.totp')}
        text={enabled ? t('security.totpOn', { count: String(status.data?.recovery_codes_remaining) }) : t('security.totpHint')}
        deed={
          status.isSuccess && (
            <button type="button" className={enabled ? risky : pill} onClick={show}>
              {t(enabled ? 'security.totpDisable' : 'security.totpSetup')}
            </button>
          )
        }
      />
      {status.error && (
        <li data-tone="bad">
          <Failure error={status.error} />
        </li>
      )}
      {open && (
        <Popup title={t('security.totp')} hint={t('security.totpHint')} onClose={close}>
          {off(setup.error) ? <p>{t('security.off')}</p> : <Failure error={failed} />}
          {codes ? (
            <>
              <Note>
                <p>{t('security.recovery')}</p>
                <ul className="mt-2 grid grid-cols-2 gap-1 font-mono text-sm select-all">
                  {codes.map((c) => (
                    <li key={c}>{c}</li>
                  ))}
                </ul>
              </Note>
              <button type="button" className={primary} onClick={close}>
                {t('dev.saved')}
              </button>
            </>
          ) : setup.data ? (
            <form
              className="space-y-3"
              onSubmit={(e) => {
                e.preventDefault();
                confirm.mutate();
              }}
            >
              <p>{t('security.totpScan')}</p>
              <p className="rounded-xl bg-muted px-3 py-2 font-mono text-sm break-all select-all">{setup.data.secret}</p>
              <a href={setup.data.otpauth_uri} className="block text-sm text-link underline">
                {t('security.totpOpen')}
              </a>
              <div className="flex flex-wrap gap-2">
                {input}
                <button type="submit" className={primary} disabled={code.trim().length < 6 || confirm.isPending}>
                  {t('security.confirm')}
                </button>
              </div>
            </form>
          ) : (
            enabled && (
              <form
                className="flex flex-wrap gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  disable.mutate();
                }}
              >
                {input}
                <button type="submit" className={risky} disabled={code.trim().length < 6 || disable.isPending}>
                  {t('security.totpDisable')}
                </button>
              </form>
            )
          )}
        </Popup>
      )}
    </>
  );
}
