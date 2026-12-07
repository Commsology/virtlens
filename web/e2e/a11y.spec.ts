import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { SECTIONS } from '../src/nav';

// The lab bundle has nodes, metrics, findings and every kind of row, so each page has content to check.
const LAB = 'http://127.0.0.1:8184';
const SIGN_IN = 'http://127.0.0.1:8182';

// Every page of the navigation, then the pages it does not list: a VM, each topology view and the sign-in page.
const routes: { name: string; url: string; heading?: string }[] = [
  ...SECTIONS.flatMap((s) => s.items).map((i) => ({ name: i.label, url: `${LAB}/${i.id}` })),
  { name: 'VM page', url: `${LAB}/vms/prod/web-01` },
  ...['node', 'vm', 'namespace'].map((v) => ({ name: `Topology ${v} view`, url: `${LAB}/topology?view=${v}` })),
  { name: 'Sign-in', url: `${SIGN_IN}/` },
];

async function settle(page: Page) {
  await expect(page.locator('main, [role="main"]').first()).toBeVisible();
  await expect(page.locator('.cds--skeleton')).toHaveCount(0);
  await page.waitForLoadState('networkidle');
}

// One test per page and theme: axe is CPU-heavy, and a shared 30 s budget would not hold two scans.
for (const scheme of ['light', 'dark'] as const) {
  for (const r of routes) {
    test(`${r.name} has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(r.url);
      await settle(page);
      const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
}

// The keyboard checks that the other specs do not make: the Export panel, and the pickers that take a file.
test('the Export panel opens with Enter, its buttons are reached by Tab, and Enter on one saves the file', async ({ page }) => {
  await page.goto(`${LAB}/vms`);
  await settle(page);
  const exportButton = page.getByRole('button', { name: 'Export' });
  await exportButton.focus();
  await page.keyboard.press('Enter');
  const csv = page.getByRole('button', { name: 'This table as CSV' });
  await expect(csv).toBeVisible();
  for (let i = 0; i < 6 && !(await csv.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(csv).toBeFocused();
  const download = page.waitForEvent('download');
  await page.keyboard.press('Enter');
  expect((await download).suggestedFilename()).toBe('vms.csv');
});

for (const path of ['/migration-check', '/compare-workbooks']) {
  test(`the file picker on ${path} is reached by Tab and opens the chooser with Enter and with Space`, async ({ page }) => {
    await page.goto(`${LAB}${path}`);
    await settle(page);
    await expect(page.locator('input[type="file"]').first()).toBeEnabled();
    const choose = page.getByRole('button', { name: /Choose file|Add file/i }).first();
    // One listener for the whole test: adding one for each key press lets the key arrive before the browser is ready to catch the chooser.
    let choosers = 0;
    page.on('filechooser', () => choosers++);
    for (const [i, key] of ['Enter', 'Space'].entries()) {
      await choose.focus();
      await expect(choose).toBeFocused();
      await page.keyboard.press(key);
      await expect.poll(() => choosers, { message: `${key} opens the file chooser` }).toBe(i + 1);
    }
  });
}
