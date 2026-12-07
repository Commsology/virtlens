import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The generated demo bundle: 50 VMs over 6 nodes.
const DEMO = 'http://127.0.0.1:8183';
const LAB = 'http://127.0.0.1:8184';

const tree = (page: Page) => page.getByRole('tree', { name: 'VMs' });

test('the tree groups VMs by namespace, opens a VM beside it, and remembers it after a reload', async ({ page }) => {
  await page.goto(`${DEMO}/fleet`);
  await expect(tree(page)).toBeVisible();
  await tree(page).getByText(/^data \(/).click();
  await tree(page).getByText('etl-01', { exact: true }).click();
  await expect(page.getByRole('link', { name: 'Open the full page of etl-01' })).toHaveAttribute('href', '/vms/data/etl-01');
  await expect(page.getByRole('region', { name: 'Hardware' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('link', { name: 'Open the full page of etl-01' })).toBeVisible();
});

test('the tree can be grouped by node and searched', async ({ page }) => {
  await page.goto(`${DEMO}/fleet`);
  await page.getByRole('tab', { name: 'Node' }).click();
  await expect(tree(page).getByText(/^Not running \(|^[a-z0-9.-]+ \(/).first()).toBeVisible();
  await page.getByRole('tab', { name: 'Namespace' }).click();
  await page.getByRole('searchbox', { name: 'Search VMs' }).fill('etl-0');
  await expect(tree(page).getByText('etl-01', { exact: true })).toBeVisible();
  await expect(tree(page).getByText('web-01', { exact: true })).toHaveCount(0);
});

test('the tree pane resizes with the arrow keys', async ({ page }) => {
  await page.goto(`${DEMO}/fleet`);
  const sep = page.getByRole('separator', { name: 'Resize the tree' });
  const before = Number(await sep.getAttribute('aria-valuenow'));
  await sep.focus();
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowRight');
  expect(Number(await sep.getAttribute('aria-valuenow'))).toBe(before + 32);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the Fleet view has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${LAB}/fleet`);
    await tree(page).getByText(/^ns-26 \(/).click();
    await tree(page).getByText('vm-038', { exact: true }).click();
    await expect(page.getByTestId('dial-cpu-value')).toContainText('0.002');
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}
