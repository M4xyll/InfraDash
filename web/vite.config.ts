/// <reference types="vitest/config" />
import { fileURLToPath, URL } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

/**
 * Backend used by the dev proxy. Override with INFRADASH_API_TARGET when the
 * Go server listens elsewhere (e.g. a mock server on another port).
 */
const apiTarget = process.env.INFRADASH_API_TARGET ?? 'http://127.0.0.1:8080'

/**
 * Production Content-Security-Policy, mirrored on `vite preview` so the built
 * bundle can be checked against it locally. The Go server sends the same
 * policy in production (see web/README.md, "Security").
 */
const productionCsp = [
  "default-src 'self'",
  "script-src 'self'",
  // Radix (scroll lock) and sonner inject <style> elements at runtime.
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self'",
  // CSP Level 3: 'self' also covers same-origin ws:/wss: (the realtime socket).
  "connect-src 'self'",
  // The elkjs layout worker is a same-origin static asset (src/lib/elk/elk.ts).
  "worker-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join('; ')

const proxy = {
  '/api': { target: apiTarget, changeOrigin: false, ws: true },
  '/install.sh': { target: apiTarget, changeOrigin: false },
  '/healthz': { target: apiTarget, changeOrigin: false },
}

/** Vendor chunk groups: keep heavy libraries out of the entry chunk. */
const vendorGroups = [
  {
    name: 'vendor-react',
    test: /[\\/]node_modules[\\/](react|react-dom|scheduler|react-router)[\\/]/,
  },
  {
    name: 'vendor-graph',
    test: /[\\/]node_modules[\\/](@xyflow|elkjs|d3-(drag|zoom|selection|transition))[\\/]/,
  },
  {
    name: 'vendor-charts',
    test: /[\\/]node_modules[\\/](recharts|victory-vendor|d3-[a-z-]+|decimal\.js-light|es-toolkit|immer|reselect|@reduxjs|react-redux|redux|use-sync-external-store)[\\/]/,
  },
]

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    port: 5173,
    strictPort: false,
    proxy,
  },
  preview: {
    port: 4173,
    proxy,
    headers: {
      'Content-Security-Policy': productionCsp,
      'X-Content-Type-Options': 'nosniff',
      'Referrer-Policy': 'no-referrer',
    },
  },
  worker: {
    format: 'es',
  },
  build: {
    outDir: 'dist',
    // Not Vite's default "assets/": /assets/:id is the asset detail route of
    // the SPA, and the Go server caches everything under this prefix forever
    // (internal/server/webui).
    assetsDir: 'static',
    emptyOutDir: true,
    target: 'es2023',
    sourcemap: false,
    chunkSizeWarningLimit: 900,
    rolldownOptions: {
      onLog(level, log, handler) {
        // @xyflow/react ships React Compiler output whose "use no memo"
        // directive is meaningless once bundled: drop that known notice only.
        if (log.code === 'MODULE_LEVEL_DIRECTIVE' && log.id?.includes('/node_modules/')) return
        handler(level, log)
      },
      output: {
        codeSplitting: {
          groups: vendorGroups,
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: false,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
    restoreMocks: true,
  },
})
