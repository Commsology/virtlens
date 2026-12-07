import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The storage tables need a bundle that has storage, so this server reads the generated demo bundle.
test.use({ baseURL: 'http://127.0.0.1:8183' });

const headers = (page: import('@playwright/test').Page) => page.locator('.cds--table-header-label').allTextContents();

test('the Storage table lists each class and says which classes share a Ceph pool', async ({ page }) => {
  await page.goto('/storageClasses');
  await expect(page.getByRole('heading', { level: 1, name: 'Storage' })).toBeVisible();
  expect(await headers(page)).toEqual(['Storage class', 'Provisioner', 'Default', 'Virtualization default', 'PVCs', 'Requested', 'Shares pool with']);
  // Four classes, and the hostpath class of data/etl-01's spool disk (T50).
  await expect(page.locator('tbody tr')).toHaveCount(5);
  const plain = page.locator('tbody tr').filter({ has: page.locator('td:first-child', { hasText: /^ocs-storagecluster-ceph-rbd$/ }) });
  await expect(plain).toHaveCount(1);
  await expect(plain).toContainText('ocs-storagecluster-ceph-rbd-virtualization');
});

test('the PVCs table shows each claim with its category and whether it is an orphan', async ({ page }) => {
  await page.goto('/pvcs');
  await expect(page.getByRole('heading', { level: 1, name: 'PVCs' })).toBeVisible();
  expect(await headers(page)).toEqual(['Namespace', 'PVC', 'Status', 'Capacity', 'Storage class', 'Category', 'VM', 'Orphan', 'Created']);
  expect(await page.locator('tbody tr').count()).toBeGreaterThan(10);
});

test('a claim of a migration in flight shows Review, never Yes', async ({ page }) => {
  await page.goto('/pvcs?filter=orphan:eq:Review');
  await expect(page.locator('tbody tr').first()).toBeVisible();
  await expect(page.locator('tbody tr').first()).toContainText('Review');
  await page.goto('/pvcs?filter=orphan:eq:Yes');
  const rows = page.locator('tbody tr');
  expect(await rows.count()).toBeGreaterThan(0);
  await expect(rows.filter({ hasText: 'migration' })).toHaveCount(0);
});

test('a storage class in the PVCs table opens the page of that class', async ({ page }) => {
  await page.goto('/pvcs');
  const link = page.locator('tbody tr').first().getByRole('link', { name: /^(ocs|ibmc)-/ });
  const name = await link.textContent();
  await link.click();
  await expect(page).toHaveURL(new RegExp(`/storageClasses/${name}$`));
  await expect(page.getByRole('region', { name: 'Details' })).toContainText(name!);
});

test('the DataVolumes table shows phase, progress and source', async ({ page }) => {
  await page.goto('/dataVolumes');
  await expect(page.getByRole('heading', { level: 1, name: 'DataVolumes' })).toBeVisible();
  expect(await headers(page)).toEqual(['Namespace', 'DataVolume', 'Phase', 'Progress', 'Source', 'Storage class', 'Size', 'VM', 'Restarts']);
  await expect(page.getByRole('row').filter({ hasText: 'Failed' }).first()).toBeVisible();
});

test('the Images table shows each golden image with its import schedule', async ({ page }) => {
  await page.goto('/images');
  await expect(page.getByRole('heading', { level: 1, name: 'Images' })).toBeVisible();
  expect(await headers(page)).toEqual(['Namespace', 'Image', 'Ready', 'Source kind', 'Source', 'Size', 'Import schedule', 'Last import', 'VMs using it']);
  expect(await page.locator('tbody tr').count()).toBeGreaterThanOrEqual(3);
});

for (const scheme of ['light', 'dark'] as const) {
  for (const view of ['storageClasses', 'pvcs', 'dataVolumes', 'images']) {
    test(`the ${view} table has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`/${view}`);
      await expect(page.locator('tbody tr').first()).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
}
