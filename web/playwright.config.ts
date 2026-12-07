import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { defineConfig } from '@playwright/test';

const port = 8181;
const signInPort = 8182;
const fixturePort = 8183;
const labPort = 8184;
const sixtyPort = 8185;
const largePort = 8186;
const clustersPort = 8187;
const sixtyBundle = join(tmpdir(), 'virtlens-60-nodes.tar.gz');
const largeBundle = join(tmpdir(), 'virtlens-2000-vms.tar.gz');

export default defineConfig({
  testDir: './e2e',
  reporter: process.env.CI ? 'github' : 'list',
  use: { baseURL: `http://127.0.0.1:${port}` },
  webServer: [
    {
      command: `../virtlens serve --demo --port ${port}`,
      url: `http://127.0.0.1:${port}/healthz`,
      reuseExistingServer: false,
    },
    {
      // The generated demo bundle read as a fixture: it has nodes, which --demo's hand-written sample lacks.
      command: `../virtlens serve --fixture ../fixtures/demo/demo.tar.gz --port ${fixturePort}`,
      url: `http://127.0.0.1:${fixturePort}/healthz`,
      reuseExistingServer: false,
    },
    {
      // The lab cluster's recorded bundle, which has metrics: node load is known.
      command: `../virtlens serve --fixture ../fixtures/lab-2026-11-21.tar.gz --port ${labPort}`,
      url: `http://127.0.0.1:${labPort}/healthz`,
      reuseExistingServer: false,
    },
    {
      // The demo bundle on sixty nodes with node metrics, generated for the dashboard's size test.
      command: `cd .. && go run ./tools/genestate 60 ${sixtyBundle} && ./virtlens serve --fixture ${sixtyBundle} --port ${sixtyPort}`,
      url: `http://127.0.0.1:${sixtyPort}/healthz`,
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      // The demo bundle grown to 2 000 VMs in 40 more namespaces, for the topology size test.
      command: `cd .. && go run ./tools/genvms 2000 ${largeBundle} && ./virtlens serve --fixture ${largeBundle} --port ${largePort}`,
      url: `http://127.0.0.1:${largePort}/healthz`,
      reuseExistingServer: false,
      timeout: 120_000,
    },
    {
      // The sign-in page, with no cluster behind it.
      command: `../virtlens serve --login --port ${signInPort}`,
      url: `http://127.0.0.1:${signInPort}/healthz`,
      reuseExistingServer: false,
    },
    {
      // The sign-in page of a server of two clusters, neither of which answers.
      command: `../virtlens serve --login --clusters-file e2e/clusters.yaml --port ${clustersPort}`,
      url: `http://127.0.0.1:${clustersPort}/healthz`,
      reuseExistingServer: false,
    },
  ],
});
