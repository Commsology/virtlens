import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

test('the Export menu saves the workbook under the cluster name and the minute', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('button', { name: 'Export' }).click();
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Workbook (all tables)' }).click(),
  ]);
  expect(download.suggestedFilename()).toMatch(/^virtlens-demo-cluster-\d{8}-\d{4}\.xlsx$/);
});

test('the Export menu saves this table as CSV', async ({ page }) => {
  await page.goto('/vms?filter=status:eq:Stopped');
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('button', { name: 'Export' }).click();
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'This table as CSV' }).click(),
  ]);
  expect(download.suggestedFilename()).toBe('vms.csv');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the open Export menu has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/vms');
    await expect(page.getByText('archive-01')).toBeVisible();
    await page.getByRole('button', { name: 'Export' }).click();
    await expect(page.getByRole('button', { name: 'Workbook (all tables)' })).toBeVisible();
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => v.id))).toEqual([]);
  });
}

test('Escape closes the Export panel and returns focus to the Export button', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByText('archive-01')).toBeVisible();
  const exportButton = page.getByRole('button', { name: 'Export', exact: true });
  await exportButton.click();
  const workbook = page.getByRole('button', { name: 'Workbook (all tables)' });
  await expect(workbook).toBeVisible();
  await workbook.focus();
  await page.keyboard.press('Escape');
  await expect(workbook).not.toBeInViewport();
  await expect(exportButton).toBeFocused();
});

test('a click on the page behind the Export panel closes it', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('button', { name: 'Export', exact: true }).click();
  const workbook = page.getByRole('button', { name: 'Workbook (all tables)' });
  await expect(workbook).toBeVisible();
  await page.getByText('archive-01').click();
  await expect(workbook).not.toBeInViewport();
});
