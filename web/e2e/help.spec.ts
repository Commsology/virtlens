import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { SECTIONS } from '../src/nav';

const SIGN_IN = 'http://127.0.0.1:8182';

type Help = { pages: Record<string, { path: string; title: string }> };

const helpLink = (page: import('@playwright/test').Page) => page.getByRole('link', { name: /^Help: / });

test('every page of the navigation has a Help link that opens its manual page, which the program serves', async ({ page, request }) => {
  // Forty pages are opened one after another; a busy machine needs more than the default 30 seconds.
  test.setTimeout(180_000);
  const help = (await (await request.get('/api/v1/help')).json()) as Help;
  for (const item of SECTIONS.flatMap((s) => s.items)) {
    await page.goto(`/${item.id}`);
    const link = helpLink(page);
    await expect(link, item.id).toHaveCount(1);
    await expect(link, item.id).toHaveAttribute('href', help.pages[item.id].path);
    await expect(link, item.id).toHaveAttribute('target', '_blank');
    await expect(link, item.id).toHaveAttribute('rel', 'noopener noreferrer');
    const res = await request.get(help.pages[item.id].path);
    expect(res.status(), `${item.id}: ${help.pages[item.id].path}`).toBe(200);
  }
});

test('a table page and a report page open the reference page of that table and that report', async ({ page }) => {
  await page.goto('/vms');
  await expect(helpLink(page)).toHaveAttribute('href', '/docs/table-vms');
  await page.goto('/rightsize');
  await expect(helpLink(page)).toHaveAttribute('href', '/docs/report-rightsize');
});

test('the Help link is reached by the keyboard, shows where the focus is, and opens the manual page in a new tab with Enter', async ({ page, context }) => {
  await page.goto('/vms');
  const link = helpLink(page);
  await expect(link).toHaveCount(1);
  let reached = false;
  for (let i = 0; i < 80 && !reached; i++) {
    await page.keyboard.press('Tab');
    reached = await link.evaluate((el) => el === document.activeElement);
  }
  expect(reached, 'Tab never reached the Help link').toBe(true);
  const focus = await link.evaluate((el) => {
    const s = getComputedStyle(el);
    return { style: s.outlineStyle, width: parseFloat(s.outlineWidth), shadow: s.boxShadow };
  });
  expect((focus.style !== 'none' && focus.width > 0) || focus.shadow !== 'none', 'no visible focus').toBe(true);
  const opened = context.waitForEvent('page');
  await page.keyboard.press('Enter');
  const tab = await opened;
  await tab.waitForLoadState();
  expect(tab.url()).toMatch(/\/docs\/table-vms$/);
  await expect(tab.getByRole('heading', { level: 1 })).toBeVisible();
  expect(page.url()).toMatch(/\/vms$/);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`no serious or critical axe violation with the Help link on a page and on the sign-in page (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    for (const url of ['/vms', `${SIGN_IN}/vms`]) {
      await page.goto(url);
      await expect(helpLink(page)).toHaveCount(1);
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
      const onTheLink = violations.flatMap((v) => v.nodes).filter((n) => n.target.join(' ').includes('vl-help-link'));
      expect(onTheLink, `${url}: any violation on the link`).toEqual([]);
    }
  });
}
