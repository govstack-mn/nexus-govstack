import { Link } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useAtomValue } from 'jotai';
import { useState, type ReactNode } from 'react';
import type { Grant, Me, StoreApp } from '../lib/types';
import { langAtom, scopeTitle, useT } from '../lib/i18n';
import { Badge, Board, Empty, Failure, Loading, Popup, Row, Section, Sure, pill, primary, rowsWide, useAct, type TabLink } from '../ui';
import { request } from '../lib/api';
import { usePlatform } from '../lib/platform';
import { Icon } from '../shell/icons';
import { ForAction } from '../home/page';
import { titled } from './known';
import { has, useStore, type Entry } from './store';

/** useSystemTabs are the lists of the systems: the same screen, one of three. */
function useSystemTabs(current: string): TabLink[] {
  const t = useT();
  return [
    { to: '/blocks', label: t('blocks.title') },
    { to: '/apps', label: t('apps.title') },
    { to: '/access', label: t('apps.access') },
  ].map((tab) => ({ ...tab, current: tab.to === current }));
}

/**
 * Apps is where a person finds what the platform can do beside chat, the
 * building blocks (blocks) or the apps: what they can add, and then what they
 * have. A person adds an app for
 * themselves; a team's apps are its administrator's to add. A row opens what
 * more there is to one.
 */
export function Apps({ me, blocks = false }: { me: Me; blocks?: boolean }) {
  const t = useT();
  const store = useStore(me);
  const act = useAct(['apps']);
  const [open, setOpen] = useState<string | null>(null);
  const idOf = (a: Entry) => a.store + a.id;
  // What one has is opened from the first page, which lists it; where there is none, from here.
  const listed = usePlatform().has('assistant');
  const words = blocks ? 'blocks' : 'apps';
  const entries = store.entries
    .filter((a) => !!a.manifest?.block === blocks && (has(a) || !a.installed))
    .sort((a, b) => (Number(has(a)) - Number(has(b))) * (listed ? 1 : -1));
  const one = entries.find((a) => idOf(a) === open);
  const close = () => setOpen(null);

  const install = (a: Entry) =>
    act.mutate({
      method: 'POST',
      path: a.store === 'me' ? `/me/apps/${encodeURIComponent(a.slug)}/install` : `/workspace/apps/${encodeURIComponent(a.slug)}/install`,
    });
  const deed = (a: Entry) => {
    const { title } = titled(a, t);
    if (has(a))
      return (
        <Launch app={a} label={`${t('apps.open')}: ${title}`} className={`${primary} flex min-h-10 items-center gap-2`}>
          {t('apps.open')}
          {a.manifest?.external?.embed !== 'iframe' && <Icon name="external" className="size-4" />}
        </Launch>
      );
    if (a.store === 'me' || me.is_admin)
      return (
        <button type="button" className={pill} disabled={act.isPending} aria-label={`${t('apps.install')}: ${title}`} onClick={() => install(a)}>
          {t('apps.install')}
        </button>
      );
    return <span className="shrink-0 text-sm text-ink-muted">{t('apps.askAdmin')}</span>;
  };

  return (
    <Board title={t('shell.services')} text={t('blocks.lede')} tabs={useSystemTabs(`/${words}`)}>
      <ForAction
        deeds={[
          ...entries
            .filter((a) => !has(a) && (a.store === 'me' || me.is_admin))
            .slice(0, 5)
            .map((a) => ({
              icon: titled(a, t).icon ?? ('plus' as const),
              text: t('action.add', { name: titled(a, t).title }),
              onPress: () => setOpen(idOf(a)),
            })),
          { href: '/access', icon: 'shield', text: t('action.access') },
        ]}
      />
      <Section title={t(`${words}.title`)}>
        <Failure error={store.error ?? act.error} />
        {store.loading && <Loading />}
        {!store.loading && !store.error && entries.length === 0 && <Empty>{t(`${words}.haveEmpty`)}</Empty>}
        <ul className={rowsWide}>
          {entries.map((a) => (
            <Row
              key={idOf(a)}
              lead={<AppSign app={a} />}
              title={titled(a, t).title}
              text={a.description}
              onOpen={() => setOpen(idOf(a))}
              deed={listed && has(a) ? <Badge tone="good">{t('apps.added')}</Badge> : deed(a)}
            />
          ))}
        </ul>
      </Section>
      {one && (
        <Popup title={titled(one, t).title} hint={titled(one, t).also} onClose={close}>
          {one.description && <p className="wrap-anywhere">{one.description}</p>}
          {one.manifest?.external?.mcp_url && <p className="text-sm text-ink-muted">{t('apps.tools')}</p>}
          <Failure error={act.error} />
          <div className="flex flex-wrap items-center gap-2">
            {deed(one)}
            {has(one) && one.store === 'workspace' && me.is_admin && one.manifest?.external?.sso_client_id && (
              <ForEverybody client={one.manifest.external.sso_client_id} scopes={one.manifest.external.scopes ?? ['openid']} />
            )}
            {has(one) && one.store === 'me' && !one.core && (
              <Sure
                label={t('apps.remove')}
                question={t('apps.removeConfirm', { name: titled(one, t).title })}
                disabled={act.isPending}
                onYes={() => act.mutate({ method: 'DELETE', path: `/me/apps/${encodeURIComponent(one.slug)}` }, { onSuccess: close })}
              />
            )}
          </div>
        </Popup>
      )}
    </Board>
  );
}

