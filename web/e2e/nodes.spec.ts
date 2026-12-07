import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The Nodes table needs a bundle with nodes, so this server reads the generated demo bundle.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Nodes table shows each host with capacity, load and overcommit', async ({ page }) => {
  await page.goto('/nodes');
  await expect(page.getByRole('heading', { level: 1, name: 'Nodes' })).toBeVisible();
  const headers = await page.locator('.cds--table-header-label').allTextContents();
  expect(headers).toEqual([
    'Node', 'Roles', 'Status', 'CPU capacity', 'Cores', 'Memory capacity', 'VMs', 'vCPUs allocated', 'CPU overcommit', 'Memory overcommit', 'CPU used %', 'Memory used %', 'Findings',
  ]);
  expect(await page.locator('tbody tr').count()).toBe(6);
  const cordoned = page.getByRole('row').filter({ hasText: 'Ready, cordoned' });
  await expect(cordoned).toHaveCount(1);
});

test('choosing the status "Ready, cordoned" in the facet shows exactly the cordoned node', async ({ page }) => {
  await page.goto('/nodes');
  await expect(page.locator('tbody tr')).toHaveCount(6);
  await page.getByRole('combobox', { name: /^Status/ }).click();
  await page.getByRole('option', { name: /Ready, cordoned/ }).click();
  await expect(page).toHaveURL(/filter=status:in:Ready%5C,%20cordoned$/);
  await expect(page.locator('tbody tr')).toHaveCount(1);
  await expect(page.locator('tbody tr')).toContainText('Ready, cordoned');
  await page.reload();
  await expect(page.locator('tbody tr')).toHaveCount(1);
});

test('a node link in the VMs table opens the page of that node', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  const link = page.getByRole('row').filter({ hasText: 'web-01' }).getByRole('link', { name: /^node-/ });
  const node = await link.textContent();
  await link.click();
  await expect(page).toHaveURL(new RegExp(`/nodes/${node}$`));
  await expect(page.getByRole('region', { name: 'Details' })).toContainText(node!);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the Nodes table has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/nodes');
    await expect(page.locator('tbody tr').first()).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
  });
}
