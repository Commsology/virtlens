import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle fires every VM check at least once.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Health view counts the findings, lists them worst first and opens one to its impact and fix', async ({ page }) => {
  await page.goto('/health');
  await expect(page.getByRole('heading', { level: 1, name: 'Health' })).toBeVisible();
  await expect(page.getByRole('tab', { name: /^Error \(\d+\)/ })).toBeVisible();
  await expect(page.getByRole('tab', { name: /^Warning \(\d+\)/ })).toBeVisible();
  await expect(page.getByRole('tab', { name: /^Info \(\d+\)/ })).toBeVisible();
  await expect(page.getByText('Some checks could not tell')).toBeVisible();
  const first = page.locator('tbody tr').first();
  await expect(first).toContainText('Error');
  await first.getByRole('button', { name: /expand/i }).click();
  await expect(page.getByText('Impact', { exact: true })).toBeVisible();
  await expect(page.getByText('Fix', { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Documentation' })).toHaveAttribute('href', /^https:\/\/(kubevirt|kubernetes)\.io\//);
});

test('a severity tab and a namespace keep their place in the address, and a finding opens its VM', async ({ page }) => {
  await page.goto('/health');
  await page.getByRole('tab', { name: /^Warning/ }).click();
  await expect(page).toHaveURL(/severity=warning/);
  await page.getByLabel('Namespace').selectOption('prod');
  await expect(page).toHaveURL(/ns=prod/);
  // Only a finding about a VM links to it; one about a node, a claim or an alert has no VM to open.
  await page.getByLabel('Type').selectOption('vm');
  await expect(page).toHaveURL(/kind=vm/);
  const rows = page.locator('tbody tr.cds--parent-row');
  expect(await rows.count()).toBeGreaterThan(0);
  await rows.first().getByRole('link').first().click();
  await expect(page).toHaveURL(/\/vms\?filter=namespace:eq:prod&filter=name:eq:/);
  await expect(page.getByRole('heading', { level: 1, name: 'VMs' })).toBeVisible();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`no serious or critical axe violations on Health in the ${scheme} theme, with a row open`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/health');
    await page.locator('tbody tr').first().getByRole('button', { name: /expand/i }).click();
    await expect(page.getByText('Impact', { exact: true })).toBeVisible();
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}
