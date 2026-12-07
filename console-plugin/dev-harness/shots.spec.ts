import { test } from '@playwright/test';
import { openPage, PAGES, THEMES, WIDTHS } from './pages';

// Writes out/<page>-<width>-<theme>.png (the first screen, as a person sees it), out/<page>-<width>-<theme>-tall.png
// (the window made as tall as the page, so the whole page is in one picture) and, for the VMs table,
// out/vms-<width>-<theme>-export.png with the Export menu open, -views.png with the saved views open and -search.png
// with the results of a search across every table. SHOTS=vms,health narrows the pages; SHOT_WIDTHS=1568 narrows the widths.
const only = process.env.SHOTS?.split(',');
const widths = process.env.SHOT_WIDTHS?.split(',').map(Number) ?? WIDTHS;
const out = process.env.SHOT_DIR ?? 'out';

for (const p of PAGES.filter((x) => !only || only.includes(x.name))) {
  for (const width of widths) {
    for (const theme of THEMES) {
      test(`${p.name} at ${width} px, ${theme}`, async ({ page }) => {
        await openPage(page, p.path, width, theme);
        await page.screenshot({ path: `${out}/${p.name}-${width}-${theme}.png` });
        const exportMenu = page.getByRole('button', { name: 'Export', exact: true });
        if (p.name === 'vms' && (await exportMenu.count()) === 1) {
          await exportMenu.click();
          // The menu fades in.
          await page.waitForTimeout(1000);
          await page.screenshot({ path: `${out}/${p.name}-${width}-${theme}-export.png` });
          await page.keyboard.press('Escape');
          await page.getByRole('button', { name: 'Saved views' }).click();
          await page.waitForTimeout(1000);
          await page.screenshot({ path: `${out}/${p.name}-${width}-${theme}-views.png` });
          await page.keyboard.press('Escape');
          await page.getByRole('textbox', { name: 'Search every table' }).fill('ibm-worker');
          await page.keyboard.press('Enter');
          await page.getByRole('heading', { name: /^Search results/ }).waitFor();
          await page.screenshot({ path: `${out}/${p.name}-${width}-${theme}-search.png` });
          await page.getByRole('button', { name: 'Close the search results' }).click();
        }
        // The console's main area, not the window, scrolls; a window as tall as that area's content shows it all.
        const tall = await page.evaluate(() => Math.max(...[...document.querySelectorAll('.pf-v6-c-page__main-container, main')].map((e) => e.scrollHeight)));
        await page.setViewportSize({ width, height: Math.min(tall + 160, 6000) });
        await page.waitForTimeout(200);
        await page.screenshot({ path: `${out}/${p.name}-${width}-${theme}-tall.png` });
      });
    }
  }
}
