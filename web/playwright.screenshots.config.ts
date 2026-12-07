import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
import { VIEWPORT } from './screenshots/shots';

// The manual's screenshots. This is not part of `make e2e`: run it with `make screenshots`, which writes the
// pictures into docs/manual/images, or with `make screenshots-check`, which takes them again and compares them with
// the committed ones. Four servers: the built-in demo, the demo bundle (which has nodes), the cleaned lab bundle,
// and the sign-in page with no cluster behind it. Ports are apart from those of the end-to-end tests.
const [demo, bundle, lab, login] = [8191, 8192, 8193, 8194];
const server = (port: number, args: string) => ({
  command: `../virtlens serve ${args} --port ${port}`,
  url: `http://127.0.0.1:${port}/healthz`,
  reuseExistingServer: false,
});

export default defineConfig({
  testDir: './screenshots',
  testMatch: '*.spec.ts',
  workers: 1,
  fullyParallel: false,
  reporter: 'list',
  // In check mode a picture is compared with the committed file of the same name, with a tolerance of 0.1% of pixels.
  snapshotPathTemplate: `${fileURLToPath(new URL('../docs/manual/images/', import.meta.url))}{arg}{ext}`,
  expect: { toMatchSnapshot: { maxDiffPixelRatio: 0.001 } },
  use: {
    viewport: VIEWPORT,
    colorScheme: 'light',
    locale: 'en-GB',
    timezoneId: 'UTC',
    deviceScaleFactor: 1,
    reducedMotion: 'reduce',
  },
  webServer: [
    server(demo, '--demo'),
    server(bundle, '--fixture ../fixtures/demo/demo.tar.gz'),
    server(lab, '--fixture ../fixtures/lab-2026-11-21.tar.gz'),
    server(login, '--login'),
  ],
});
