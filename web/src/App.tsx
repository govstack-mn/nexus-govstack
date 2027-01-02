import { Suspense, lazy, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { Navigate, Route, Routes, useLocation, useNavigate, useParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useAtom, useAtomValue } from 'jotai';
import type { Me } from './lib/types';
import { ApiError, SIGNED_OUT, request } from './lib/api';
import { errorText, langAtom, useT } from './lib/i18n';
import { SignIn } from './auth/SignIn';
import { EIDReturn } from './auth/EIDReturn';
import { Conversations, Offers, Sidebar, Talks } from './shell/Sidebar';
import { Tab } from './apps/Tab';
import { Consent } from './auth/Consent';
import { takeShareToken } from './share/token';
import { ConnectorCallback } from './connectors/Connectors';
import { settingsPath } from './settings/path';
import { safeNext } from './apps/protocol';
import { apply, themeAtom } from './lib/theme';
import { useWorn, wear } from './look/wear';
import { Header, useMenu, useWide } from './shell/Header';
import { Menu, foldedAtom } from './shell/Menu';
import { Beside, BesideButton, besideAtom, wholeAtom } from './shell/Beside';
import { Places } from './gerege/Places';
import { Tabs, tuckedAtom } from './gerege/Tabs';
import { Loading } from './ui';
import { usePlatform } from './lib/platform';
import { SandboxKeys } from './apps/SandboxKeys';
import { Workshop } from './develop/Workshop';

// The larger pages come when they are opened, so that the first one is quick.
const Access = lazy(() => import('./apps/Apps').then((m) => ({ default: m.Access })));
const Apps = lazy(() => import('./apps/Apps').then((m) => ({ default: m.Apps })));
const Develop = lazy(() => import('./develop/Develop').then((m) => ({ default: m.Develop })));
const Home = lazy(() => import('./home/Home').then((m) => ({ default: m.Home })));
const Dashboard = lazy(() => import('./home/Dashboard').then((m) => ({ default: m.Dashboard })));
const GeregeHome = lazy(() => import('./gerege/Home').then((m) => ({ default: m.Home })));
const Chat = lazy(() => import('./chat/Chat').then((m) => ({ default: m.Chat })));
const Developer = lazy(() => import('./apps/Developer').then((m) => ({ default: m.Developer })));
const Settings = lazy(() => import('./settings/Settings').then((m) => ({ default: m.Settings })));
const Profile = lazy(() => import('./settings/Profile').then((m) => ({ default: m.Profile })));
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
  const { pathname } = useLocation();
  const worn = useWorn();
  wear(worn);
  const Front = worn.look === 'gerege' ? GeregeHome : Home;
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
              <Settings me={me.data} at="platform" />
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
              <Workshop me={me.data} at={pathname === '/develop/report' ? pathname : '/develop'}>
                <Develop />
              </Workshop>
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
        path="/profile/:part?"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Profile me={me.data} />
          </Shell>
        }
      />
      <Route
        path="/account/received/:id?"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Sent me={me.data} />
          </Shell>
        }
      />
      {[
        { path: '/keys', page: <SandboxKeys /> },
        { path: '/developer', page: <Developer me={me.data} /> },
      ].map(({ path, page }) => (
        <Route
          key={path}
          path={path}
          element={
            platform.has('developer') ? (
              <Shell me={me.data!} onSignOut={signOut}>
                <Workshop me={me.data!} at={path}>
                  {page}
                </Workshop>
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
        path="/access"
        element={
          <Shell me={me.data} onSignOut={signOut}>
            <Access me={me.data} />
          </Shell>
        }
      />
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
                <Front key={me.data.workspace_id} me={me.data} />
              </Shell>
            }
          />
          <Route
            path="/board"
            element={
              <Shell me={me.data} onSignOut={signOut}>
                <Dashboard key={me.data.workspace_id} me={me.data} />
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

/** Sent is the settings with one thing an assistant sent open, by the address the assistant was given. */
function Sent({ me }: { me: Me }) {
  const { id } = useParams();
  return <Settings me={me} at="received" open={id} />;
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
 * Shell is the frame round every page: the header along the top edge, and under
 * it the places on a blue case, the page, and when asked for the panel on the
 * right. The assistant's page has its conversations beside it. A phone has the places in the menu, and the conversations behind a button over the assistant.
 */
function Shell({ me, onSignOut, children }: { me: Me; onSignOut: () => void; children?: ReactNode }) {
  const t = useT();
  const { id = null } = useParams();
  const navigate = useNavigate();
  const { pathname, state } = useLocation();
  // A question asked on the home page, to be sent once.
  const ask = typeof state?.ask === 'string' ? state.ask : undefined;
  const menu = useMenu(pathname);
  const roomy = useWide('(min-width: 80rem)');
  // The conversations' own page has the assistant on the whole of it, so no panel for it.
  const assistant = usePlatform().has('assistant');
  const aside = assistant && !!children;
  const [asked] = useAtom(besideAtom);
  const ample = useWide('(min-width: 96rem)');
  const tablet = useWide('(min-width: 48rem)');
  const beside = aside && asked && tablet;
  const [whole] = useAtom(wholeAtom);
  // An app in a frame, the panel on the right, and on a smaller screen a conversation, need the room more than the words of the places.
  const slim = /^\/apps\/./.test(pathname) || (!children && !roomy) || (beside && roomy && !ample);
  const [folded, setFolded] = useAtom(foldedAtom);
  const [tucked, setTucked] = useAtom(tuckedAtom);
  const [here, setHere] = useState(true);
  useEffect(() => setHere(true), [slim]);
  const go = (next: string | null) => {
    menu.close();
    navigate(next ? `/c/${next}` : '/chat');
  };
  const page = (
    <div className="frame-page" inert={beside && whole}>
      <div className="mx-auto w-full max-w-xl px-4 pt-3 empty:hidden">
        <Offers />
      </div>
      {!menu.wide && !children && <Talks current={id} onOpen={go} />}
      <div className="flex min-h-0 flex-1">
        {menu.wide && !children && (
          <aside className="my-4 ml-4 w-64 shrink-0 overflow-y-auto rounded-card bg-card p-3">
            <Conversations current={id} onOpen={go} />
          </aside>
        )}
        <main className="min-w-0 flex-1 overflow-hidden">
          <Suspense fallback={loading}>{children ?? <Chat id={id} ask={ask} onStarted={(started) => navigate(`/c/${started}`, { replace: true })} />}</Suspense>
        </main>
      </div>
    </div>
  );
  const worn = useWorn();
  const social = worn.look === 'gerege';
  const shut = slim ? here : social ? tucked : folded;
  const fold = slim ? setHere : social ? setTucked : setFolded;
  return (
    <div className="frame" data-theme={worn.dark ? 'dark' : 'light'} style={worn.style}>
      <div className={social ? 'frame-head' : 'frame-head frame-bar'}>
        <Header
          me={me}
          onSignOut={onSignOut}
          menu={menu.wide ? undefined : menu}
          onUnfold={social && menu.wide && shut ? () => fold(false) : undefined}
          beside={assistant && <BesideButton whole={!tablet || !children} />}
        />
      </div>
      {social && !menu.wide && <Tabs me={me} />}
      <div className="frame-body">
        <div className="frame-main">
          {menu.wide && social ? (
            <div className="gerege-body">
              {!shut && <Places me={me} onFold={() => fold(true)} />}
              {page}
            </div>
          ) : menu.wide ? (
            <Menu me={me} bare folded={shut} onFolded={fold}>
              {page}
            </Menu>
          ) : (
            page
          )}
        </div>
        {beside && <Beside me={me} />}
      </div>
      {menu.open && (
        <>
          <button type="button" tabIndex={-1} aria-label={t('shell.closeMenu')} className="absolute inset-0 z-34 bg-black/45" onClick={menu.close} />
          <aside ref={menu.box} className="frame-drawer">
            <Sidebar me={me} />
          </aside>
        </>
      )}
    </div>
  );
}
