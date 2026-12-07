import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The snapshot tables need the generated demo bundle, which has volume snapshots, contents and orphans.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Snapshots table lists VM snapshots and volume snapshots, and links a volume snapshot to the VM snapshot that manages it', async ({ page }) => {
  await page.goto('/snapshots');
  await expect(page.getByRole('heading', { level: 1, name: 'Snapshots' })).toBeVisible();
  const headers = await page.locator('.cds--table-header-label').allTextContents();
  expect(headers).toEqual([
    'Name', 'Namespace', 'Kind', 'VM', 'Ready', 'Age', 'Size', 'Source claim', 'Snapshot class', 'Deletion policy', 'Managed by VM snapshot', 'Indications', 'Error',
  ]);
  await expect(page.getByText('1–20 of 20 items')).toBeVisible();
  const failed = page.getByRole('row').filter({ hasText: 'legacy-app-snap-7' });
  await expect(failed).toContainText('Not ready');
  await expect(failed).toContainText('failed to take snapshot: volume snapshot class not found');
  const managed = page.getByRole('row').filter({ hasText: 'build-01-rootdisk' }).filter({ hasText: 'VolumeSnapshot' });
  await managed.getByRole('link', { name: 'build-01-snap-6' }).click();
  await expect(page).toHaveURL(/\/snapshots\?filter=name:eq:build-01-snap-6$/);
  await expect(page.locator('.cds--data-table-container tbody tr')).toHaveCount(1);
  await expect(page.locator('.cds--data-table-container tbody tr')).toContainText('Online, GuestAgent');
});

test('the orphaned contents table says which contents free space when deleted and which do not', async ({ page }) => {
  await page.goto('/snapshotContents');
  await expect(page.getByRole('heading', { level: 1, name: 'Orphaned snapshot contents' })).toBeVisible();
  await expect(page.locator('.cds--data-table-container tbody tr')).toHaveCount(8);
  const retain = page.locator('.cds--data-table-container').getByRole('row').filter({ hasText: 'prod/db-01-nightly-7' });
  await expect(retain).toContainText('No');
  await expect(retain).toContainText('100 GiB');
  const stuck = page.locator('.cds--data-table-container').getByRole('row').filter({ hasText: 'dev/build-01-snap' });
  await expect(stuck).toContainText('Yes');
  const waiting = page.locator('.cds--data-table-container').getByRole('row').filter({ hasText: 'data/restore-source' });
  await expect(waiting).toContainText('Waiting to be bound');
  await expect(waiting).not.toContainText('Yes');
  const dying = page.locator('.cds--data-table-container').getByRole('row').filter({ hasText: 'dev/scratch-snap' });
  await expect(dying).toContainText('Being deleted');
  await expect(dying).not.toContainText('Yes');
  const noSize = page.locator('.cds--data-table-container').getByRole('row').filter({ hasText: 'ml-sandbox/gpu-01-before-resize' });
  // A content with no recorded size shows a dash for its size, never 0 B.
  await expect(noSize.getByRole('cell').filter({ hasText: /^–$/ }).first()).toBeVisible();
  await expect(noSize).not.toContainText('0 B');
});

test('the totals by class, driver and namespace follow the filter chosen', async ({ page }) => {
  await page.goto('/snapshotContents');
  const driver = page.getByRole('table', { name: 'Totals by Driver' });
  await expect(driver.getByRole('row')).toHaveCount(4);
  await expect(page.getByRole('table', { name: 'Totals by Snapshot class' })).toBeVisible();
  await expect(page.getByRole('table', { name: 'Totals by Source namespace' })).toBeVisible();
  const ml = page.getByRole('table', { name: 'Totals by Source namespace' }).getByRole('row').filter({ hasText: 'ml-sandbox' });
  await expect(ml).toContainText('not known for 1');
  await page.goto('/snapshotContents?filter=freesSpace:eq:Yes');
  await expect(page.locator('.cds--data-table-container tbody tr')).toHaveCount(2);
  const filtered = page.getByRole('table', { name: 'Totals by Driver' });
  await expect(filtered.getByRole('row')).toHaveCount(3);
  await expect(filtered.getByRole('row').filter({ hasText: 'openshift-storage.rbd.csi.ceph.com' })).toContainText('50 GiB');
  await expect(filtered.getByRole('row').filter({ hasText: 'vpc.block.csi.ibm.io' })).toHaveCount(0);
});

test.describe('the three summaries at 1440 px', () => {
  test.use({ viewport: { width: 1440, height: 1000 } });
  for (const scheme of ['light', 'dark'] as const) {
    test(`stack, none scrolls sideways, and a size reads on one line in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto('http://127.0.0.1:8184/snapshotContents');
      const names = ['Snapshot class', 'Driver', 'Source namespace'];
      const boxes = [];
      for (const n of names) {
        const table = page.getByRole('table', { name: `Totals by ${n}` });
        await expect(table).toBeVisible();
        const area = page.getByRole('region', { name: new RegExp(`^Totals by ${n}`) });
        expect(await area.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
        const size = table.getByRole('row').nth(1).getByRole('cell').nth(2);
        await expect(size).toHaveText('not known for 6');
        expect((await size.boundingBox())!.height).toBeLessThan(40);
        boxes.push((await table.boundingBox())!);
      }
      for (let i = 1; i < boxes.length; i++) expect(Math.abs(boxes[i].x - boxes[0].x)).toBeLessThan(2);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    });
  }
});

for (const view of ['snapshots', 'snapshotContents']) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`the ${view} table has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`/${view}`);
      await expect(page.locator('.cds--data-table-container tbody tr').first()).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
}
