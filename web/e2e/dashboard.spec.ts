import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The demo bundle (nodes, no metrics), the lab bundle (metrics) and the demo on sixty nodes.
const DEMO = 'http://127.0.0.1:8183';
const LAB = 'http://127.0.0.1:8184';
const SIXTY = 'http://127.0.0.1:8185';

const cards: { id: string; to: string }[] = [
  { id: 'totalVMs', to: '/vms' },
  { id: 'runningVMs', to: '/vms?filter=status:eq:Running' },
  { id: 'stoppedVMs', to: '/vms?filter=status:eq:Stopped' },
  { id: 'vcpusAllocated', to: '/vms?filter=status:in:Running,Migrating,Paused&sort=vcpus:desc' },
  { id: 'nodesReady', to: '/nodes?filter=status:eq:Ready' },
  { id: 'oldSnapshots', to: '/snapshots?filter=age:gte:2592001' },
];

const here = (page: Page) => {
  const u = new URL(page.url());
  return u.pathname + u.search;
};

async function open(page: Page, base: string) {
  await page.goto(`${base}/`);
  await expect(page.getByTestId('dashboard')).toBeVisible();
}

test.describe('every card opens the table it counts', () => {
  for (const { id, to } of cards) {
    test(id, async ({ page }) => {
      await open(page, DEMO);
      await expect(page.getByTestId(`card-${id}-value`)).not.toHaveText('–');
      await page.getByTestId(`card-${id}`).click();
      await expect.poll(() => here(page)).toBe(to);
      await expect(page.getByRole('table').first()).toBeVisible();
    });
  }
});

test('the findings card shows the number of findings and opens the Health view', async ({ page }) => {
  await open(page, DEMO);
  const card = page.getByTestId('card-findings');
  expect(await card.evaluate((el) => el.tagName)).toBe('A');
  await expect(card).toHaveAttribute('href', '/health');
  const value = Number(await page.getByTestId('card-findings-value').textContent());
  expect(value).toBeGreaterThan(0);
});

// One real bar of every chart that has bars on the lab bundle, which has metrics.
const bars: { chart: string; to: RegExp; last?: true }[] = [
  { chart: 'vmsByStatus', to: /^\/vms\?filter=status:eq:/ },
  { chart: 'vmsPerNode', to: /^\/vms\?filter=node:eq:/ },
  { chart: 'vcpuPerNode', to: /^\/vms\?filter=node:eq:/ },
  { chart: 'memoryPerNode', to: /^\/vms\?filter=node:eq:/ },
  { chart: 'snapshotsByAge', to: /^\/snapshots\?filter=age:/, last: true }, // the first band is empty and has no height
  { chart: 'nodesByLoad', to: /^\/nodes\?filter=cpuUsage:/ },
  { chart: 'pvcsPerClass', to: /^\/pvcs\?filter=storageClass:eq:/ },
  { chart: 'pvcStatus', to: /^\/pvcs\?filter=status:eq:/ },
];

test.describe('a bar of every chart opens its filtered table', () => {
  for (const { chart, to, last } of bars) {
    test(chart, async ({ page }) => {
      await open(page, LAB);
      const box = page.getByTestId(`chart-${chart}`);
      const bars = box.locator('path.bar');
      const bar = last ? bars.last() : bars.first();
      await expect(bar).toBeVisible();
      await bar.click();
      await expect.poll(() => here(page)).toMatch(to);
      await expect(page.getByRole('table').first()).toBeVisible();
    });
  }
});

test('a per-node bar opens the VMs it adds up, and the table has as many rows as the bar says', async ({ page }) => {
  await open(page, LAB);
  const box = page.getByTestId('chart-vmsPerNode');
  // The chart's own first bar is the busiest node; its link opens that node's VMs.
  await box.getByRole('button', { name: 'Show as table' }).click();
  const first = box.getByRole('row').nth(1);
  const count = (await first.getByRole('cell').first().innerText()).trim();
  expect(Number(count)).toBeGreaterThan(0);
  await first.getByRole('link').click();
  await expect.poll(() => here(page)).toMatch(/^\/vms\?filter=node:eq:ibm-worker-001$/);
  await expect(page.getByText(new RegExp(`of ${count} items`))).toBeVisible();
});

test('the nodes card value is the number of rows its link opens', async ({ page }) => {
  await open(page, LAB);
  const value = (await page.getByTestId('card-nodesReady-value').innerText()).trim();
  await page.getByTestId('card-nodesReady').click();
  await expect(page.getByText(new RegExp(`of ${value.split(' ')[0]} items`))).toBeVisible();
});

