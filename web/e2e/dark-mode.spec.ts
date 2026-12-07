import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { SECTIONS } from '../src/nav';

test.use({ colorScheme: 'dark', viewport: { width: 1440, height: 900 } });

const routes = ['/', ...SECTIONS.flatMap((s) => s.items.map((i) => `/${i.id}`))];

const darkEnough = async (page: Page) => {
  const rgb = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  const [r, g, b] = rgb.match(/\d+/g)!.map(Number);
  expect(r + g + b, `the page background is ${rgb}`).toBeLessThan(3 * 64);
};

const contrast = async (page: Page) => {
  const { violations } = await new AxeBuilder({ page }).withRules(['color-contrast']).analyze();
  expect(violations.map((v) => v.nodes.map((n) => n.target.join(' ') + ' ' + n.any[0]?.message))).toEqual([]);
};

// Every route, with the screenshot of it attached to the report: the page is dark and no text fails contrast.
for (const route of routes) {
  test(`dark: ${route}`, async ({ page }) => {
    await page.goto(route);
    await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', 'g100');
    await page.waitForLoadState('networkidle');
    await test.info().attach(`dark${route.replace(/\//g, '-')}`, { body: await page.screenshot(), contentType: 'image/png' });
    await darkEnough(page);
    await contrast(page);
  });
}

test('dark: the VM page', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  await page.getByRole('link', { name: 'web-01', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'web-01' })).toBeVisible();
  await page.waitForLoadState('networkidle');
  await test.info().attach('dark-vm-page', { body: await page.screenshot({ fullPage: true }), contentType: 'image/png' });
  await darkEnough(page);
  await contrast(page);
});

test('dark: the quick view of a VM', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  await page.getByRole('row').filter({ hasText: 'web-01' }).getByRole('cell', { name: 'prod' }).click();
  await expect(page.getByRole('dialog', { name: 'VM web-01' })).toBeVisible();
  await test.info().attach('dark-quick-view', { body: await page.screenshot(), contentType: 'image/png' });
  await contrast(page);
});

test('dark: the settings panel', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByText('Dark', { exact: true }).click();
  await expect(page.getByLabel('Dark')).toBeChecked();
  await test.info().attach('dark-settings', { body: await page.screenshot(), contentType: 'image/png' });
  await contrast(page);
});

test('dark: the sign-in page', async ({ page }) => {
  await page.goto('http://127.0.0.1:8182/');
  await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
  await test.info().attach('dark-sign-in', { body: await page.screenshot(), contentType: 'image/png' });
  await darkEnough(page);
  await contrast(page);
});

test('a chart takes its colours from the theme chosen in settings, not the one before', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto('/dashboard');
  await expect(page.locator('path.bar').first()).toBeVisible();
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByText('Dark', { exact: true }).click();
  await expect(page.locator('html')).toHaveClass(/cds--g100/);
  const interactive = () => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--cds-interactive').trim());
  const fill = () => page.locator('path.bar').first().evaluate((el) => getComputedStyle(el).fill);
  const toRgb = (hex: string) => {
    const n = parseInt(hex.replace('#', ''), 16);
    return `rgb(${n >> 16}, ${(n >> 8) & 255}, ${n & 255})`;
  };
  await expect.poll(fill).toBe(toRgb(await interactive()));
});
