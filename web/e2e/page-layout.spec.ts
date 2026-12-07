import { expect, test, type Page } from '@playwright/test';

// The lab bundle has metrics and a node with VMs.
const LAB = 'http://127.0.0.1:8184';

const rgb = (s: string) => (s.match(/[\d.]+/g) ?? []).map(Number);
const total = (s: string) => rgb(s).slice(0, 3).reduce((a, b) => a + b, 0);

const noSideScroll = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);
const factColumns = (page: Page, region: string) =>
  page.evaluate((name) => {
    const dl = document.querySelector(`section[aria-label="${name}"] .vl-facts`)!;
    return getComputedStyle(dl).gridTemplateColumns.split(' ').length;
  }, region);

const VM = `${LAB}/vms/ns-23/vm-044`;
const NODE = `${LAB}/nodes/ibm-worker-001`;

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme, wide screen`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    test('the VM page has key facts, a jump list that scrolls, and two columns of facts', async ({ page }) => {
      await page.goto(VM);
      await expect(page.getByRole('group', { name: 'Key facts' })).toBeVisible();
      const nav = page.getByRole('navigation', { name: 'On this page' });
      await expect(nav.getByRole('link')).toHaveText(['Findings', 'Usage', 'Configuration', 'Disks', 'Network', 'Activity']);
      expect(await factColumns(page, 'Hardware')).toBe(4);
      await nav.getByRole('link', { name: 'Network' }).click();
      await expect.poll(() => page.evaluate(() => Math.round(document.getElementById('vm-network')!.getBoundingClientRect().top))).toBeGreaterThanOrEqual(96);
      await expect(page.getByRole('heading', { level: 2, name: 'Network' })).toBeInViewport();
      const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
      if (scheme === 'dark') expect(total(bg)).toBeLessThan(3 * 64);
      else expect(total(bg)).toBeGreaterThan(3 * 200);
      expect(await noSideScroll(page)).toBe(true);
    });

    test('the node page has key facts, a jump list and two columns of details', async ({ page }) => {
      await page.goto(NODE);
      await expect(page.getByRole('group', { name: 'Key facts' })).toBeVisible();
      await expect(page.getByRole('navigation', { name: 'On this page' }).getByRole('link')).toHaveText(['Findings', 'Details', 'Virtual machines on this node']);
      expect(await factColumns(page, 'Details')).toBe(4);
      const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
      if (scheme === 'dark') expect(total(bg)).toBeLessThan(3 * 64);
      else expect(total(bg)).toBeGreaterThan(3 * 200);
    });
  });

  test.describe(`${scheme} theme, 400 px`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 400, height: 900 } });

    for (const [name, url, region] of [
      ['VM page', VM, 'Hardware'],
      ['node page', NODE, 'Details'],
    ] as const) {
      test(`the ${name} has one column of facts and no sideways scroll`, async ({ page }) => {
        await page.goto(url);
        await expect(page.getByRole('navigation', { name: 'On this page' })).toBeVisible();
        expect(await factColumns(page, region)).toBe(1);
        expect(await noSideScroll(page)).toBe(true);
      });
    }
  });
}
