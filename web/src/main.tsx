import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { App } from './App';
import { LinkError } from './auth/LinkError';
import { teach } from './lib/mongolian';
import './styles.css';
import './soft.css';

teach();

const client = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000, refetchOnWindowFocus: false } } });

// A page that was open while a new version was put in place asks for a file that
// is gone: load the new one, once.
window.addEventListener('vite:preloadError', () => {
  const key = 'nexus:reloaded';
  if (Date.now() - Number(sessionStorage.getItem(key) ?? 0) < 60_000) return;
  sessionStorage.setItem(key, String(Date.now()));
  window.location.reload();
});

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      <BrowserRouter>
        <App />
        <LinkError />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);
