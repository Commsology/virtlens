import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The recorded lab bundle, at the width of a phone. Below the large breakpoint the side menu is closed until the
// menu button opens it, and the page under it is usable.
const LAB = 'http://127.0.0.1:8184';
const PAGES = [
  ['Dashboard', '/'],
  ['VMs', '/vms'],
  ['Health', '/health'],
  ['a VM page', '/vms/ns-23/vm-044'],
] as const;

const menuIsAway = (page: Page) =>
  page.locator('.cds--side-nav').evaluate((el) => {
    const r = el.getBoundingClientRect();
    return r.right <= 0 || getComputedStyle(el).visibility === 'hidden' || el.hasAttribute('inert');
  });

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme, 400 px`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 400, height: 900 } });

    for (const [label, path] of PAGES) {
      test(`${label}: the menu is closed on load, the header fits and the page does not scroll sideways`, async ({ page }) => {
        await page.goto(`${LAB}${path}`);
        await expect(page.getByRole('main')).toBeVisible();
        await page.waitForLoadState('networkidle');
        await expect(page.getByRole('button', { name: 'Open menu' })).toBeVisible();
        expect(await menuIsAway(page), 'the menu is away').toBe(true);
        const main = await page.locator('#main-content').boundingBox();
        expect(main!.x).toBeGreaterThanOrEqual(0);
        expect(main!.x).toBeLessThan(40);
        const fit = await page.evaluate(() => {
          const de = document.documentElement;
          const bar = document.querySelector('.cds--header__global')!;
          const out: string[] = [];
          if (de.scrollWidth > de.clientWidth) out.push(`page is ${de.scrollWidth} px wide in a ${de.clientWidth} px window`);
          for (const el of document.querySelectorAll('.cds--header__global > *, .cds--header__name, .cds--header__menu-toggle')) {
            const r = el.getBoundingClientRect();
            if (r.width > 0 && (r.right > innerWidth + 0.5 || r.left < -0.5)) out.push(`${el.getAttribute('aria-label') ?? el.className} is cut off`);
          }
          if (bar.scrollWidth > bar.clientWidth + 0.5) out.push('the header buttons run out of the header');
          return out;
        });
        expect(fit).toEqual([]);
        for (const name of ['Export', 'Settings']) await expect(page.getByRole('button', { name, exact: true })).toBeInViewport();
      });
    }

    test('the menu button opens the menu over the page, a choice closes it, and focus follows', async ({ page }) => {
      await page.goto(`${LAB}/vms`);
      const button = page.getByRole('button', { name: 'Open menu' });
      await button.click();
      await expect(button).toHaveAttribute('aria-expanded', 'true');
      const nav = page.getByRole('navigation', { name: 'Side navigation' });
      await expect(nav).toBeVisible();
      await expect(nav.getByRole('link', { name: 'VMs', exact: true })).toBeFocused();
      await page.getByRole('button', { name: 'Open menu' }).press('Escape');
      expect(await menuIsAway(page)).toBe(true);
      await expect(button).toBeFocused();
      await button.click();
      await nav.getByRole('button', { name: 'Overview' }).click();
      await nav.getByRole('link', { name: 'Dashboard' }).click();
      await expect(page).toHaveURL(`${LAB}/dashboard`);
      expect(await menuIsAway(page)).toBe(true);
      await expect(button).toBeFocused();
    });

    test('the menu has no serious or critical axe violations when open', async ({ page }) => {
      await page.goto(`${LAB}/vms`);
      await page.getByRole('button', { name: 'Open menu' }).click();
      const result = await new AxeBuilder({ page }).include('.cds--side-nav').analyze();
      expect(result.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  });
}

test.describe('1440 px', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('the menu is always shown and there is no menu button', async ({ page }) => {
    await page.goto(`${LAB}/vms`);
    await expect(page.getByRole('navigation', { name: 'Side navigation' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Open menu' })).toBeHidden();
    const nav = await page.locator('.cds--side-nav').boundingBox();
    const main = await page.locator('#main-content').boundingBox();
    expect(main!.x).toBeGreaterThanOrEqual(nav!.x + nav!.width - 1);
  });
});
