import { expect, test } from '@playwright/test';

// The recorded lab bundle, at the width of a phone: each severity tab shows its whole name and count.
test.use({ baseURL: 'http://127.0.0.1:8184' });

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme });

    for (const width of [400, 1440]) {
      test(`${width} px: the four tabs of the Health page are read in full and stay on the screen`, async ({ page }) => {
        await page.setViewportSize({ width, height: 900 });
        await page.goto('/health');
        const tabs = page.getByRole('tab');
        await expect(tabs).toHaveCount(4);
        await expect(tabs.nth(1)).toHaveText(/^Error \(\d+\)$/);
        const problems = await page.evaluate(() => {
          const out: string[] = [];
          for (const tab of document.querySelectorAll('[role="tab"]')) {
            const name = tab.textContent;
            const r = tab.getBoundingClientRect();
            if (r.left < -0.5 || r.right > innerWidth + 0.5) out.push(`${name} is off the screen`);
            for (const el of [tab, ...tab.querySelectorAll('*')]) {
              if (el.scrollWidth > el.clientWidth + 0.5) out.push(`${name} is cut off (${el.scrollWidth} px of text in ${el.clientWidth} px)`);
            }
          }
          const de = document.documentElement;
          if (de.scrollWidth > de.clientWidth) out.push(`the page is ${de.scrollWidth} px wide in a ${de.clientWidth} px window`);
          return out;
        });
        expect(problems).toEqual([]);
      });
    }
  });
}
