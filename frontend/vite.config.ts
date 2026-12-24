import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, 'src') },
  },
  // the graph library alone is over 500 kB; it is about 270 kB gzipped with everything else
  build: { chunkSizeWarningLimit: 1000 },
  server: {
    port: 5174, // WheresMyMoney's dev server has 5173
    // Same origin as the page, so the login cookie works without CORS. nginx.conf does the
    // same for the built app: /api/monitors -> /monitors on the Go API.
    proxy: {
      '/api': {
        target: process.env.API_URL ?? 'http://127.0.0.1:1324',
        rewrite: (p) => p.replace(/^\/api/, ''),
      },
    },
  },
})
