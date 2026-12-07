import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The generated demo bundle: every demo VM with a connected agent has guest answers recorded.
test.use({ baseURL: 'http://127.0.0.1:8183' });

const headers = (page: Page) => page.locator('.cds--table-header-label').allTextContents();

test('the Guest file systems table lists each file system the guest agents reported, with sizes and free space', async ({ page }) => {
  await page.goto('/partitions');
  await expect(page.getByRole('heading', { level: 1, name: 'Guest file systems' })).toBeVisible();
  expect(await headers(page)).toEqual(['VM', 'Namespace', 'Mount point', 'Type', 'Disk', 'Capacity', 'Used', 'Free %', 'Source', 'Note']);
  await page.goto('/partitions?filter=vm:eq:web-01&filter=namespace:eq:prod');
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: '/boot' })).toContainText('1 GiB');
  await expect(rows.first()).toContainText('Guest agent');
});

test('a VM that is not running, and one whose agent is not connected, are one row with a note each, not missing', async ({ page }) => {
  await page.goto('/partitions?filter=vm:eq:report-01');
  await expect(page.locator('tbody tr')).toHaveCount(1);
  await expect(page.locator('tbody tr')).toContainText('VM not running');
  await page.goto('/partitions?filter=vm:eq:legacy-app');
  await expect(page.locator('tbody tr')).toHaveCount(1);
  await expect(page.locator('tbody tr')).toContainText('Guest agent not connected');
});

test('the VM page shows the guest OS, users and file systems', async ({ page }) => {
  await page.goto('/vms/prod/web-01');
  const block = page.getByRole('region', { name: 'Guest details' });
  await expect(block.getByText('Operating system')).toBeVisible();
  await expect(block).toContainText('Red Hat Enterprise Linux 9.6');
  await expect(block).toContainText('Agent version');
  await expect(block.getByRole('table', { name: 'Logged-in users' })).toBeVisible();
  await expect(block.getByRole('table', { name: 'Guest file systems' }).getByRole('row', { name: /\/boot/ })).toBeVisible();
});

test('the VM page of a stopped VM says why there is no guest data', async ({ page }) => {
  await page.goto('/vms/prod/report-01');
  await expect(page.getByRole('region', { name: 'Guest details' })).toContainText('VM not running');
});

for (const path of ['/partitions', '/vms/prod/web-01']) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`${path} has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(path);
      await expect(path === '/partitions' ? page.locator('tbody tr').first() : page.getByRole('table', { name: 'Guest file systems' })).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
}
