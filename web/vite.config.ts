import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { gzipSync } from 'node:zlib';
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import tailwind from '@tailwindcss/vite';

/** gzipped writes <asset>.gz beside each text asset; the server sends it as it is (backend internal/server/web.go). */
function gzipped() {
  let dir = '';
  return {
    name: 'gzipped',
    apply: 'build' as const,
    configResolved(config: { root: string; build: { outDir: string } }) {
      dir = resolve(config.root, config.build.outDir, 'assets');
    },
    closeBundle() {
      for (const name of readdirSync(dir).filter((n) => /\.(js|css|svg)$/.test(n))) {
        writeFileSync(join(dir, `${name}.gz`), gzipSync(readFileSync(join(dir, name)), { level: 9 }));
      }
    },
  };
}

// The API is the Go server (backend, PORT 8080). In development the page and
// the API share this origin through the proxy, so the session cookie and the
// CSRF check (Sec-Fetch-Site: same-origin) behave as in production, where both
// are served from one host.
export default defineConfig({
  plugins: [react(), tailwind(), gzipped()],
  // The page's policy (backend security.baseCSP) loads fonts from this origin
  // only, so a font (KaTeX's) is a file of its own, never a data: URL.
  build: {
    assetsInlineLimit: (file) => (/\.(woff2?|ttf|otf|eot)$/.test(file) ? false : undefined),
  },
  server: {
    proxy: {
      '/api': { target: process.env.NEXUS_API ?? 'http://localhost:8080' },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
  },
});
