import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The demo bundle read as a fixture (50 VMs, 6 nodes), and the same bundle grown to 2 000 VMs.
const DEMO = 'http://127.0.0.1:8183';
const LARGE = 'http://127.0.0.1:8186';

// The lab cluster's recorded bundle, and the hand-written demo (the page's own base URL).
const LAB = 'http://127.0.0.1:8184';
const SERVERS = [['the lab bundle', LAB], ['the demo bundle', DEMO], ['demo mode', '']] as const;
const VIEWS = ['overview', 'node', 'storage', 'namespace', 'network', 'vm'];

const boxes = (page: Page) => page.locator('.react-flow__node');

test('the node view draws nodes and their VMs, and a double-click opens the table filtered to one', async ({ page }) => {
  await page.goto(`${DEMO}/topology?view=node`);
  await expect(page.getByRole('region', { name: /Topology diagram/ })).toBeVisible();
  await expect(boxes(page).first()).toBeVisible();
  expect(await boxes(page).count()).toBeGreaterThan(6);
  await page.getByRole('group', { name: /^Node node-1/ }).dblclick();
  await expect(page).toHaveURL(/\/nodes\?filter=name:eq:node-1$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Nodes' })).toBeVisible();
});

test('the diagram draws every line the server sends', async ({ page }) => {
  for (const view of ['node', 'storage', 'overview']) {
    const sent = (await (await page.request.get(`${DEMO}/api/v1/topology/${view}`)).json()) as { nodes: unknown[]; edges: unknown[] };
    await page.goto(`${DEMO}/topology?view=${view}`);
    await expect(boxes(page)).toHaveCount(sent.nodes.length);
    await expect(page.locator('.react-flow__edge')).toHaveCount(sent.edges.length);
  }
});

test('every view of the demo cluster draws something and stays under 300 boxes', async ({ page }) => {
  for (const view of ['overview', 'node', 'storage', 'namespace', 'network']) {
    await page.goto(`${DEMO}/topology?view=${view}`);
    await expect(boxes(page).first()).toBeVisible();
    expect(await boxes(page).count()).toBeLessThanOrEqual(300);
  }
});

test('the VM view shows what a VM depends on', async ({ page }) => {
  await page.goto(`${DEMO}/topology?view=vm&focus=data/etl-01`);
  await expect(page.getByRole('group', { name: /^VM data\/etl-01/ })).toBeVisible();
  await expect(page.getByRole('group', { name: /^Node node-3/ })).toBeVisible();
  await expect(page.getByRole('group', { name: /^Storage class / }).first()).toBeVisible();
});

test('at 2 000 VMs a view is grouped to at most 300 boxes, laid out in a worker, and the page stays responsive', async ({ page }) => {
  const workers: string[] = [];
  page.on('worker', (w) => workers.push(w.url()));
  await page.addInitScript(() => {
    const w = window as unknown as { __long: number[]; __gaps: number[] };
    w.__long = [];
    w.__gaps = [];
    new PerformanceObserver((list) => list.getEntries().forEach((e) => w.__long.push(e.duration))).observe({ entryTypes: ['longtask'] });
    let last = performance.now();
    setInterval(() => {
      const now = performance.now();
      w.__gaps.push(now - last - 50);
      last = now;
    }, 50);
  });
  await page.goto(`${LARGE}/topology?view=node`);
  await expect(boxes(page).first()).toBeVisible({ timeout: 30_000 });
  expect(await boxes(page).count()).toBeLessThanOrEqual(300);
  await expect(page.getByText(/Showing \d+ of [\d,]+ objects/)).toBeVisible();
  await expect(page.getByText(/Grouped: a box can stand for several objects/)).toBeVisible();
  expect(workers.some((u) => /\.js(\?|$)/.test(u)), `workers: ${workers}`).toBe(true);
  const { long, gaps } = await page.evaluate(() => {
    const w = window as unknown as { __long: number[]; __gaps: number[] };
    return { long: w.__long, gaps: w.__gaps };
  });
  console.log(`longest long task ${Math.max(0, ...long).toFixed(0)} ms, longest timer gap ${Math.max(0, ...gaps).toFixed(0)} ms`);
  expect(Math.max(0, ...long), 'no task may block the page for half a second').toBeLessThan(500);
  expect(Math.max(0, ...gaps), 'a timer must keep firing while the layout runs').toBeLessThan(500);
});

test('a group at 2 000 VMs drills in, and the table alternative lists every box', async ({ page }) => {
  await page.goto(`${LARGE}/topology?view=node`);
  await expect(boxes(page).first()).toBeVisible({ timeout: 30_000 });
  await page.getByRole('group', { name: /^Group / }).first().click();
  await expect(page).toHaveURL(/focus=node-\d+&group=/);
  await expect(boxes(page).first()).toBeVisible();
  const drawn = await boxes(page).count();
  await page.getByRole('tab', { name: 'Table' }).click();
  await expect(page.getByRole('table', { name: 'Objects in this view' })).toBeVisible();
  await expect(page.getByText(new RegExp(`of ${drawn} items`))).toBeVisible();
});

test('the graph works from the keyboard: Tab to a box, Enter selects it, the panel opens its table', async ({ page }) => {
  await page.goto(`${DEMO}/topology?view=node&focus=node-3`);
  await expect(boxes(page).first()).toBeVisible();
  const vm = page.getByRole('group', { name: /^VM / }).first();
  await vm.focus();
  await page.keyboard.press('Enter');
  const panel = page.getByRole('region', { name: 'Selected object' });
  await expect(panel).toBeVisible();
  await panel.getByRole('link', { name: 'Open in the table' }).press('Enter');
  await expect(page).toHaveURL(/\/vms\?filter=namespace:eq:.+&filter=name:eq:/);
});

for (const scheme of ['light', 'dark'] as const) {
  for (const view of ['overview', 'node', 'vm']) {
    test(`no serious or critical axe violations on the ${view} topology view in the ${scheme} theme, diagram and table`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${DEMO}/topology?view=${view}${view === 'vm' ? '&focus=data/etl-01' : ''}`);
      await expect(boxes(page).first()).toBeVisible();
      await page.getByRole('group').first().focus();
      let found = await new AxeBuilder({ page }).analyze();
      await page.getByRole('tab', { name: 'Table' }).click();
      await expect(page.getByRole('table', { name: 'Objects in this view' })).toBeVisible();
      const table = await new AxeBuilder({ page }).analyze();
      found = { ...found, violations: [...found.violations, ...table.violations] };
      const bad = found.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
}

test('nothing on the topology screen animates for a person who asks for reduced motion', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.goto(`${DEMO}/topology?view=node`);
  await expect(boxes(page).first()).toBeVisible();
  await page.getByRole('group', { name: /^VM / }).first().click();
  await expect(page.getByRole('region', { name: 'Selected object' })).toBeVisible();
  const running = await page.evaluate(() => document.getAnimations().filter((a) => a.playState === 'running').map((a) => a.id || (a.effect as KeyframeEffect | null)?.target?.className || 'animation'));
  expect(running).toEqual([]);
});

test('the third-party notices are served with the page, name ELK and its source', async ({ page }) => {
  const res = await page.request.get(`${DEMO}/third-party-notices.txt`);
  expect(res.status()).toBe(200);
  expect(res.headers()['content-type']).toContain('text/plain');
  const text = await res.text();
  expect(text).toContain('elkjs@0.13.0');
  expect(text).toContain('https://github.com/eclipse-elk/elk');
});

for (const [name, base] of SERVERS) {
  test(`on ${name} every view opens with no error, and the VM view asks for a VM`, async ({ page }) => {
    for (const view of VIEWS) {
      await page.goto(`${base}/topology?view=${view}`);
      await expect(page.getByRole('heading', { level: 1, name: 'Topology' })).toBeVisible();
      if (view === 'vm') await expect(page.getByText(/Choose a VM/)).toBeVisible();
      else await expect(boxes(page).first()).toBeVisible();
      await expect(page.locator('.cds--inline-notification--error'), view).toHaveCount(0);
      await expect(page.getByText(/could not be read/), view).toHaveCount(0);
    }
  });

  test(`on ${name} a VM that does not exist is asked for again, not shown as an error`, async ({ page }) => {
    await page.goto(`${base}/topology?view=vm&focus=vms/ns-23`);
    await expect(page.getByText(/No VM named vms\/ns-23 is in your inventory/)).toBeVisible();
    await expect(page.locator('.cds--inline-notification--error')).toHaveCount(0);
    await expect(page.getByLabel('VM (namespace/name)')).toHaveValue('vms/ns-23');
  });

  test(`on ${name} the overview opens inside its frame with text that can be read`, async ({ page }) => {
    await page.goto(`${base}/topology`);
    await expect(boxes(page).first()).toBeVisible();
    // Let the opening size settle: the frame is resized once, when the diagram opens.
    await page.waitForTimeout(500);
    const frame = (await page.locator('.vl-topo-diagram').boundingBox())!;
    const boxRects = await boxes(page).evaluateAll((els) => els.map((e) => e.getBoundingClientRect().toJSON()));
    expect(boxRects.length).toBeGreaterThan(3);
    for (const r of boxRects) {
      expect(r.x, 'a box must not start left of the frame').toBeGreaterThanOrEqual(frame.x);
      expect(r.x + r.width, 'a box must not end right of the frame').toBeLessThanOrEqual(frame.x + frame.width);
      expect(r.y, 'a box must not start above the frame').toBeGreaterThanOrEqual(frame.y);
      expect(r.y + r.height, 'a box must not end below the frame').toBeLessThanOrEqual(frame.y + frame.height);
    }
    // The size the label is drawn at on screen: its font size times the diagram's zoom.
    const drawn = await page.locator('.vl-topo-label').first().evaluate((el) => {
      const box = el.closest('.vl-topo-box') as HTMLElement;
      return parseFloat(getComputedStyle(el).fontSize) * (box.getBoundingClientRect().width / box.offsetWidth);
    });
    expect(drawn, 'a box label drawn under 11px cannot be read without zooming').toBeGreaterThanOrEqual(11);
  });
}
