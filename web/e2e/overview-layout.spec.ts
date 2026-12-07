import { expect, test, type Page } from '@playwright/test';

// The lab bundle has metrics, nodes and several storage classes.
const LAB = 'http://127.0.0.1:8184';

const rgb = (s: string) => (s.match(/[\d.]+/g) ?? []).map(Number);
const total = (s: string) => rgb(s).slice(0, 3).reduce((a, b) => a + b, 0);

const box = (page: Page, selector: string, nth = 0) =>
  page.locator(selector).nth(nth).evaluate((el) => {
    const r = el.getBoundingClientRect();
    return { top: r.top, bottom: r.bottom, left: r.left, right: r.right };
  });

const noSideScroll = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme, wide screen`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    const background = async (page: Page) => {
      const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
      if (scheme === 'dark') expect(total(bg)).toBeLessThan(3 * 64);
      else expect(total(bg)).toBeGreaterThan(3 * 200);
    };

    test('the summary tables use the width of the page and each storage table has its own heading and a gap', async ({ page }) => {
      await page.goto(`${LAB}/summary`);
      await expect(page.getByRole('region', { name: 'Storage' })).toBeVisible();
      const edge = (await box(page, '.vl-page-head .vl-help-link')).right;
      for (const name of ['Findings', 'Nodes', 'Storage']) {
        const table = await box(page, `section[aria-label="${name}"] table`);
        expect(table.right, `the ${name} table stops short of the page edge`).toBeGreaterThanOrEqual(edge - 2);
      }
      const storage = page.getByRole('region', { name: 'Storage' });
      const classTable = await box(page, 'section[aria-label="Storage"] table', 0);
      const statusHeading = await storage.getByRole('heading', { level: 3, name: 'PVC status' }).evaluate((el) => el.getBoundingClientRect());
      const statusTable = await box(page, 'section[aria-label="Storage"] table', 1);
      expect(statusHeading.top - classTable.bottom).toBeGreaterThanOrEqual(16);
      expect(statusTable.top - statusHeading.bottom).toBeGreaterThanOrEqual(8);
      await background(page);
      expect(await noSideScroll(page)).toBe(true);
    });

    test('the footprint table is clear of the heading and uses the width of the page', async ({ page }) => {
      await page.goto(`${LAB}/footprint`);
      await expect(page.getByRole('table', { name: 'Footprint of VirtLens' })).toBeVisible();
      const h1 = await box(page, 'h1');
      const table = await box(page, 'table');
      const edge = (await box(page, '.vl-page-head .vl-help-link')).right;
      expect(table.top - h1.bottom).toBeGreaterThanOrEqual(16);
      expect(table.right).toBeGreaterThanOrEqual(edge - 2);
      await background(page);
      expect(await noSideScroll(page)).toBe(true);
    });
  });

  test.describe(`${scheme} theme, 400 px`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 400, height: 900 } });

    for (const [name, url] of [['summary', 'summary'], ['footprint', 'footprint']] as const) {
      test(`the ${name} page has no sideways scroll`, async ({ page }) => {
        await page.goto(`${LAB}/${url}`);
        await expect(page.locator('table').first()).toBeVisible();
        expect(await noSideScroll(page)).toBe(true);
      });
    }
  });
}
