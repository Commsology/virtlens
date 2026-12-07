import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: two NodeHealthChecks (one acts, one is disabled), a worker no check selects, a degraded
// fence agents operator, a Manual VM and a VM with a disk on one node.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle, captured before VirtLens read NodeHealthChecks.
const LAB = 'http://127.0.0.1:8184';

test('the Inventory lists Node failure handling and the table shows each check and the worker no check covers', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('button', { name: 'Inventory' }).click();
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'Node failure handling' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/nodeRemediation');
  await expect(page.getByRole('heading', { level: 1, name: 'Node failure handling' })).toBeVisible();
  const acting = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'workers-zones-1-2', exact: true }) });
  await expect(acting).toContainText('Enabled');
  await expect(acting).toContainText('SelfNodeRemediationTemplate');
  const disabled = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'node-3-fence', exact: true }) });
  await expect(disabled).toContainText('Disabled');
  await expect(disabled).toContainText('not found');
  const uncovered = page.getByRole('row').filter({ hasText: 'Not covered' }).filter({ hasText: 'node-6' });
  await expect(uncovered.getByRole('link', { name: 'node-6' })).toHaveAttribute('href', /\/nodes/);
});

test('a MachineHealthCheck says nothing about the workers it covers, because Machines are not read', async ({ page }) => {
  await page.goto(`${DEMO}/nodeRemediation`);
  const mhc = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'machine-api-termination-handler', exact: true }) });
  await expect(mhc).toContainText('MachineHealthCheck');
  await expect(mhc).toContainText('openshift-machine-api');
});

test('the Health view names the node failure findings and never claims recovery will work', async ({ page }) => {
  await page.goto(`${DEMO}/health`);
  await expect(page.getByText(/NR001/).first()).toBeVisible();
  await expect(page.locator('body')).not.toContainText(/recovery will work|will be restarted automatically/i);
});

test('the lab bundle says NodeHealthCheck is not served by its cluster, and lists its three workers as not covered', async ({ page }) => {
  await page.goto(`${LAB}/nodeRemediation`);
  await expect(page.getByRole('heading', { level: 1, name: 'Node failure handling' })).toBeVisible();
  await expect(page.locator('body')).toContainText('NodeHealthCheck is not served by this cluster');
  await expect(page.getByRole('row').filter({ hasText: 'Not covered' })).toHaveCount(3);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`/nodeRemediation has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${DEMO}/nodeRemediation`);
    await expect(page.locator('tbody tr').first()).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
  });
}
