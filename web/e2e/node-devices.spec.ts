import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// These tables need the generated demo bundle: it has NMState node states, CD-ROM drives and devices.
test.use({ baseURL: 'http://127.0.0.1:8183' });

const headers = (page: import('@playwright/test').Page) => page.locator('.cds--table-header-label').allTextContents();

test('the Node interfaces table shows every interface of every node, with bonds and bridges', async ({ page }) => {
  await page.goto('/nodeNics');
  await expect(page.getByRole('heading', { level: 1, name: 'Node interfaces' })).toBeVisible();
  expect(await headers(page)).toEqual(['Node', 'Interface', 'Type', 'State', 'MAC address', 'MTU', 'Speed', 'IPv4']);
  await expect(page.getByText('1–25 of 39 items')).toBeVisible();
  await page.goto('/nodeNics?filter=type:eq:bond');
  await expect(page.locator('tbody tr')).toHaveCount(4);
  await page.goto('/nodeNics?filter=node:eq:node-6');
  // node-6 has no second card, which is why the demo's bridge policy fails there.
  await expect(page.locator('tbody tr')).toHaveCount(2);
  await expect(page.locator('tbody')).not.toContainText('eth1');
});

test('a node cell links to the page of that node', async ({ page }) => {
  await page.goto('/nodeNics?filter=node:eq:node-2');
  await page.getByRole('link', { name: 'node-2' }).first().click();
  await expect(page).toHaveURL(/\/nodes\/node-2$/);
  await expect(page.getByRole('region', { name: 'Details' })).toContainText('node-2');
});

test('the CD-ROMs table shows each drive with its tray and where its image came from', async ({ page }) => {
  await page.goto('/cdroms');
  await expect(page.getByRole('heading', { level: 1, name: 'CD-ROMs' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Drive', 'Bus', 'Volume type', 'Volume', 'Image', 'Tray', 'Hot-plug']);
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(2);
  const iso = rows.filter({ hasText: 'dev-03' });
  await expect(iso).toContainText('open');
  await expect(iso).toContainText('ubuntu-24.04.2-live-server-amd64.iso');
  await expect(rows.filter({ hasText: 'dev-04' })).toContainText('quay.io/containerdisks/fedora:42');
});

test('the Passed-through devices table says which device the cluster no longer permits', async ({ page }) => {
  await page.goto('/devices');
  await expect(page.getByRole('heading', { level: 1, name: 'Passed-through devices' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Kind', 'Name', 'Resource', 'Node', 'Permitted']);
  await expect(page.locator('tbody tr')).toHaveCount(4);
  await page.goto('/devices?filter=permitted:eq:No');
  const row = page.locator('tbody tr');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('legacy-app');
  await expect(row).toContainText('vendor.example/hsm');
});

for (const path of ['/nodeNics', '/cdroms', '/devices']) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`${path} has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(path);
      await expect(page.locator('tbody tr').first()).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
}
