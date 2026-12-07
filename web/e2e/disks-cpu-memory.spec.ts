import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// These tables need a bundle with volumes, nodes and the cluster setting, so this server reads the generated demo bundle.
test.use({ baseURL: 'http://127.0.0.1:8183' });

const headers = (page: import('@playwright/test').Page) => page.locator('.cds--table-header-label').allTextContents();

test('the Disks table shows each volume, and flags the one that was hot-plugged', async ({ page }) => {
  await page.goto('/disks');
  await expect(page.getByRole('heading', { level: 1, name: 'Disks' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Disk', 'Bus', 'Volume type', 'PVC', 'Storage class', 'Capacity', 'Read IOPS', 'Write IOPS', 'Hot-plug']);
  await page.goto('/disks?filter=hotplug:eq:Yes');
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText('db-01');
  await expect(rows.first()).toContainText('scratch');
});

test('a claim that is still binding shows the size that was asked for, never 0 B', async ({ page }) => {
  await page.goto('/disks?q=pending-01');
  const row = page.getByRole('row').filter({ hasText: 'pending-01' });
  await expect(row).toHaveCount(2); // the volume and its cloud-init disk
  await expect(row.first()).not.toContainText('0 B');
  await expect(row.first()).toContainText('GiB');
});

test('a VM cell links to the page of that VM', async ({ page }) => {
  await page.goto('/disks?q=db-01');
  const link = page.getByRole('row').filter({ hasText: 'db-01' }).first().getByRole('link', { name: 'db-01' });
  await link.click();
  await expect(page).toHaveURL(/\/vms\/prod\/db-01$/);
  await expect(page.getByRole('heading', { level: 1, name: 'db-01' })).toBeVisible();
});

test('the CPU table shows the topology each VM runs with', async ({ page }) => {
  await page.goto('/cpu');
  await expect(page.getByRole('heading', { level: 1, name: 'CPU' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Sockets', 'Cores', 'Threads', 'vCPUs', 'CPU model', 'CPU used', 'CPU ready %']);
  await page.goto('/cpu?q=batch-01');
  const row = page.getByRole('row').filter({ hasText: 'batch-01' });
  await expect(row).toContainText('2'); // hot-plugged to two sockets
});

test('the Memory table shows the memory each guest has', async ({ page }) => {
  await page.goto('/memory');
  await expect(page.getByRole('heading', { level: 1, name: 'Memory' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Memory', 'Memory used']);
  await expect(page.locator('tbody tr').first()).toBeVisible();
});

for (const path of ['/disks', '/cpu', '/memory']) {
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
