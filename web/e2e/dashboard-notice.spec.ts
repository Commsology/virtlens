import { expect, test } from '@playwright/test';

// The lab bundle keeps 3.2 days of metrics, so its Dashboard shows the notice that ends in a link button. At the width
// of a phone the text of that button wraps; the whole text must stay inside the notice.
const LAB = 'http://127.0.0.1:8184';

for (const scheme of ['light', 'dark'] as const) {
  for (const width of [400, 1440]) {
    test.describe(`${scheme} theme, ${width} px`, () => {
      test.use({ colorScheme: scheme, viewport: { width, height: 900 } });

      test('the link button of the history notice is inside the notice', async ({ page }) => {
        await page.goto(`${LAB}/`);
        const notice = page.getByTestId('dashboard-notice');
        await expect(notice).toBeVisible();
        const button = notice.getByRole('button', { name: /Red Hat describes how to add persistent storage/ });
        await expect(button).toBeVisible();
        const [n, b, textBottom] = await Promise.all([
          notice.boundingBox(),
          button.boundingBox(),
          button.evaluate((el) => {
            const range = document.createRange();
            range.selectNodeContents(el);
            return range.getBoundingClientRect().bottom;
          }),
        ]);
        expect(b!.y + b!.height, 'the button ends inside the notice').toBeLessThanOrEqual(n!.y + n!.height + 0.5);
        expect(textBottom, 'the last line of the link text ends inside the notice').toBeLessThanOrEqual(n!.y + n!.height + 0.5);
        const de = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        expect(de, 'the page does not scroll sideways').toBeLessThanOrEqual(0);
      });
    });
  }
}
