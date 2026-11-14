// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import { bundlePackages } from './bundle-packages.mjs'

export default defineConfig({
  plugins: [bundlePackages()],
  build: {
    // The built client is vendored into the Go package that embeds it
    // (internal/webui/dist), so the server ships as a single binary.
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
        headers: { 'X-Forwarded-User': 'dev' },
      },
    },
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts'],
  },
})
