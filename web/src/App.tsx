import { Suspense, lazy, useEffect } from 'react';
import type { ReactNode } from 'react';
import { Navigate, Route, Routes, useLocation, useNavigate, useParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useAtomValue } from 'jotai';
import type { Me } from './lib/types';
import { ApiError, SIGNED_OUT, request } from './lib/api';
import { errorText, langAtom, useT } from './lib/i18n';
import { SignIn } from './auth/SignIn';
import { EIDReturn } from './auth/EIDReturn';
import { Conversations, Offers, Sidebar, WorkspaceSwitcher } from './shell/Sidebar';
import { Tab } from './apps/Tab';
import { Consent } from './auth/Consent';
import { takeShareToken } from './share/token';
import { ConnectorCallback } from './connectors/Connectors';
import { settingsPath } from './settings/path';
import { safeNext } from './apps/protocol';
import { apply, applyLook, lookAtom, themeAtom } from './lib/theme';
import { Header, Places, useMenu } from './shell/Header';
import { Loading } from './ui';
import { usePlatform } from './lib/platform';
import { TrialKeys } from './apps/SandboxKeys';

// The larger pages come when they are opened, so that the first one is quick.
const Admin = lazy(() => import('./admin/Admin').then((m) => ({ default: m.Admin })));
const Apps = lazy(() => import('./apps/Apps').then((m) => ({ default: m.Apps })));
const Develop = lazy(() => import('./develop/Develop').then((m) => ({ default: m.Develop })));
const Home = lazy(() => import('./home/Home').then((m) => ({ default: m.Home })));
const Chat = lazy(() => import('./chat/Chat').then((m) => ({ default: m.Chat })));
const Developer = lazy(() => import('./apps/Developer').then((m) => ({ default: m.Developer })));
const ReceivedPage = lazy(() => import('./received/Received').then((m) => ({ default: m.ReceivedPage })));
const Settings = lazy(() => import('./settings/Settings').then((m) => ({ default: m.Settings })));
const Shared = lazy(() => import('./share/Shared').then((m) => ({ default: m.Shared })));
const Setup = lazy(() => import('./auth/Setup').then((m) => ({ default: m.Setup })));

const loading = <Loading className="p-6" />;

/** moved is where the pages that became parts of the settings went, for old links. */
const moved: Record<string, string> = {
  '/preferences': 'instructions',
  '/security': 'security',
  '/connectors': 'connectors',
  '/archive': 'archive',
};

/** App is signed out (SignIn) or signed in (the shell); /me decides. */
export function App() {
  const lang = useAtomValue(langAtom);
  document.documentElement.lang = lang;
  apply(useAtomValue(themeAtom));
  const client = useQueryClient();
  const me = useQuery({
    queryKey: ['me'],
    queryFn: () => request<Me>('GET', '/me'),
    retry: (n, err) => !(err instanceof ApiError && err.status === 401) && n < 2,
  });
  useEffect(() => {
    const ask = () => void client.invalidateQueries({ queryKey: ['me'] });
    window.addEventListener(SIGNED_OUT, ask);
    return () => window.removeEventListener(SIGNED_OUT, ask);
  }, [client]);
  const signedOut = me.error instanceof ApiError && me.error.status === 401;
  const platform = usePlatform();
  applyLook(useAtomValue(lookAtom), platform.look);
  if (me.isLoading || platform.isPending) return loading;
  // The first administrator's page stands on its own, signed in or not (auth/Setup).
  if (window.location.pathname === '/setup')
    return (
      <Suspense fallback={loading}>
        <Setup />
      </Suspense>
    );
  if (window.location.pathname === '/auth/eid/callback') return <EIDReturn />;
  // Before the sign-in page: the token must not go into its return address.
  if (/^\/s(\/|$)/.test(window.location.pathname)) takeShareToken();
  // /login?next= is where the authorization server sends somebody who is not
  // signed in; once they are, the browser goes back there (Back).
  const asked = new URLSearchParams(window.location.search);
  const next = window.location.pathname === '/login' ? safeNext(asked.get('next')) : null;
  if (me.error && !signedOut && !me.data) return <Broken error={me.error} onRetry={() => void me.refetch()} />;
  // again=1 asks for a new sign-in of somebody who is signed in (prompt=login).
  if (!me.data || signedOut || (next && asked.has('again'))) {
    return (
      <SignIn
        next={next ?? window.location.pathname + window.location.search}
        onSignedIn={() => (next ? window.location.assign(next) : void client.resetQueries())}
      />
    );
  }
  if (next) return <Back to={next} />;
  const signOut = async () => {
    const ended = await request<{ end_session_url?: string }>('POST', '/auth/logout').catch(() => undefined);
    client.clear();
    // Where a provider signs people in, signing out ends there.
    window.location.assign(ended?.end_session_url || '/');
  };
  return (
    <Routes>
      <Route
        path="/admin"
        element={
          me.data.administers ? (
            <Shell me={me.data} onSignOut={signOut}>
              <Admin />
            </Shell>
          ) : (
            <Navigate to="/" replace />
          )
        }
      />
      <Route
        path="/develop/:part?"
        element={
          me.data.develops ? (
            <Shell me={me.data} onSignOut={signOut}>
              <Develop />
            </Shell>
          ) : (
            <Navigate to={platform.home} replace />
          )
        }
      />
      <Route path="/oauth/consent" element={<Consent />} />
      <Route
        path="/settings/:part?"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Settings me={me.data} />
          </Shell>
        }
      />
      <Route
        path="/account/received/:id?"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <ReceivedPage />
          </Shell>
        }
      />
      {[
        { path: '/keys', page: <TrialKeys /> },
        { path: '/developer', page: <Developer me={me.data} /> },
      ].map(({ path, page }) => (
        <Route
          key={path}
          path={path}
          element={
            platform.has('developer') ? (
              <Shell me={me.data!} onSignOut={signOut}>
                {page}
              </Shell>
            ) : (
              <Navigate to={platform.home} replace />
            )
          }
        />
      ))}
      {!platform.has('assistant') &&
        ['/', '/chat', '/c/:id', '*'].map((path) => <Route key={path} path={path} element={<Navigate to={platform.home} replace />} />)}
      {Object.entries(moved).map(([from, part]) => (
        <Route key={from} path={from} element={<Navigate to={settingsPath(part)} replace />} />
      ))}
      {['/apps', '/blocks'].map((path) => (
        <Route
          key={path}
          path={path}
          element={
            <Shell me={me.data!} onSignOut={signOut}>
              <Apps me={me.data!} blocks={path === '/blocks'} />
            </Shell>
          }
        />
      ))}
      <Route
        path="/apps/:slug"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Tab />
          </Shell>
        }
      />
      <Route path="/connectors/callback" element={<ConnectorCallback />} />
      <Route
        path="/s/:token?"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Shared />
          </Shell>
        }
      />
      {platform.has('assistant') && (
        <>
          <Route
            path="/"
            element={
              <Shell me={me.data} onSignOut={signOut}>
                <Home key={me.data.workspace_id} me={me.data} />
              </Shell>
            }
          />
          {['/chat', '/c/:id'].map((path) => (
            <Route key={path} path={path} element={<Shell me={me.data} onSignOut={signOut} />} />
          ))}
          <Route path="*" element={<Navigate to="/" replace />} />
        </>
      )}
    </Routes>
  );
}

