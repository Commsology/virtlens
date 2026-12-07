import { expect, test, type Page } from '@playwright/test';

const names = (page: Page) => page.locator('tbody tr td:first-child').allTextContents();

// The demo server tells the page to read again every 60 seconds, as a cluster
// would, so this runs in a real browser without one. The clock is faked so the
// test does not wait a minute.
test('auto-refresh keeps filter, sort, page and scroll position', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await page.clock.install();
  await page.goto('/vms?sort=memory:desc&filter=namespace:eq:prod&pageSize=10&page=1&q=');
  await expect(page.getByRole('heading', { level: 1, name: 'VMs' })).toBeVisible();
  await expect(page.getByText('db-01')).toBeVisible();
  const before = await names(page);
  expect(before.length).toBeGreaterThan(5);

  const scrolled = await page.evaluate(() => {
    window.scrollTo(0, 200);
    return window.scrollY;
  });
  expect(scrolled).toBeGreaterThan(50);
  const url = page.url();

  const reread = page.waitForRequest((r) => r.url().includes('/api/v1/tables/vms') && r.method() === 'GET');
  await page.clock.fastForward(61_000);
  const request = await reread;
  expect(request.url()).toContain('sort=memory%3Adesc');
  expect(request.url()).toContain('filter=namespace%3Aeq%3Aprod');
  await page.waitForResponse((r) => r.url().includes('/api/v1/tables/vms'));

  expect(page.url()).toBe(url);
  expect(await names(page)).toEqual(before);
  expect(await page.evaluate(() => window.scrollY)).toBe(scrolled);
  await expect(page.locator('[aria-busy="true"]')).toHaveCount(0);
});

test.describe('sign-in mode', () => {
  test.use({ baseURL: 'http://127.0.0.1:8182' });

  test('status and refresh need a session, and refresh is the only new POST', async ({ request }) => {
    const status = await request.get('/api/v1/status');
    expect(status.status()).toBe(401);
    expect(status.headers()['content-type']).toContain('application/json');
    expect((await request.post('/api/v1/refresh', { data: {} })).status()).toBe(401);
    expect((await request.put('/api/v1/refresh', { data: {} })).status()).toBe(405);
  });
});

test('the demo has a status but no refresh', async ({ request }) => {
  const status = await request.get('/api/v1/status');
  expect(status.status()).toBe(200);
  expect((await status.json()).refreshable).toBe(false);
  expect((await request.post('/api/v1/refresh', { data: {} })).status()).toBe(405);
});
