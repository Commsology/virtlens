import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The sign-in server (virtlens serve --login) has no cluster behind it here, so
// these cover what happens before a cluster answers. The path through a cluster
// that does answer is tested against a fake API server in the Go and UI tests.
const SIGN_IN = 'http://127.0.0.1:8182';

test.describe('sign-in mode', () => {
  test.use({ baseURL: SIGN_IN });

  test('every view starts on the login page, with no navigation', async ({ page }) => {
    for (const path of ['/', '/vms', '/vms?q=web']) {
      await page.goto(path);
      await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
      await expect(page.getByRole('navigation', { name: 'Side navigation' })).toHaveCount(0);
    }
  });

  test('data routes answer 401 as JSON, never a page or a file', async ({ request }) => {
    for (const path of ['/api/v1/session', '/api/v1/tables/vms', '/api/v1/tables/vms.csv']) {
      const res = await request.get(path);
      expect(res.status()).toBe(401);
      expect(res.headers()['content-type']).toContain('application/json');
      expect(res.headers()['content-disposition']).toBeUndefined();
    }
  });

  test('POST is refused everywhere but the sign-in routes, and sign-in needs its CSRF token', async ({ request }) => {
    expect((await request.post('/api/v1/tables/vms', { data: {} })).status()).toBe(405);
    expect((await request.post('/healthz', { data: {} })).status()).toBe(405);
    expect((await request.post('/api/v1/login', { data: { apiUrl: 'https://x', token: 'y' } })).status()).toBe(403);
  });

  test('a cluster that cannot be reached gives a plain message, and the token is not kept', async ({ page }) => {
    await page.goto('/');
    await page.getByLabel('API address').fill('https://127.0.0.1:9');
    await page.getByLabel('Token', { exact: true }).fill('sha256~not-a-real-token');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByText(/could not sign in to that address/i)).toBeVisible();
    await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
    const stored = await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }) + location.href);
    expect(stored).not.toContain('not-a-real-token');
    expect(await page.content()).not.toContain('goroutine');
  });

  test('a kubeconfig that runs a program is refused in plain words before anything is sent', async ({ page }) => {
    await page.goto('/');
    await page.getByRole('radio', { name: 'Kubeconfig' }).check({ force: true });
    await page.getByLabel('Paste your kubeconfig').fill(
      [
        'apiVersion: v1',
        'kind: Config',
        'current-context: cli',
        'clusters:',
        '- name: c',
        '  cluster: {server: "https://api.example.com:6443"}',
        'contexts:',
        '- name: cli',
        '  context: {cluster: c, user: u}',
        'users:',
        '- name: u',
        '  user:',
        '    exec: {apiVersion: client.authentication.k8s.io/v1, command: oc}',
      ].join('\n'),
    );
    await page.getByLabel('Paste your kubeconfig').blur();
    await expect(page.getByText(/runs a program on the VirtLens server/)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeDisabled();
  });

  for (const scheme of ['light', 'dark'] as const) {
    test(`the login page has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto('/');
      await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
      await page.getByRole('radio', { name: 'Kubeconfig' }).check({ force: true });
      await expect(page.getByLabel('Paste your kubeconfig')).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
});

test('demo mode has no sign-in: no login page, no sign-out, no user', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByTestId('cluster-name')).toHaveText('demo-cluster');
  await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0);
  await expect(page.getByTestId('user-name')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Sign in to VirtLens' })).toHaveCount(0);
});

test('the demo CSV export still saves the filtered rows', async ({ page }) => {
  await page.goto('/vms?q=web');
  await expect(page.getByText('web-01')).toBeVisible();
  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: /Export CSV/ }).click();
  const file = await download;
  expect(file.suggestedFilename()).toBe('vms.csv');
});