test('a line VirtLens drew itself is labelled as such on the page', async ({ page }) => {
  await open(page, LAB);
  await expect(page.getByTestId('card-oldSnapshots')).toContainText("VirtLens's own threshold, not a standard.");
  for (const id of ['snapshotsByAge', 'nodesByLoad', 'nodesNeedingAttention']) {
    await expect(page.getByTestId(`chart-${id}`)).toContainText("VirtLens's own threshold, not a standard.");
  }
});

test('a node needing attention opens that node, from the sixty-node estate', async ({ page }) => {
  await open(page, SIXTY);
  const bar = page.getByTestId('chart-nodesNeedingAttention').locator('path.bar').first();
  await expect(bar).toBeVisible();
  await bar.click();
  await expect.poll(() => here(page)).toMatch(/^\/nodes\?filter=name:eq:node-\d+$/);
});

test('the demo draws the load of its nodes from its sample figures', async ({ page }) => {
  await open(page, DEMO); // the demo's sample holds a CPU figure for every node
  const c = page.getByTestId('chart-nodesByLoad');
  await expect(page.getByTestId('chart-nodesByLoad-unknown')).toHaveCount(0);
  await expect.poll(() => c.locator('path.bar').count()).toBeGreaterThan(0);
});

test('every bar can be reached from the keyboard through the table view', async ({ page }) => {
  await open(page, LAB);
  const box = page.getByTestId('chart-vmsByStatus');
  await box.getByRole('button', { name: 'Show as table' }).click();
  const link = box.getByRole('link').first();
  await link.focus();
  await page.keyboard.press('Enter');
  await expect.poll(() => here(page)).toMatch(/^\/vms\?filter=status:eq:/);
});

test('with sixty nodes the per-node charts show every node in a card that scrolls', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, SIXTY);
  for (const id of ['vmsPerNode', 'vcpuPerNode', 'memoryPerNode']) {
    const card = page.getByTestId(`chart-${id}`);
    await expect(card.locator('path.bar')).toHaveCount(60);
    const scroller = card.getByRole('region');
    const m = await scroller.evaluate((el) => ({ client: el.clientHeight, scroll: el.scrollHeight }));
    expect(m.scroll, `${id}: the 60 rows are taller than the card`).toBeGreaterThan(m.client);
    expect(m.client, `${id}: the card must not grow with the nodes`).toBeLessThanOrEqual(420);
    // Rows keep their height: sixty bars in 60 * 28 px, not squeezed into the card.
    const svg = await card.locator('svg.graph-frame, svg').first().boundingBox();
    expect(svg!.height).toBeGreaterThanOrEqual(60 * 24);
    // Every node's label is drawn: none thinned out.
    expect(await card.locator('.axis.left .ticks:not(.invisible) text').count()).toBe(60);
  }
  // No label is clipped: every one lies inside the card and the labels do not overlap.
  const card = page.getByTestId('chart-vmsPerNode');
  const frame = (await card.boundingBox())!;
  const labels = card.locator('.axis.left .ticks:not(.invisible) text');
  const boxes = await labels.evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return { x: r.left, right: r.right, y: r.top, h: r.height }; }));
  expect(boxes).toHaveLength(60);
  for (const b of boxes) {
    expect(b.x, 'a label starts left of the card').toBeGreaterThanOrEqual(frame.x);
    expect(b.right, 'a label ends inside the card').toBeLessThanOrEqual(frame.x + frame.width);
  }
  const ys = boxes.map((b) => b.y).sort((a, b) => a - b);
  for (let i = 1; i < ys.length; i++) expect(ys[i] - ys[i - 1], 'two labels overlap').toBeGreaterThanOrEqual(12);
  await test.info().attach('vms-per-node-60', { body: await card.screenshot(), contentType: 'image/png' });
});

for (const scheme of ['light', 'dark'] as const) {
  for (const [name, base] of [['demo', DEMO], ['lab', LAB], ['sixty nodes', SIXTY]] as const) {
    test(`no serious or critical axe violations on the dashboard (${name}) in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page, base);
      await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', scheme === 'dark' ? 'g100' : 'g10');
      await expect(page.getByTestId('chart-vmsByStatus').locator('path.bar').first()).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
}

test('the chart colours follow the theme', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await open(page, LAB);
  const fill = (p: Page) => p.getByTestId('chart-vmsByStatus').locator('path.bar').first().evaluate((el) => getComputedStyle(el).fill);
  const light = await fill(page);
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByText('Dark', { exact: true }).click();
  await expect.poll(() => fill(page)).not.toBe(light);
});
