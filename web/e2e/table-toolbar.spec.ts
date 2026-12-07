import { expect, test, type Page } from '@playwright/test';

// The recorded lab bundle at the width of a phone: the search field in a table's toolbar must be wide enough to
// show its whole placeholder, and the toolbar's buttons must stay on the screen.
const LAB = 'http://127.0.0.1:8184';
const PAGES = [
  ['VMs', '/vms'],
  ['Nodes', '/nodes'],
  ['Storage classes', '/storageClasses'],
] as const;

const searchFit = (page: Page) =>
  page.locator('.cds--table-toolbar').getByRole('searchbox').evaluate((input: HTMLInputElement) => {
    const style = getComputedStyle(input);
    const canvas = document.createElement('canvas').getContext('2d')!;
    canvas.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    const text = canvas.measureText(input.placeholder).width;
    const room = input.getBoundingClientRect().width - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    return { text, room, placeholder: input.placeholder };
  });

for (const scheme of ['light', 'dark'] as const) {
  for (const width of [400, 1440]) {
    test.describe(`${scheme} theme, ${width} px`, () => {
      test.use({ colorScheme: scheme, viewport: { width, height: 900 } });

      for (const [label, path] of PAGES) {
        test(`${label}: the search field shows its whole placeholder and the toolbar fits`, async ({ page }) => {
          await page.goto(`${LAB}${path}`);
          await expect(page.getByRole('searchbox')).toBeVisible();
          await page.waitForLoadState('networkidle');
          const { text, room, placeholder } = await searchFit(page);
          expect(room, `"${placeholder}" needs ${Math.ceil(text)} px`).toBeGreaterThanOrEqual(text);
          const out = await page.evaluate(() => {
            const de = document.documentElement;
            const problems: string[] = [];
            if (de.scrollWidth > de.clientWidth) problems.push('the page scrolls sideways');
            for (const el of document.querySelectorAll('.cds--table-toolbar button, .cds--table-toolbar [role="searchbox"]')) {
              const r = el.getBoundingClientRect();
              if (r.width > 0 && (r.right > innerWidth + 0.5 || r.left < -0.5)) problems.push(`${el.textContent || el.className} is cut off`);
            }
            return problems;
          });
          expect(out).toEqual([]);
          await expect(page.getByRole('combobox', { name: 'Views' }).or(page.getByRole('button', { name: 'Views' }))).toBeInViewport();
        });
      }
    });
  }
}

test.describe('400 px', () => {
  test.use({ viewport: { width: 400, height: 900 } });

  test('a search typed in its own row still filters the table', async ({ page }) => {
    await page.goto(`${LAB}/vms`);
    await page.getByRole('searchbox').fill('vm-044');
    await expect(page).toHaveURL(/q=vm-044/);
    await expect(page.getByRole('link', { name: 'vm-044' })).toBeVisible();
  });
});
