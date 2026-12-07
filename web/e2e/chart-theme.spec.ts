import { expect, test, type Page } from '@playwright/test';

const LAB = 'http://127.0.0.1:8184';
const SIXTY = 'http://127.0.0.1:8185';

const rgb = (s: string) => (s.match(/[\d.]+/g) ?? []).map(Number);
const total = (s: string) => {
  const [r = 0, g = 0, b = 0] = rgb(s);
  return r + g + b;
};

/** A token's colour as the browser computes it, read through a probe inside the first chart card. */
const tokenColour = (page: Page, token: string, property: 'color' | 'backgroundColor' = 'color') =>
  page.evaluate(
    ([t, prop]) => {
      const probe = document.createElement('span');
      probe.style.setProperty(prop === 'color' ? 'color' : 'background-color', `var(${t})`);
      document.querySelector('.vl-chart')!.appendChild(probe);
      const v = getComputedStyle(probe)[prop as 'color'];
      probe.remove();
      return v;
    },
    [token, property] as const,
  );

async function openDashboard(page: Page, base = LAB) {
  await page.goto(`${base}/`);
  await expect(page.getByTestId('dashboard')).toBeVisible();
  await expect(page.locator('rect.chart-grid-backdrop').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** What the person sees behind the bars: the backdrop's fill, or the card under it when the backdrop has none. */
const plotBackground = (page: Page) =>
  page.evaluate(() => {
    const backdrop = document.querySelector('rect.chart-grid-backdrop')!;
    const fill = getComputedStyle(backdrop).fill;
    if (fill !== 'none' && !/rgba\(.*, 0\)/.test(fill)) return fill;
    return getComputedStyle(document.querySelector('.vl-chart')!).backgroundColor;
  });

const page_ = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor);

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`system prefers ${scheme}, Theme is Follow system`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    test('the Dashboard page and the plot area of every chart are the same theme', async ({ page }) => {
      await openDashboard(page);
      await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', scheme === 'dark' ? 'g100' : 'g10');
      const pageBg = await page_(page);
      const plotBg = await plotBackground(page);
      if (scheme === 'dark') {
        expect(total(pageBg), `page ${pageBg}`).toBeLessThan(3 * 64);
        expect(total(plotBg), `plot ${plotBg}`).toBeLessThan(3 * 64);
      } else {
        expect(total(pageBg), `page ${pageBg}`).toBeGreaterThan(3 * 200);
        expect(total(plotBg), `plot ${plotBg}`).toBeGreaterThan(3 * 200);
      }
      // Every chart's own holder agrees with the page.
      const themes = await page.locator('.cds--chart-holder').evaluateAll((els) => els.map((e) => e.getAttribute('data-carbon-theme')));
      expect(new Set(themes)).toEqual(new Set([scheme === 'dark' ? 'g100' : 'white']));
    });

    test('the Summary page is the same theme', async ({ page }) => {
      await page.goto(`${LAB}/summary`);
      await expect(page.getByRole('heading', { name: 'Estate summary' })).toBeVisible();
      const bg = await page_(page);
      if (scheme === 'dark') expect(total(bg), bg).toBeLessThan(3 * 64);
      else expect(total(bg), bg).toBeGreaterThan(3 * 200);
    });

    test('bars, grid and axis text use the page tokens', async ({ page }) => {
      await openDashboard(page);
      const bar = await page.locator('[data-testid="chart-vmsPerNode"] path.bar').first().evaluate((e) => getComputedStyle(e).fill);
      expect(bar).toBe(await tokenColour(page, '--cds-interactive'));
      const grid = await page.locator('.cds--cc--grid g.tick line').first().evaluate((e) => getComputedStyle(e).stroke);
      expect(grid).toBe(await tokenColour(page, '--cds-border-subtle'));
      const axis = await page.locator('[data-testid="chart-vmsPerNode"] g.axis text').first().evaluate((e) => getComputedStyle(e).fill);
      expect(axis).toBe(await tokenColour(page, '--cds-text-secondary'));
    });

    test('cards in a row have the same height and no axis label is rotated', async ({ page }) => {
      await openDashboard(page);
      const boxes = await page.locator('.vl-chart').evaluateAll((els) => els.map((e) => ({ y: Math.round(e.getBoundingClientRect().top), h: Math.round(e.getBoundingClientRect().height) })));
      const rows = new Map<number, number[]>();
      for (const b of boxes) rows.set(b.y, [...(rows.get(b.y) ?? []), b.h]);
      for (const [y, heights] of rows) expect(new Set(heights).size, `row at ${y}: ${heights}`).toBe(1);
      const rotated = await page.locator('.vl-chart g.axis g.tick text').evaluateAll((els) => els.filter((e) => /rotate|matrix\((?!1, 0, 0, 1)/.test(e.getAttribute('transform') ?? getComputedStyle(e).transform)).length);
      expect(rotated).toBe(0);
    });
  });
}

test.describe('a pinned theme wins over the system', () => {
  test.use({ colorScheme: 'light', viewport: { width: 1440, height: 1000 } });

  test('Dark on a light system darkens the page and the charts together', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('virtlens.theme', 'dark'));
    await openDashboard(page);
    const pageBg = await page_(page);
    const plotBg = await plotBackground(page);
    expect(total(pageBg), pageBg).toBeLessThan(3 * 64);
    expect(total(plotBg), plotBg).toBeLessThan(3 * 64);
  });

  test('changing the theme in Settings changes the charts at once', async ({ page }) => {
    await openDashboard(page);
    await page.getByRole('button', { name: 'Settings' }).click();
    await page.getByText('Dark', { exact: true }).click();
    await expect(page.locator('.cds--chart-holder').first()).toHaveAttribute('data-carbon-theme', 'g100');
    expect(total(await plotBackground(page))).toBeLessThan(3 * 64);
  });
});

test.describe('node names', () => {
  test.use({ colorScheme: 'light', viewport: { width: 1440, height: 1000 } });

  test('are never cut with an ellipsis and can be told apart', async ({ page }) => {
    await openDashboard(page, SIXTY);
    const labels = await page.locator('[data-testid="chart-vmsPerNode"] g.left.axis g.tick text').allTextContents();
    expect(labels.length).toBeGreaterThan(1);
    expect(labels.filter((l) => l.includes('…'))).toEqual([]);
    // Sixty nodes, sixty different labels (the chart draws each label twice).
    expect(new Set(labels).size).toBe(60);
  });
});
