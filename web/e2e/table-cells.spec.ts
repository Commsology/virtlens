import { expect, test } from '@playwright/test';

// The lab cluster's recorded bundle: long node names, a long Reason on every backup row, and tables wider than the page.
const LAB = 'http://127.0.0.1:8184';

const TABLES = ['vms', 'nodes', 'disks', 'images', 'templates', 'nodeRemediation', 'backups', 'drStatus'];

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`at 1440 px, system prefers ${scheme}`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 900 } });

    for (const id of TABLES) {
      test(`${id}: no clipped last column, no wrapped names, rows of one height`, async ({ page }) => {
        await page.goto(`${LAB}/${id}`);
        const area = page.locator('.vl-table-scroll').first();
        await expect(area.locator('tbody tr').first()).toBeVisible();
        await page.waitForLoadState('networkidle');

        const m = await page.evaluate(() => {
          const area = document.querySelector('.vl-table-scroll') as HTMLElement;
          const table = area.querySelector('table')!;
          const a = area.getBoundingClientRect();
          const last = table.querySelector('thead th:last-child')!.getBoundingClientRect();
          const rows = [...table.querySelectorAll('tbody tr')].map((r) => Math.round(r.getBoundingClientRect().height));
          const names = [...table.querySelectorAll('.vl-cell-name')].map((n) => n.getBoundingClientRect().height);
          return {
            overflowX: getComputedStyle(area).overflowX,
            scrolls: area.scrollWidth > area.clientWidth,
            lastRight: last.right,
            areaRight: a.right,
            rowHeights: [...new Set(rows)],
            tallestName: Math.max(0, ...names),
            pageScrolls: document.documentElement.scrollWidth > window.innerWidth,
          };
        });

        // A last column is whole inside the area, or the area scrolls sideways to reach it.
        expect(m.lastRight <= m.areaRight + 1 || (m.scrolls && m.overflowX === 'auto')).toBe(true);
        expect(m.pageScrolls).toBe(false);
        // A name or an id is one line (a line is under 30 px).
        expect(m.tallestName).toBeLessThan(30);
        expect(m.rowHeights).toHaveLength(1);
      });
    }

    test('a wide table scrolls inside its own area and shows more columns when scrolled', async ({ page }) => {
      await page.goto(`${LAB}/vms`);
      const area = page.locator('.vl-table-scroll').first();
      await expect(area.locator('tbody tr').first()).toBeVisible();
      const last = area.locator('thead th').last();
      await area.evaluate((el) => (el.scrollLeft = el.scrollWidth));
      const [a, l] = await Promise.all([area.boundingBox(), last.boundingBox()]);
      expect(l!.x + l!.width).toBeLessThanOrEqual(a!.x + a!.width + 1);
    });

    test('a visible edge shows on the side that has more columns, and goes at the end', async ({ page }) => {
      await page.goto(`${LAB}/vms`);
      const area = page.locator('.vl-table-scroll').first();
      const frame = page.locator('.vl-table-frame').first();
      await expect(area.locator('tbody tr').first()).toBeVisible();
      const edge = (pseudo: '::before' | '::after') => frame.evaluate((el, p) => getComputedStyle(el, p).opacity, pseudo);
      await expect(frame).toHaveAttribute('data-more-after', 'true');
      await expect.poll(() => edge('::after')).toBe('1');
      expect(await edge('::before')).toBe('0');
      await area.evaluate((el) => (el.scrollLeft = el.scrollWidth));
      await expect(frame).toHaveAttribute('data-more-after', 'false');
      await expect(frame).toHaveAttribute('data-more-before', 'true');
    });

    test('the full text of a long reason opens from its button', async ({ page }) => {
      await page.goto(`${LAB}/backups`);
      // Other long cells (a coverage note) come first in the row, so pick the cell that holds this reason.
      const reason = page.locator('.vl-cell-long', { hasText: /does not serve backups\.velero\.io/ }).first();
      const button = reason.getByRole('button', { name: 'Show the full text' });
      await expect(button).toBeVisible();
      await button.click();
      await expect(page.locator('.cds--popover--open').getByText(/does not serve backups\.velero\.io, so its backups cannot be read\./)).toBeVisible();
    });
  });
}
