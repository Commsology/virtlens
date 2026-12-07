import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

test('the shell loads and the header names the demo cluster', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByTestId('cluster-name')).toHaveText('demo-cluster');
  const nav = await page.getByRole('navigation', { name: 'Side navigation' }).boundingBox();
  const heading = await page.getByRole('heading', { name: 'Dashboard' }).boundingBox();
  expect(heading!.x).toBeGreaterThanOrEqual(nav!.x + nav!.width);
});

test('the response carries the security headers', async ({ request }) => {
  const res = await request.get('/');
  const csp = res.headers()['content-security-policy'];
  expect(csp).toContain("frame-ancestors 'none'");
  expect(csp).not.toMatch(/script-src[^;]*unsafe-inline/);
  expect(res.headers()['x-content-type-options']).toBe('nosniff');
  expect(res.headers()['referrer-policy']).toBe('no-referrer');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/');
    await expect(page.getByTestId('cluster-name')).toHaveText('demo-cluster');
    await expect(page.locator('html')).toHaveAttribute(
      'data-carbon-theme',
      scheme === 'dark' ? 'g100' : 'g10',
    );
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}

test('a pinned theme is remembered after a reload', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto('/');
  await page.getByRole('button', { name: 'Settings' }).click();
  await page.getByText('Dark', { exact: true }).click();
  await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', 'g100');
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', 'g100');
});

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`the Settings panel in ${scheme}`, () => {
    test.use({ colorScheme: scheme });

    test('Escape closes it and returns focus to the Settings button', async ({ page }) => {
      await page.goto('/vms');
      await expect(page.getByText('archive-01')).toBeVisible();
      const button = page.getByRole('button', { name: 'Settings', exact: true });
      await button.click();
      const theme = page.getByRole('radio').first();
      await expect(theme).toBeVisible();
      await theme.focus();
      await page.keyboard.press('Escape');
      await expect(theme).not.toBeInViewport();
      await expect(button).toBeFocused();
    });

    test('a click on the page behind it closes it', async ({ page }) => {
      await page.goto('/vms');
      await expect(page.getByText('archive-01')).toBeVisible();
      await page.getByRole('button', { name: 'Settings', exact: true }).click();
      const theme = page.getByRole('radio').first();
      await expect(theme).toBeVisible();
      await page.getByText('archive-01').click();
      await expect(theme).not.toBeInViewport();
    });
  });
}
