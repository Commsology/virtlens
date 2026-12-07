/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react()],
  // Carbon's SCSS names its fonts '~@ibm/plex/...' (a webpack form); point that at the package.
  resolve: {
    alias: [
      {
        find: /^~@ibm\/plex/,
        replacement: fileURLToPath(new URL('./node_modules/@ibm/plex', import.meta.url)),
      },
    ],
  },
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test-setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
    testTimeout: 15000,
  },
});