/** Broken is shown when the platform does not say who is here: not a sign-in page, which would not help. */
function Broken({ error, onRetry }: { error: Error; onRetry: () => void }) {
  const t = useT();
  return (
    <p role="alert" className="p-6 text-danger">
      {errorText(t, error)}{' '}
      <button type="button" className="underline" onClick={onRetry}>
        {t('chat.retry')}
      </button>
    </p>
  );
}

/** Back leaves the shell for a server address (/oauth2/auth) after signing in. */
function Back({ to }: { to: string }) {
  useEffect(() => window.location.assign(to), [to]);
  return loading;
}

/**
 * Shell is the head over a page and the places beside it, under them the
 * conversations when the page is the assistant's. A phone has all of it in the
 * menu.
 */
function Shell({ me, onSignOut, children }: { me: Me; onSignOut: () => void; children?: ReactNode }) {
  const t = useT();
  const { id = null } = useParams();
  const navigate = useNavigate();
  const { pathname, state } = useLocation();
  // A question asked on the home page, to be sent once.
  const ask = typeof state?.ask === 'string' ? state.ask : undefined;
  // An app in a frame needs the room more than the words of the places.
  const slim = /^\/apps\/./.test(pathname);
  const menu = useMenu(pathname);
  const go = (next: string | null) => {
    menu.close();
    navigate(next ? `/c/${next}` : '/chat');
  };
  return (
    <div className="flex h-full flex-col bg-page">
      <Header
        me={me}
        onSignOut={onSignOut}
        wide={menu.wide}
        open={menu.open}
        onMenu={menu.toggle}
        team={
          // The form that starts a team opens under it.
          <div className="relative flex w-48 justify-end [&>form]:absolute [&>form]:top-0 [&>form]:right-0 [&>form]:z-30 [&>form]:w-80 [&>form]:rounded-card [&>form]:border [&>form]:border-line [&>form]:bg-card [&>form]:p-4 [&>form]:shadow-xl">
            <WorkspaceSwitcher me={me} />
          </div>
        }
      />
      {menu.wide && (
        <div className="mx-auto w-full max-w-xl pt-4 empty:hidden">
          <Offers />
        </div>
      )}
      <div className="relative flex min-h-0 flex-1">
        {menu.open && (
          <aside ref={menu.box} className="absolute inset-y-0 left-0 z-35 w-80 max-w-full border-t border-line bg-page">
            <Sidebar me={me} current={id} onOpen={go} />
          </aside>
        )}
        {menu.wide && (
          <aside className={`flex shrink-0 flex-col gap-3 overflow-y-auto py-4 pl-4 ${slim ? 'w-20' : 'w-68'}`}>
            <Places me={me} slim={slim} />
            {!children && (
              <div className="min-h-64 flex-1 overflow-y-auto rounded-card border border-line bg-card p-3">
                <Conversations current={id} onOpen={go} />
              </div>
            )}
          </aside>
        )}
        {menu.open && (
          <button type="button" tabIndex={-1} aria-label={t('shell.closeMenu')} className="absolute inset-0 z-34 bg-black/45" onClick={menu.close} />
        )}
        <main className="min-w-0 flex-1 overflow-hidden">
          <Suspense fallback={loading}>{children ?? <Chat id={id} ask={ask} onStarted={(started) => navigate(`/c/${started}`, { replace: true })} />}</Suspense>
        </main>
      </div>
    </div>
  );
}
