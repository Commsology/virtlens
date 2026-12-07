import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle read as a fixture: six nodes, one cordoned and one tainted, a VM that cannot be live-migrated.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle: three nodes, every VM live-migratable.
const LAB = 'http://127.0.0.1:8184';

test('the Reports section lists the capacity and drain pages', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  const nav = page.getByRole('navigation', { name: 'Side navigation' });
  await nav.getByRole('button', { name: 'Reports' }).click();
  for (const [label, path] of [['Capacity headroom', '/capacity'], ['Node drain readiness', '/drain']]) {
    await nav.getByRole('link', { name: label }).click();
    await expect.poll(() => new URL(page.url()).pathname).toBe(path);
    await expect(page.getByRole('heading', { level: 1, name: label })).toBeVisible();
    await expect(page.getByTestId('report')).toBeVisible();
  }
});

test('capacity headroom says in words how many VMs fit, with and without the largest node', async ({ page }) => {
  await page.goto(`${DEMO}/capacity`);
  const words = page.getByRole('region', { name: 'In plain words' });
  await expect(words).toContainText('Medium VMs (4 vCPUs, 16 GiB): room for');
  await expect(words).toContainText('if node-1 failed');
  await expect(page.getByTestId('card-fit-medium-value')).not.toHaveText('–');
  await expect(page.getByTestId('card-fit-medium-n1-value')).not.toHaveText('–');
  await expect(page.getByRole('region', { name: "VirtLens's own thresholds" })).toContainText('--capacity-cpu-ratio');
  await expect(page.getByRole('columnheader', { name: 'Medium VMs that fit' })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'Cordoned' })).toBeVisible();
});

test('node drain readiness names the VM that blocks a drain, with the reason', async ({ page }) => {
  await page.goto(`${DEMO}/drain`);
  await expect(page.getByRole('region', { name: 'In plain words' })).toContainText('node-6 is blocked by edge/gateway-01');
  await expect(page.getByTestId('card-blocked-value')).toHaveText('1');
  await expect(page.getByRole('cell', { name: /edge\/gateway-01: .*not shared/ })).toBeVisible();
  await page.getByRole('link', { name: 'What a drain does to each VM' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/drainVMs');
  await expect(page.getByRole('columnheader', { name: 'On drain' })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'Blocks the drain' }).first()).toBeVisible();
});

test('the lab bundle has every node ready to drain and says what that rests on', async ({ page }) => {
  await page.goto(`${LAB}/drain`);
  await expect(page.getByTestId('card-ready-value')).toHaveText('3');
  await expect(page.getByRole('region', { name: 'In plain words' })).toContainText('3 of 3 nodes are ready to drain');
});

for (const scheme of ['light', 'dark'] as const) {
  for (const path of ['/capacity', '/drain', '/drainVMs']) {
    test(`${path} has no accessibility violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${DEMO}${path}`);
      if (path === '/drainVMs') await expect(page.getByRole('columnheader', { name: 'On drain' })).toBeVisible();
      else {
        await expect(page.getByTestId('report')).toBeVisible();
        await expect(page.getByRole('region', { name: 'In plain words' })).toBeVisible();
      }
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
    });
  }
}
