import { expect, test, type Page } from '@playwright/test';

// The lab bundle, the demo bundle (nodes, no metrics) and the demo on sixty nodes.
const bases = { lab: 'http://127.0.0.1:8184', demo: 'http://127.0.0.1:8183', sixty: 'http://127.0.0.1:8185' };

// The two charts whose axis is not a count: memory in bytes and percent of a node.
const NOT_COUNTS = ['chart-memoryPerNode', 'chart-nodesNeedingAttention'];

async function drawn(page: Page, base: string) {
  await page.goto(`${base}/`);
  await expect(page.getByTestId('dashboard')).toBeVisible();
  await expect(page.locator('.vl-chart svg g.axis.bottom').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
}

for (const [name, base] of Object.entries(bases)) {
  test(`${name}: every chart that counts draws whole-number ticks and grid lines only`, async ({ page }) => {
    await drawn(page, base);
    const charts = await page.locator('[data-testid^="chart-"]:has(svg g.axis.bottom)').evaluateAll((els) => {
      const x = (g: Element) => Number(/translate\(([-\d.]+)/.exec(g.getAttribute('transform') ?? '')?.[1]);
      return els.map((el) => {
        const ticks = [...el.querySelectorAll('g.axis.bottom g.tick')].map((g) => ({ text: g.querySelector('text')!.textContent!.trim(), x: x(g) }));
        // The grid line's value, read back from where it is drawn against the axis ticks' own positions.
        const [a, b] = [ticks[0]!, ticks[ticks.length - 1]!];
        const value = (px: number) => (ticks.length > 1 ? ((px - a.x) / (b.x - a.x)) * (Number(b.text) - Number(a.text)) + Number(a.text) : 0);
        return {
          id: el.getAttribute('data-testid')!,
          ticks: ticks.map((t) => t.text),
          grid: [...el.querySelectorAll('g.x.grid g.tick')].map((g) => value(x(g))),
        };
      });
    });
    const counting = charts.filter((c) => !NOT_COUNTS.includes(c.id));
    expect(counting.length, 'the Dashboard draws counting charts').toBeGreaterThan(0);
    for (const c of counting) {
      expect(c.ticks.length, `${c.id} has ticks`).toBeGreaterThan(0);
      for (const t of c.ticks) expect(t, `${c.id} tick "${t}"`).toMatch(/^\d+$/);
      expect(c.grid.length, `${c.id} has grid lines`).toBeGreaterThan(0);
      for (const g of c.grid) expect(Math.abs(g - Math.round(g)), `${c.id} grid line at ${g}`).toBeLessThan(0.01);
    }
  });
}
