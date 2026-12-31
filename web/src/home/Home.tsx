import type { ReactNode } from 'react';
import { Link, useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Conversation, Me, Member } from '../lib/types';
import { useT } from '../lib/i18n';
import { request } from '../lib/api';
import { day } from '../lib/date';
import { usePlatform } from '../lib/platform';
import { AppSign, Launch } from '../apps/Apps';
import { has, opens, useStore } from '../apps/store';
import { titled } from '../apps/known';
import { conversationsKey } from '../chat/keys';
import { Composer } from '../chat/Composer';
import { useAttention } from '../connectors/Connectors';
import { renews, share, usePlan } from '../settings/plan';
import { roleKey } from '../settings/Members';
import { settingsPath } from '../settings/path';
import { Icon, type IconName } from '../shell/icons';
import { Failure, Loading, letters } from '../ui';

/**
 * Home is what a person sees first: where they are, what they have in four
 * figures, their systems to open, and the assistant to ask. Every figure is
 * the way to the page it counts.
 */
export function Home({ me }: { me: Me }) {
  const t = useT();
  const navigate = useNavigate();
  const platform = usePlatform();
  const team = me.workspace_type === 'team';
  const store = useStore(me, platform.has('apps'));
  const attention = useAttention();
  const members = useQuery({
    queryKey: ['members'],
    queryFn: () => request<{ members: Member[] }>('GET', '/workspace/members'),
    enabled: team,
  });
  const plan = usePlan();
  const talks = useQuery({
    queryKey: [...conversationsKey, ''],
    queryFn: () => request<{ conversations: Conversation[] }>('GET', '/conversations'),
  });
  const blocks = store.entries.filter((a) => a.manifest?.block);
  const apps = store.entries.filter((a) => !a.manifest?.block);
  const mine = store.entries.filter(opens);
  const people = members.data?.members ?? [];
  const recent = (talks.data?.conversations ?? []).slice(0, 5);
  const ai = plan.data?.limits?.find((l) => l.metric === 'ai_calls');
  const counted = (list: typeof blocks) => {
    const left = list.filter((a) => !a.installed).length;
    return left > 0 ? t('home.canAdd', { n: String(left) }) : t('home.allAdded');
  };
  const role = t(roleKey[me.is_root ? 'owner' : me.is_admin ? 'admin' : 'member']);

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-6xl space-y-6 p-4 md:p-6">
        <header className="flex flex-wrap items-baseline gap-x-4 gap-y-1">
          <h1 className="text-3xl font-extrabold tracking-tight wrap-anywhere">{team ? me.workspace_name : t('home.own')}</h1>
          <p className="text-ink-muted">{team ? t('home.role', { role }) : t('home.ownText')}</p>
        </header>
        {attention > 0 && (
          <Link to={settingsPath('connectors')} className="flex items-center gap-3 rounded-card bg-warn-soft px-5 py-3 font-semibold hover:underline">
            <Icon name="alert" className="size-5 text-warn" />
            {t('home.attention', { n: String(attention) })}
          </Link>
        )}

        <ul className="grid auto-rows-fr grid-cols-2 gap-3 xl:grid-flow-col xl:auto-cols-fr xl:grid-cols-none">
          {(
            [
              [0, '/blocks', 'blocks', 'shell.blocks', blocks],
              [1, '/apps', 'apps', 'shell.apps', apps],
            ] as const
          ).map(
            ([n, to, icon, title, list]) =>
              // What there is none of has no tile.
              list.length > 0 && (
                <Tile key={to} n={n} to={to} icon={icon} title={t(title)} figure={String(list.filter(has).length)} text={counted(list)}>
                  <Squares of={list.length} full={list.filter(has).length} />
                </Tile>
              ),
          )}
          {team ? (
            <Tile
              n={2}
              to={settingsPath('members')}
              icon="users"
              title={t('settings.members')}
              figure={members.data ? String(people.length) : '…'}
              text={t(me.is_admin ? 'home.invite' : 'home.people')}
            >
              <Faces names={people.map((m) => m.name || m.email)} />
            </Tile>
          ) : (
            <Tile
              n={2}
              to={settingsPath('general')}
              icon="sliders"
              title={t('settings.title')}
              figure={letters(me.name || me.email)}
              text={t('settings.generalText')}
            />
          )}
          {ai && (
            <Tile
              n={3}
              to={settingsPath('usage')}
              icon="gauge"
              title={t('home.ai')}
              figure={share(ai) === null ? String(ai.used) : `${share(ai)}%`}
              text={share(ai) === null ? t('home.aiMonth') : t('usage.renews', { date: renews() })}
            >
              {share(ai) !== null && <Arc part={share(ai)!} />}
            </Tile>
          )}
        </ul>

        <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)]">
          {platform.has('apps') && (
            <Panel title={t('home.systems')} icon="external">
              <Failure error={store.error} className="p-3 text-sm" />
              {store.loading && <Loading className="p-3 text-sm" />}
              {!store.loading && !store.error && mine.length === 0 && (
                <div className="space-y-3 p-3">
                  <p>{t(!store.entries.length && !team ? 'home.noneOwn' : !team || me.is_admin ? 'home.none' : 'home.noneAsk')}</p>
                  {store.entries.length > 0 && (
                    <Link to="/blocks" className="inline-block rounded-xl bg-primary px-4 py-2.5 font-semibold text-white hover:bg-primary-strong">
                      {t('home.seeBlocks')}
                    </Link>
                  )}
                </div>
              )}
              <ul className="grid gap-1 sm:grid-cols-2">
                {mine.map((a) => (
                  <li key={a.store + a.id}>
                    <Launch app={a} className="flex h-full items-center gap-3 rounded-pin p-3 hover:bg-accent">
                      <AppSign app={a} />
                      <span className="min-w-0 flex-1">
                        <span className="block font-head font-extrabold">{titled(a, t).title}</span>
                        <span className="line-clamp-2 text-sm text-ink-muted">{a.description}</span>
                      </span>
                      <Icon name={a.manifest?.external?.embed === 'iframe' ? 'next' : 'external'} className="size-4 text-ink-muted" />
                    </Launch>
                  </li>
                ))}
              </ul>
            </Panel>
          )}
          <Panel title={t('home.ask')} icon="chat">
            <div className="p-2">
              <Composer label={t('chat.send')} onSend={(ask) => void navigate('/chat', { state: { ask } })} />
              <p className="px-1 pt-2 text-sm text-ink-muted">{t('home.askText')}</p>
            </div>
            <Failure error={talks.error} className="p-3 text-sm" />
            {recent.length > 0 && (
              <>
                <h3 className="px-3 pt-2 text-sm font-semibold text-ink-muted">{t('shell.recent')}</h3>
                <ul>
                  {recent.map((c) => (
                    <li key={c.id}>
                      <Link to={`/c/${c.id}`} className="flex min-h-11 items-center gap-3 rounded-pin px-3 hover:bg-accent">
                        <span className="min-w-0 flex-1 truncate font-medium">{c.title || t('shell.new')}</span>
                        <span className="shrink-0 text-sm text-ink-muted">{day(c.updated_at)}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </Panel>
        </div>
      </div>
    </div>
  );
}

/** Panel is a white block with a pale head. */
function Panel({ title, icon, children }: { title: string; icon: IconName; children: ReactNode }) {
  return (
    <section className="overflow-hidden rounded-card border border-line bg-card">
      <h2 className="flex items-center gap-3 bg-pale px-4 py-3 text-lg font-extrabold tracking-tight text-deep">
        <span className="grid size-9 place-items-center rounded-full bg-primary text-white">
          <Icon name={icon} className="size-[18px]" />
        </span>
        {title}
      </h2>
      <div className="p-1.5">{children}</div>
    </section>
  );
}

/** The four depths of the one blue, a tile each: its ground and words, and the sign on it. */
const depth = ['bg-primary text-white', 'bg-sky text-deep', 'bg-pale text-deep', 'bg-deep text-white'] as const;
const signs = ['bg-pale text-deep', 'bg-deep text-white', 'bg-primary text-white', 'bg-sky text-deep'] as const;

/** Tile is one figure in one colour, the whole of it the way to its page. */
function Tile(props: { n: 0 | 1 | 2 | 3; to: string; icon: IconName; title: string; figure: string; text: string; children?: ReactNode }) {
  return (
    <li className="grid last:odd:col-span-2 xl:last:odd:col-span-1">
      <Link
        to={props.to}
        style={{ animationDelay: `${props.n * 60}ms` }}
        className={`home-tile flex min-h-44 flex-col rounded-card p-4 sm:min-h-52 sm:p-5 transition-transform hover:-translate-y-0.5 ${depth[props.n]}`}
      >
        <span className="flex min-h-10 items-center gap-2 leading-tight font-semibold sm:gap-3">
          <span className={`grid size-9 sm:size-10 shrink-0 place-items-center rounded-full ${signs[props.n]}`}>
            <Icon name={props.icon} />
          </span>
          {props.title}
        </span>
        <span className="mt-2 font-head text-4xl font-extrabold tracking-tight tabular-nums">{props.figure}</span>
        <span className="text-[0.9375rem]">{props.text}</span>
        <span aria-hidden className="mt-auto block pt-4">
          {props.children}
        </span>
      </Link>
    </li>
  );
}

/** Squares are all there is to have, the filled ones what one has. */
function Squares({ of, full }: { of: number; full: number }) {
  return (
    <span className="flex flex-wrap gap-1.5">
      {Array.from({ length: Math.min(of, 14) }, (_, i) => (
        <span key={i} className={`h-7 w-5 rounded-md ${i < full ? 'bg-highlight' : 'bg-current opacity-20'}`} />
      ))}
    </span>
  );
}

function Faces({ names }: { names: string[] }) {
  return (
    <span className="flex -space-x-2">
      {names.slice(0, 3).map((name, i) => (
        <span key={i} className="grid size-10 shrink-0 place-items-center rounded-full border-2 border-pale bg-primary text-sm font-semibold text-white">
          {letters(name)}
        </span>
      ))}
      {names.length > 3 && (
        <span className="grid size-10 shrink-0 place-items-center rounded-full border-2 border-pale bg-deep text-sm font-semibold text-white">
          +{names.length - 3}
        </span>
      )}
    </span>
  );
}

/** Arc is a part of a whole. */
function Arc({ part }: { part: number }) {
  const turn = Math.PI * (1 - part / 100);
  const arc = 'M14 70A56 56 0 0 1 126 70';
  return (
    <svg viewBox="0 0 140 80" className="mx-auto h-20 fill-none" strokeLinecap="round" strokeWidth={14}>
      <path d={arc} stroke="currentColor" opacity={0.2} />
      {part > 0 && <path d={arc} className="stroke-sky" pathLength={100} strokeDasharray={`${part} 200`} />}
      <circle cx={70 + 56 * Math.cos(turn)} cy={70 - 56 * Math.sin(turn)} r={5} className="fill-highlight" />
    </svg>
  );
}
