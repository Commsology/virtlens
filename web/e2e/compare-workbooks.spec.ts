import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { rvtoolsFile } from './rvtoolsFile';

// The older workbook is the demo cluster's own export. The newer one is written by hand:
// one VM that keeps a demo VM's UID under a new name, and one VM that is new.
async function files(page: Page) {
  const older = await (await page.request.get('/api/v1/export.xlsx')).body();
  const first = (await (await page.request.get('/api/v1/tables/vms?pageSize=1')).json()).rows[0].cells;
  const newer = rvtoolsFile(
    [
      ['VM', 'Namespace', 'UID'],
      [`${first.name}-renamed`, first.namespace, first.uid],
      ['brand-new-vm', 'prod', 'uid-brand-new'],
    ],
    'Virtual machines',
  );
  return { older, newer, renamed: `${first.namespace}/${first.name}-renamed` };
}

async function compare(page: Page) {
  const f = await files(page);
  await page.goto('/compare-workbooks');
  await expect(page.getByText(/are not saved/)).toBeVisible();
  const inputs = page.locator('input[type="file"]');
  await expect(inputs.first()).toBeEnabled(); // the page waits for its token
  await inputs.nth(0).setInputFiles({ name: 'monday.xlsx', mimeType: 'application/octet-stream', buffer: f.older });
  await inputs.nth(1).setInputFiles({ name: 'tuesday.xlsx', mimeType: 'application/octet-stream', buffer: f.newer });
  await page.getByRole('button', { name: 'Compare' }).click();
  await expect(page.getByLabel('Summary')).toBeVisible();
  return f;
}

test('two workbooks are compared by UID and the differences are listed', async ({ page }) => {
  const f = await compare(page);
  await expect(page.getByRole('table', { name: 'Added VMs' }).getByText('prod/brand-new-vm')).toBeVisible();
  const changed = page.getByRole('table', { name: 'Changed VMs' });
  const row = changed.getByRole('row', { name: new RegExp(f.renamed) });
  await row.getByRole('button', { name: /expand/i }).click();
  await expect(page.getByRole('table', { name: `Changes to ${f.renamed}` })).toBeVisible();
  await expect(page.getByText(/Columns not in the newer workbook/)).toBeVisible(); // the hand-made file has three columns
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the Compare workbooks page, empty and with a result, has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/compare-workbooks');
    await expect(page.getByText(/are not saved/)).toBeVisible();
    await expect(page.locator('input[type="file"]').first()).toBeEnabled(); // a disabled uploader is dimmed, which axe reads as low contrast
    const check = async (state: string) => {
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, `${state}: ${JSON.stringify(bad.map((v) => v.id))}`).toEqual([]);
    };
    await check('empty');
    await compare(page);
    await check('result');
  });
}
