import { expect, test, type Page } from '@playwright/test';

// The recorded lab bundle holds no history, so the test gives the metrics answer a history and an availability
// reason that ends in an address, as a live cluster with short history does. The dials and the page are the real ones.
const LAB = 'http://127.0.0.1:8184';
const VM = `${LAB}/vms/ns-23/vm-044`;
const ADDRESS =
  'https://docs.redhat.com/en/documentation/monitoring_stack_for_red_hat_openshift/5.0/html/configuring_core_platform_monitoring/storing-and-recording-data#configuring-a-persistent-volume-claim_storing-and-recording-data';
const LINK_LABEL = 'Red Hat describes how to add persistent storage';
const SERIES = ['cpu', 'cpu-ready', 'mem-used', 'net-rx', 'net-tx', 'iops-read', 'iops-write', 'latency-read', 'latency-write'];

async function openUsage(page: Page) {
  await page.route('**/api/v1/vms/ns-23/vm-044/metrics*', async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    const now = 1763900000;
    body.series = {
      state: 'ok',
      stepSeconds: 60,
      data: Object.fromEntries(SERIES.map((k, i) => [k, Array.from({ length: 60 }, (_, n) => [now - (60 - n) * 60, 1 + Math.sin(n / 6 + i) + n / 60])])),
    };
    body.availability = { state: 'not_known', percent: null, reason: `Prometheus keeps too little history. ${LINK_LABEL}: ${ADDRESS}` };
    await route.fulfill({ response, json: body });
  });
  await page.goto(VM);
  await expect(page.getByTestId('dial-cpu')).toBeVisible();
  await expect(page.locator('[data-testid="dial-cpu"] rect.chart-grid-backdrop')).toBeVisible();
  await expect(page.locator('[data-testid="dial-cpu"] path.arc-background')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

const DIALS = ['availability', 'cpu', 'cpuReady', 'memory', 'storage', 'netRx', 'netTx', 'iopsRead', 'iopsWrite', 'latencyRead', 'latencyWrite'];

for (const scheme of ['light', 'dark'] as const) {
  for (const [width, label] of [[1440, '1440 px'], [400, '400 px']] as const) {
    test.describe(`${scheme} theme, ${label}`, () => {
      test.use({ colorScheme: scheme, viewport: { width, height: 900 } });

      test('each dial shows its title once, and nothing in a card runs out of it', async ({ page }) => {
        await openUsage(page);
        for (const id of DIALS) {
          const tile = page.getByTestId(`dial-${id}`);
          const over = await tile.evaluate((el) => {
            const box = el.getBoundingClientRect();
            const out: string[] = [];
            if (el.scrollWidth > el.clientWidth) out.push('the card scrolls sideways');
            for (const child of el.querySelectorAll('*')) {
              const r = child.getBoundingClientRect();
              if (r.width > 0 && (r.right > box.right + 0.5 || r.left < box.left - 0.5)) out.push(`${child.tagName}.${child.getAttribute('class')} leaves the card`);
            }
            return out;
          });
          expect(over, `dial ${id}`).toEqual([]);
        }
        for (const [id, title] of [['cpu', 'CPU'], ['memory', 'Memory']] as const) {
          const times = await page.getByTestId(`dial-${id}`).evaluate(
            (el, t) => [...el.querySelectorAll('*')].filter((e) => e.children.length === 0 && e.textContent?.trim() === t).length,
            title,
          );
          expect(times, `${id} title`).toBe(1);
        }
        const availability = page.getByTestId('dial-availability');
        await expect(availability).not.toContainText('https://');
        await expect(availability.getByRole('link', { name: LINK_LABEL })).toHaveAttribute('href', ADDRESS);
      });

      test('the CPU and Memory dials draw a readable arc, and the figure does not overlap it', async ({ page }) => {
        await openUsage(page);
        for (const id of ['cpu', 'memory']) {
          const tile = page.getByTestId(`dial-${id}`);
          const read = await tile.evaluate((el) => {
            const track = el.querySelector('path.arc-background')!;
            const arc = track.getBoundingClientRect();
            const number = el.querySelector('text.gauge-value-number')!.getBoundingClientRect();
            const figure = el.querySelector('[data-testid$="-value"]')!.getBoundingClientRect();
            return {
              arcWidth: arc.width,
              arcHeight: arc.height,
              trackFill: getComputedStyle(track).fill,
              tileBackground: getComputedStyle(el).backgroundColor,
              numberBottom: number.bottom,
              figureTop: figure.top,
              figureLines: Math.round(figure.height / parseFloat(getComputedStyle(el.querySelector('[data-testid$="-value"]')!).lineHeight)),
            };
          });
          expect(read.arcWidth, `${id} arc width`).toBeGreaterThan(120);
          expect(read.arcHeight, `${id} arc height`).toBeGreaterThan(60);
          expect(read.trackFill, `${id} the empty part of the arc is told from the card`).not.toBe(read.tileBackground);
          expect(read.numberBottom, `${id} the percentage and the figure`).toBeLessThanOrEqual(read.figureTop);
          expect(read.figureLines, `${id} figure lines`).toBeLessThanOrEqual(2);
        }
      });

      test('the small history charts have the colour of their card', async ({ page }) => {
        await openUsage(page);
        const charts = page.locator('.vl-dial-line');
        expect(await charts.count()).toBeGreaterThanOrEqual(8);
        const painted = await page.evaluate(() =>
          [...document.querySelectorAll('.vl-dial')].flatMap((tile) => {
            const card = getComputedStyle(tile).backgroundColor;
            return [...tile.querySelectorAll('.vl-dial-line rect.chart-grid-backdrop')]
              .map((rect) => getComputedStyle(rect).fill)
              .filter((fill) => fill !== 'none' && fill !== card)
              .map((fill) => `${tile.getAttribute('data-testid')}: ${fill} on ${card}`);
          }),
        );
        expect(painted).toEqual([]);
      });

      test('the time switch is fully visible after the Usage link of the jump list is used', async ({ page }) => {
        await openUsage(page);
        await page.getByRole('navigation', { name: 'On this page' }).getByRole('link', { name: 'Usage' }).click();
        const hidden = await page.evaluate(() => {
          const jump = document.querySelector('.vl-jump')!.getBoundingClientRect();
          const out: string[] = [];
          for (const button of document.querySelectorAll('#vm-usage .cds--content-switcher button')) {
            const r = button.getBoundingClientRect();
            if (r.top < jump.bottom - 0.5) out.push(`${button.textContent} starts above the bottom of the jump list`);
            const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
            if (!hit || !button.contains(hit)) out.push(`${button.textContent} is covered`);
            if (r.left < 0 || r.right > innerWidth) out.push(`${button.textContent} is cut off at the side`);
          }
          const head = document.querySelector('#vm-usage h2')!.getBoundingClientRect();
          if (head.top < jump.bottom - 0.5) out.push('the heading starts above the bottom of the jump list');
          return out;
        });
        expect(hidden).toEqual([]);
      });
    });
  }
}