/** Access is what was let in to read on somebody's behalf: by the person themselves, and by the team's administrator for every member. */
export function Access({ me }: { me: Me }) {
  const t = useT();
  return (
    <Board title={t('shell.services')} text={t('blocks.lede')} tabs={useSystemTabs('/access')}>
      <ForAction
        deeds={[
          { href: '/blocks', icon: 'blocks', text: t('home.seeBlocks') },
          { href: '/profile/security', icon: 'lock', text: t('action.protect') },
        ]}
      />
      <Revocable id="grants" query="grants" path="/oauth2/grants" field="grants" />
      {me.workspace_type === 'team' && me.is_admin && <Revocable id="everybody" query="workspace-consents" path="/workspace/consents" field="consents" />}
    </Board>
  );
}

/** AppSign is an app's picture: its own, that of a known block, or its first letter. */
export function AppSign({ app }: { app: StoreApp }) {
  const t = useT();
  const { title, icon } = titled(app, t);
  if (app.icon_url) return <img src={app.icon_url} alt="" className="size-10 shrink-0 rounded-pin" />;
  return (
    <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-pin bg-primary font-head text-lg font-extrabold text-white">
      {icon ? <Icon name={icon} className="size-6" /> : title.slice(0, 1)}
    </span>
  );
}

/** Launch is an app's way in: a tab here for a framed app, its own site otherwise. */
export function Launch({ app, className, label, children }: { app: StoreApp; className: string; label?: string; children: ReactNode }) {
  const external = app.manifest?.external;
  if (!external?.launch_url) return null;
  if (external.embed === 'iframe') {
    return (
      <Link to={`/apps/${encodeURIComponent(app.slug)}`} className={className} aria-label={label}>
        {children}
      </Link>
    );
  }
  return (
    <a href={external.launch_url} target="_blank" rel="noopener noreferrer" className={className} aria-label={label}>
      {children}
    </a>
  );
}

/**
 * ForEverybody is a team administrator's consent for every member (Entra's
 * admin consent): the members are not asked again for what it covers.
 */
export function ForEverybody({ client, scopes }: { client: string; scopes: string[] }) {
  const t = useT();
  const queries = useQueryClient();
  const allow = useMutation({
    mutationFn: () =>
      request('PUT', `/workspace/consents/${encodeURIComponent(client)}`, {
        scopes,
      }),
    onSuccess: () => void queries.invalidateQueries({ queryKey: ['workspace-consents'] }),
  });
  return (
    <>
      <Sure
        label={t(allow.isSuccess ? 'apps.everybodyDone' : 'apps.everybody')}
        question={t('apps.everybodyConfirm', { scopes: scopes.join(', ') })}
        look={pill}
        disabled={allow.isPending || allow.isSuccess}
        onYes={() => allow.mutate()}
      />
      <Failure error={allow.error} />
    </>
  );
}

const texts = {
  everybody: { title: 'apps.everybodyTitle', hint: 'apps.everybodyHint', empty: 'apps.everybodyEmpty' },
  grants: { title: 'apps.grants', hint: 'apps.grantsHint', empty: 'apps.grantsEmpty' },
} as const;

/** Revocable is a list of applications let in, each with a way to take it back. */
function Revocable({ id, query, path, field }: { id: keyof typeof texts; query: string; path: string; field: 'consents' | 'grants' }) {
  const t = useT();
  const lang = useAtomValue(langAtom);
  const list = useQuery({ queryKey: [query], queryFn: () => request<Record<string, Grant[]>>('GET', path) });
  const act = useAct([query]);
  const items = list.data?.[field] ?? [];
  const text = texts[id];
  const [open, setOpen] = useState<string | null>(null);
  const one = items.find((g) => g.client_id === open);
  const may = (g: Grant) => g.scopes.map((s) => scopeTitle(s, lang)).join(' · ');
  return (
    <Section title={t(text.title)} hint={t(text.hint)}>
      <Failure error={list.error} />
      {list.isSuccess && items.length === 0 && <Empty>{t(text.empty)}</Empty>}
      <ul className={rowsWide}>
        {items.map((g) => (
          <Row key={g.client_id} title={g.name} text={may(g)} onOpen={() => setOpen(g.client_id)} />
        ))}
      </ul>
      {one && (
        <Popup title={one.name} hint={may(one)} onClose={() => setOpen(null)}>
          <Failure error={act.error} />
          <Sure
            label={t('apps.withdraw')}
            question={t('apps.withdrawConfirm', { name: one.name })}
            disabled={act.isPending}
            onYes={() => act.mutate({ method: 'DELETE', path: `${path}/${encodeURIComponent(one.client_id)}` })}
          />
        </Popup>
      )}
    </Section>
  );
}
