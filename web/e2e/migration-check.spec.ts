import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { rvtoolsFile } from './rvtoolsFile';

const file = () =>
  rvtoolsFile([
    ['VM', 'Powerstate', 'Template', 'CPUs', 'Memory', 'VM ID'],
    ['ARCHIVE-01', 'poweredOn', 'False', '2', '4096', 'vm-1'],
    ['ghost-vm', 'poweredOn', 'False', '4', '8192', 'vm-2'],
  ]);

const upload = (page: import('@playwright/test').Page) =>
  page.locator('input[type="file"]').setInputFiles({ name: 'vcenter.xlsx', mimeType: 'application/octet-stream', buffer: file() });

test('an RVTools file is matched to the demo cluster and read as a report', async ({ page }) => {
  await page.goto('/migration-check');
  await expect(page.getByText(/is not saved/)).toBeVisible();
  await upload(page);
  await expect(page.getByRole('heading', { name: 'Matched' })).toBeVisible();
  const matched = page.getByRole('table', { name: 'Matched VMs' });
  await expect(matched.getByRole('row', { name: /ARCHIVE-01.*name/ })).toBeVisible();
  const unmatched = page.getByRole('table', { name: 'VMware VMs not on the cluster' });
  await expect(unmatched.getByText('ghost-vm')).toBeVisible();
  await page.getByRole('button', { name: 'Clear file' }).click();
  await expect(page.getByRole('heading', { name: 'Matched' })).toBeHidden();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the Migration check page, empty and with a report, has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/migration-check');
    await expect(page.getByText(/is not saved/)).toBeVisible();
    await expect(page.locator('input[type="file"]')).toBeEnabled(); // a disabled uploader is dimmed, which axe reads as low contrast
    for (const state of ['empty', 'report']) {
      if (state === 'report') {
        await upload(page);
        await expect(page.getByRole('heading', { name: 'Matched' })).toBeVisible();
      }
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, `${state}: ${JSON.stringify(bad.map((v) => v.id))}`).toEqual([]);
    }
  });
}
