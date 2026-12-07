import { defineConfig } from '@playwright/test';

// Two servers, both on loopback, both stopped by Playwright when the run ends: `virtlens serve` on a fixture
// bundle (the API) and the harness page, which forwards the console proxy's path to it.
const backEndPort = Number(process.env.VIRTLENS_PORT ?? 11730);
const harnessPort = Number(process.env.HARNESS_PORT ?? 11731);
const binary = process.env.VIRTLENS_BIN ?? '../../virtlens';
const fixture = process.env.VIRTLENS_FIXTURE ?? '../../fixtures/lab-2026-11-21.tar.gz';

export default defineConfig({
  testDir: '.',
  timeout: 120_000,
  workers: 4,
  reporter: [['list']],
  use: { baseURL: `http://127.0.0.1:${harnessPort}`, browserName: 'chromium', deviceScaleFactor: 1 },
  webServer: [
    {
      command: `${binary} serve --fixture ${fixture} --bind 127.0.0.1 --port ${backEndPort}`,
      url: `http://127.0.0.1:${backEndPort}/api/v1/tables`,
      reuseExistingServer: false,
      timeout: 60_000,
      stderr: 'ignore',
    },
    {
      command: `node server.mjs ${harnessPort} http://127.0.0.1:${backEndPort}`,
      url: `http://127.0.0.1:${harnessPort}/virtlens`,
      reuseExistingServer: false,
    },
  ],
});
