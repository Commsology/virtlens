import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The lab bundle, which has metrics. The dashboard answer is changed on its way to the page to look like the
// first seconds after start, when the metrics reading is still running; the cards' own notes come from the server,
// whose Go test shows it leaves the sentence out.
const LAB = 'http://127.0.0.1:8184';

type Answer = {
  metricsLoading?: boolean;
  charts: { id: string; state: string; reason?: string; loading?: boolean; note?: string; points: unknown[] }[];
};

async function whileLoading(page: Page, state: { loading: boolean }) {
  await page.route('**/api/v1/dashboard', async (route) => {
    const res = await route.fetch();
    const body: Answer = await res.json();
    if (state.loading) {
      body.metricsLoading = true;
      const load = body.charts.find((c) => c.id === 'nodesByLoad')!;
      Object.assign(load, { state: 'unknown', loading: true, reason: 'Metrics are still loading, so real load is not known yet.', points: [] });
    }
    await route.fulfill({ response: res, json: body });
  });
}

test('while metrics load the page says so once, and the figures arriving move nothing', async ({ page }) => {
  const state = { loading: true };
  await page.clock.install();
  await whileLoading(page, state);
  await page.goto(`${LAB}/`);
  await expect(page.getByTestId('dashboard-loading')).toBeVisible();
  await expect(page.getByText(/metrics are loading/i)).toHaveCount(1);
  await expect(page.getByTestId('chart-nodesByLoad-unknown')).toContainText('–');
  await expect(page.getByTestId('chart-nodesByLoad-unknown')).not.toContainText('Not known');
  await expect(page.getByTestId('chart-vmsByStatus').locator('path.bar').first()).toBeVisible();

  const figures = page.getByRole('region', { name: 'Key figures' });
  const detail = page.getByRole('region', { name: 'Detail' });
  const before = {
    figures: (await figures.boundingBox())!.y,
    detail: (await detail.boundingBox())!.y,
    height: (await detail.boundingBox())!.height,
    card: (await page.getByTestId('card-totalVMs').boundingBox())!.height,
  };

  state.loading = false;
  const reread = page.waitForResponse((r) => r.url().includes('/api/v1/dashboard'));
  await page.clock.fastForward(61_000);
  await reread;
  await expect(page.getByTestId('dashboard-loading')).toHaveCount(0);
  await expect(page.getByTestId('chart-nodesByLoad').locator('path.bar').first()).toBeVisible();

  expect((await figures.boundingBox())!.y).toBe(before.figures);
  expect((await detail.boundingBox())!.y).toBe(before.detail);
  expect((await page.getByTestId('card-totalVMs').boundingBox())!.height).toBe(before.card);
  // The chart that was a dash is drawn in a card as tall as the dash's card, so the Detail section keeps its height.
  expect(Math.abs((await detail.boundingBox())!.height - before.height)).toBeLessThanOrEqual(2);
});

test('the reason a chart waits is one click away', async ({ page }) => {
  await whileLoading(page, { loading: true });
  await page.goto(`${LAB}/`);
  const why = page.getByTestId('chart-nodesByLoad-unknown').getByRole('button', { name: 'Why is this not known?' });
  await why.click();
  await expect(page.getByText('Metrics are still loading, so real load is not known yet.')).toBeVisible();
});

test('a dashboard whose metrics are read shows no loading line and no empty space for one', async ({ page }) => {
  await page.goto(`${LAB}/`);
  await expect(page.getByTestId('dashboard')).toBeVisible();
  await expect(page.getByTestId('dashboard-loading-slot')).toHaveCount(0);
});

for (const scheme of ['light', 'dark'] as const) {
  test.describe(scheme, () => {
    test.use({ colorScheme: scheme });
    test(`the loading line and the waiting chart pass the contrast check in the ${scheme} theme`, async ({ page }) => {
      await whileLoading(page, { loading: true });
      await page.goto(`${LAB}/`);
      await expect(page.getByTestId('dashboard-loading')).toBeVisible();
      await expect(page.getByTestId('chart-vmsByStatus').locator('path.bar').first()).toBeVisible();
      const { violations } = await new AxeBuilder({ page }).withRules(['color-contrast']).analyze();
      expect(violations.map((v) => v.nodes.map((n) => n.target.join(' ') + ' ' + n.any[0]?.message))).toEqual([]);
    });
  });
}
