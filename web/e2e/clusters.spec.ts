import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page, type Route } from '@playwright/test';

// Two things are tested here. A server started with a clusters file (virtlens serve --login
// --clusters-file) is real, with no cluster behind it. The switcher and the all-clusters views
// need a signed-in session, so they run on the demo server with the session and the all-clusters
// answers replaced; the real answers of a server of several clusters are tested against fake
// clusters in the Go tests.
const CLUSTERS = 'http://127.0.0.1:8187';

test.describe('a server of several clusters, signed out', () => {
  test.use({ baseURL: CLUSTERS });

  test('the sign-in page offers the clusters by name and asks for no address', async ({ page }) => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
    const choose = page.getByLabel('Cluster', { exact: true });
    await expect(choose.locator('option')).toHaveText(['east', 'west']);
    await expect(page.getByLabel('API address')).toHaveCount(0);
    await expect(page.getByLabel(/Cluster CA certificate/)).toHaveCount(0);
  });

  test('a request must name a cluster, and one that is not configured is refused', async ({ request }) => {
    expect((await request.get('/api/v1/tables/vms')).status()).toBe(400);
    expect((await request.get('/api/v1/tables/vms?cluster=nope')).status()).toBe(404);
    const unsigned = await request.get('/api/v1/tables/vms?cluster=east');
    expect(unsigned.status()).toBe(401);
    expect((await unsigned.json()).cluster).toBe('east');
    expect((await request.get('/api/v1/tables/vms?cluster=all')).status()).toBe(401);
    const session = await request.get('/api/v1/session');
    expect(session.status()).toBe(200);
    const body = await session.text();
    expect(body).not.toContain('127.0.0.1');
    expect(JSON.parse(body).clusters.map((c: { name: string }) => c.name)).toEqual(['east', 'west']);
  });

  test('a cluster that cannot be reached gives a plain message and the token is not kept', async ({ page }) => {
    await page.goto('/');
    await page.getByLabel('Cluster', { exact: true }).selectOption('west');
    await page.getByLabel('Token', { exact: true }).fill('sha256~not-a-real-token');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByText(/could not sign in to that address/i)).toBeVisible();
    const stored = await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }) + location.href);
    expect(stored).not.toContain('not-a-real-token');
  });

  for (const scheme of ['light', 'dark'] as const) {
    test(`the sign-in page has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto('/');
      await expect(page.getByLabel('Cluster', { exact: true })).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
});

const session = (signedIn: string[]) => ({
  cluster: { name: signedIn[0] ?? '' },
  demo: false,
  multiCluster: true,
  clusters: ['east', 'west', 'lab'].map((name) => ({
    name,
    signedIn: signedIn.includes(name),
    ...(signedIn.includes(name) ? { user: { name: 'alice', groups: [] }, csrfToken: `csrf-${name}`, state: 'idle' } : {}),
  })),
  summary: { vms: { known: 29, clustersCounted: signedIn.length, clustersTotal: 3 } },
});

// The demo server's own answer, or nothing when the page has moved on and dropped the request.
async function demoJson(route: Route) {
  try {
    return await (await route.fetch()).json();
  } catch {
    await route.abort().catch(() => undefined);
    return null;
  }
}

// The demo server answers the data; this puts a server of several clusters in front of it.
async function severalClusters(page: Page, signedIn: string[]) {
  await page.route('**/api/v1/session', (route) => route.fulfill({ json: session(signedIn) }));
  await page.route('**/api/v1/status**', (route) => route.fulfill({ status: 400, json: { error: 'This view shows one cluster at a time. Choose a cluster.' } }));
  await page.route('**/api/v1/tables?**', async (route) => {
    const body = await demoJson(route);
    if (!body) return;
    if (new URL(route.request().url()).searchParams.get('cluster') === 'all') {
      for (const t of body.tables) t.columns.unshift({ key: 'cluster', label: 'Cluster', type: 'string', filter: 'enum', default: true, sort: true });
    }
    await route.fulfill({ json: body });
  });
  await page.route('**/api/v1/tables/vms?**', async (route) => {
    const body = await demoJson(route);
    if (!body) return;
    if (new URL(route.request().url()).searchParams.get('cluster') === 'all') {
      const east = body.rows.slice(0, 3).map((r: { id: string; cells: object }) => ({ id: `east/${r.id}`, cells: { cluster: 'east', ...r.cells } }));
      const west = body.rows.slice(3, 5).map((r: { id: string; cells: object }) => ({ id: `west/${r.id}`, cells: { cluster: 'west', ...r.cells } }));
      body.rows = [...east, ...west];
      body.total = body.unfilteredTotal = 5;
      body.facets.cluster = { east: 3, west: 2 };
      body.state = 'partial';
      body.clusters = [
        { name: 'east', state: 'ok', rows: 3 },
        { name: 'west', state: 'ok', rows: 2 },
        { name: 'lab', state: 'not_signed_in', message: 'You are not signed in to this cluster.', rows: null },
      ];
    }
    await route.fulfill({ json: body });
  });
}

test.describe('the cluster switcher and the all-clusters views', () => {
  test('the switcher is reached with the keyboard and changes the cluster', async ({ page }) => {
    await severalClusters(page, ['east', 'west']);
    await page.goto('/vms');
    const switcher = page.getByLabel('Switch cluster');
    await expect(switcher).toBeVisible();
    await switcher.focus();
    await expect(switcher).toBeFocused();
    const asked = page.waitForRequest((r) => r.url().includes('/api/v1/tables/vms') && r.url().includes('cluster=west'));
    await page.keyboard.press('ArrowDown');
    await expect(switcher).toHaveValue('west');
    await asked;
  });

  test('all clusters: a Cluster column, and the cluster that is not signed in is named with a way to sign in', async ({ page }) => {
    await severalClusters(page, ['east', 'west']);
    await page.goto('/vms');
    await page.getByLabel('Switch cluster').selectOption('all');
    await expect(page.getByRole('columnheader', { name: /Cluster/ })).toBeVisible();
    await expect(page.getByText('Not every cluster is in this table')).toBeVisible();
    await expect(page.getByText(/lab: not signed in/)).toBeVisible();
    await page.getByRole('button', { name: 'Sign in to lab' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
    await expect(page.getByLabel('Cluster', { exact: true })).toHaveValue('lab');
  });

  for (const scheme of ['light', 'dark'] as const) {
    test(`the switcher, the all-clusters table and the overview have no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await severalClusters(page, ['east', 'west']);
      const scan = async () => {
        const { violations } = await new AxeBuilder({ page }).analyze();
        expect(violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
      };
      await page.goto('/vms');
      await expect(page.getByLabel('Switch cluster')).toBeVisible();
      await scan();
      await page.getByLabel('Switch cluster').selectOption('all');
      await expect(page.getByText('Not every cluster is in this table')).toBeVisible();
      await scan();
      await page.goto('/dashboard');
      await page.getByLabel('Switch cluster').selectOption('all');
      await expect(page.getByText('This page shows one cluster at a time')).toBeVisible();
      await scan();
      await page.getByLabel('Switch cluster').selectOption('lab');
      await expect(page.getByLabel('Cluster', { exact: true })).toHaveValue('lab');
      await scan();
    });
  }

  test('health and a report of all clusters side by side: each cluster on its line, the sum says which it covers, and no axe violations', async ({ page }) => {
    const health = (error: number) => ({ counts: { error, warning: 0, info: 0 }, total: error, findings: [], notices: [], kinds: [], namespaces: [] });
    await severalClusters(page, ['east', 'west']);
    await page.route('**/api/v1/clusters/health', (route) =>
      route.fulfill({
        json: {
          clusters: [
            { name: 'east', state: 'ok', health: health(3) },
            { name: 'west', state: 'slow', message: 'This cluster did not answer in time (20s), so it is not in this view.', health: null },
            { name: 'lab', state: 'not_signed_in', message: 'You are not signed in to this cluster.', health: null },
          ],
          answered: 1, clustersTotal: 3, notAnswered: 2, counts: { error: 3, warning: 0, info: 0 }, findings: 3, noticeCount: 0,
          covers: 'Covers 1 of 3 clusters. Not covered: west (did not answer), lab (not signed in).',
        },
      }),
    );
    await page.route('**/api/v1/clusters/reports/capacity', (route) =>
      route.fulfill({
        json: {
          id: 'capacity', title: 'Capacity headroom', answered: 1, clustersTotal: 2, notAnswered: 1, covers: 'Covers 1 of 2 clusters. Not covered: west (did not answer).',
          clusters: [
            { name: 'east', state: 'ok', report: { id: 'capacity', title: 'Capacity headroom', notes: [], thresholds: [], summary: { cards: [{ id: 'vms', label: 'VMs', value: 12 }], lists: [] } } },
            { name: 'west', state: 'slow', message: 'This cluster did not answer in time (20s), so it is not in this view.', report: null },
          ],
        },
      }),
    );
    await page.goto('/health');
    await page.getByLabel('Switch cluster').selectOption('all');
    await expect(page.getByText('2 of 3 clusters are not in this view')).toBeVisible();
    await expect(page.getByTestId('health-west')).toContainText('Did not answer');
    await expect(page.getByTestId('health-sum')).toContainText('1 of 3');
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    }
    await page.goto('/capacity');
    await expect(page.getByTestId('across-vms')).toContainText('12');
    const { violations } = await new AxeBuilder({ page }).analyze();
    expect(violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
  });
});
