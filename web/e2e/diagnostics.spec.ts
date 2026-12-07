import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The hand-written demo is the default base URL; the generated demo bundle has nodes.
const DEMO = 'http://127.0.0.1:8183';

async function noSeriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).analyze();
  const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
}

test('the VM page saves the diagnostics bundle of the VM', async ({ page }) => {
  await page.goto('/vms/prod/web-01');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download diagnostics' }).click()]);
  expect(download.suggestedFilename()).toMatch(/^virtlens-diagnostics-vm-prod-web-01-demo-cluster-\d{8}-\d{4}\.tar\.gz$/);
});

const WARNING = 'Logs and events can hold sensitive data. Read the bundle before you send it on.';

test('both pages warn next to the buttons that logs and events can hold sensitive data', async ({ page }) => {
  await page.goto('/vms/prod/web-01');
  await expect(page.getByText(WARNING)).toBeVisible();
  await page.goto(`${DEMO}/nodes`);
  await expect(page.getByText(WARNING)).toHaveCount(1);
  await expect(page.getByText(WARNING)).toBeVisible();
});

test('a row of the Nodes table saves the diagnostics bundle of that node', async ({ page }) => {
  await page.goto(`${DEMO}/nodes`);
  const button = page.getByRole('button', { name: /^Download diagnostics of node-/ }).first();
  await expect(button).toBeVisible();
  const name = (await button.getAttribute('aria-label'))!.replace('Download diagnostics of ', '');
  const [download] = await Promise.all([page.waitForEvent('download'), button.click()]);
  expect(download.suggestedFilename()).toContain(`virtlens-diagnostics-node-${name}-`);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the VM page and the Nodes table with the diagnostics buttons have no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/vms/prod/web-01');
    await expect(page.getByRole('button', { name: 'Download diagnostics' })).toBeVisible();
    await noSeriousViolations(page);
    await page.goto(`${DEMO}/nodes`);
    await expect(page.getByRole('button', { name: /^Download diagnostics of node-/ }).first()).toBeVisible();
    await noSeriousViolations(page);
  });
}
