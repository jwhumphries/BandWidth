import {defineConfig} from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import {VitePWA} from 'vite-plugin-pwa';

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      // 'prompt' (not the design doc's literal 'autoUpdate') so the SW exposes
      // needRefresh and the reload toast (Task 2) actually fires — autoUpdate
      // silently swaps the SW and never triggers onNeedRefresh, leaving the
      // toast dead. This honors the design doc's intent (a reload toast).
      registerType: 'prompt',
      manifest: {
        name: 'BandWidth',
        short_name: 'BandWidth',
        description: 'Practice tracking for musicians and bands',
        theme_color: '#0e1116',
        background_color: '#0e1116',
        display: 'standalone',
        start_url: '/',
        icons: [
          {
            src: 'android-chrome-192x192.png',
            sizes: '192x192',
            type: 'image/png',
          },
          {
            src: 'android-chrome-512x512.png',
            sizes: '512x512',
            type: 'image/png',
          },
        ],
      },
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,woff2}'],
        // v1: never serve stale API data — the SPA always hits the network
        // for /api and shows its own loading/error states.
        runtimeCaching: [
          {
            urlPattern: ({url}) => url.pathname.startsWith('/api'),
            handler: 'NetworkOnly',
          },
        ],
        // SPA deep links fall back to index.html (matches RegisterSPA on the
        // server), but never for /api requests.
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/api/],
      },
    }),
  ],
  build: {
    outDir: '../internal/static/dist',
    // public/.gitkeep is copied back after the empty, keeping the embed dir tracked.
    emptyOutDir: true,
  },
  server: {
    // Listen on 0.0.0.0 so the published port is reachable from the host
    // when running inside the dev container.
    host: true,
    port: 3000,
    proxy: {
      '/api': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
    },
  },
});
