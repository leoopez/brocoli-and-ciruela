/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // The app calls /v1/... on its own origin; in development Vite forwards
    // those calls to the Go API, so no CORS setup is needed.
    // The chat box's /agent/... calls go to the donation agent the same way.
    proxy: {
      '/v1': process.env.API_PROXY_TARGET ?? 'http://localhost:8080',
      '/agent': process.env.AGENT_PROXY_TARGET ?? 'http://localhost:8090',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
})
