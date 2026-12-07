import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: node-3 has a finding and web-03 runs on it; every VM sits on a fleet line.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('a VM page lists its findings and notes the finding of its node, with a link to the node', async ({ page }) => {
  await page.goto('/vms/prod/web-03');
  const findings = page.getByRole('region', { name: 'Findings' });
  await expect(findings).toBeVisible();
  await expect(findings.getByRole('table', { name: 'Findings about this VM' })).toBeVisible();
  await expect(findings.getByRole('heading', { name: /Findings about its node node-3/ })).toBeVisible();
  await expect(findings.getByRole('table', { name: 'Findings about node node-3' })).toBeVisible();
  await findings.getByRole('link', { name: 'node-3' }).click();
  await expect(page).toHaveURL(/\/nodes\/node-3$/);
  await expect(page.getByRole('region', { name: 'Details' })).toContainText('node-3');
});

test('a node row shows its count of findings, and 0 only because every check that concerns nodes could run', async ({ page }) => {
  await page.goto('/nodes');
  await expect(page.locator('tbody tr')).toHaveCount(6);
  const col = (await page.locator('.cds--table-header-label').allTextContents()).indexOf('Findings');
  expect(col).toBeGreaterThan(0);
  const cell = (node: string) => page.getByRole('row').filter({ hasText: node }).first().getByRole('cell').nth(col);
  // node-3: ND006 (CPU contention) and NR001 (T50: its only NodeHealthCheck is disabled, so no check that acts covers it).
  await expect(cell('node-3')).toHaveText('2');
  await expect(cell('node-1')).toHaveText('0');
});

test('a finding in the Health view opens the page of its own object, and an alert is not a link', async ({ page }) => {
  await page.goto('/health?kind=node');
  const node = page.locator('tbody tr.cds--parent-row').filter({ hasText: 'ND003' });
  await node.getByRole('link', { name: 'node-5' }).click();
  await expect(page).toHaveURL(/\/nodes\/node-5$/);
  await page.goto('/health?kind=platform');
  const alert = page.locator('tbody tr.cds--parent-row').filter({ hasText: 'PL003' }).first();
  await expect(alert).toBeVisible();
  await expect(alert.getByRole('link')).toHaveCount(0);
});

for (const scheme of ['light', 'dark'] as const) {
  for (const path of ['/vms/prod/web-03', '/nodes', '/health']) {
    test(`no serious or critical axe violations on ${path} in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(path);
      await expect(page.locator(path === '/vms/prod/web-03' ? 'section[aria-label="Findings"]' : 'tbody tr').first()).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
}
