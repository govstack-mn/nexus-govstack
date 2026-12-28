// What /app-sdk.js is to a block's page in the shell, for a page in a window of
// its own: the token comes from the block's own sign-in at the platform.
(function () {
  'use strict';
  const LAST = 'nexus-sign-in';
  async function refreshToken() {
    const res = await fetch('/session', { method: 'POST' });
    if (res.ok) {
      sessionStorage.removeItem(LAST);
      return (await res.json()).token;
    }
    // Back from a sign-in a moment ago and still nobody: going again would never end.
    if (res.status !== 401 || Date.now() - Number(sessionStorage.getItem(LAST)) < 15000) throw new Error('not signed in');
    sessionStorage.setItem(LAST, String(Date.now()));
    location.replace('/sign-in?next=' + encodeURIComponent(location.pathname + location.search + location.hash));
    return new Promise(() => {});
  }
  const nothing = () => Promise.resolve(null);
  window.NexusApp = Object.freeze({
    version: '1',
    inHost: true,
    hostOrigin: "PLATFORM",
    launchToken: null,
    invoke: () => Promise.reject(new Error('not running inside a Nexus host')),
    on: () => () => {},
    ready: nothing,
    close: nothing,
    setTitle: async (title) => void (document.title = title),
    openLink: async (url) => void window.open(url, '_blank', 'noopener,noreferrer'),
    theme: async () => ({ scheme: matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light' }),
    refreshToken,
  });
})();
