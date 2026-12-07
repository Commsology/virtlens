import { readFile } from 'node:fs/promises';
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The server with the sign-in page and no cluster, and the demo: the manual is on both, with no sign-in.
const SIGN_IN = 'http://127.0.0.1:8182';
const DEMO = 'http://127.0.0.1:8181';

for (const scheme of ['light', 'dark'] as const) {
  test(`the manual loads with no request to any other place and has no serious accessibility problem (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    const outside: string[] = [];
    page.on('request', (r) => {
      if (!r.url().startsWith(SIGN_IN)) outside.push(r.url());
    });
    await page.goto(`${SIGN_IN}/docs/`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await page.getByRole('link', { name: /sign in to a cluster/i }).first().click();
    await expect(page).toHaveURL(`${SIGN_IN}/docs/getting-started`);
    expect(outside).toEqual([]);
    const result = await new AxeBuilder({ page }).analyze();
    expect(result.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
  });
}

// The manual reads like the app: Plex Sans from the page itself (not a serif default), Carbon's page background in
// each theme, and on a phone the page before the long contents list, with no sideways scrolling.
for (const [scheme, background] of [['light', 'rgb(255, 255, 255)'], ['dark', 'rgb(22, 22, 22)']] as const) {
  test(`the manual page uses the app font and page background (${scheme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${SIGN_IN}/docs/`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    const look = await page.evaluate(async () => {
      await document.fonts.ready;
      const cs = getComputedStyle(document.body);
      return { font: cs.fontFamily, background: cs.backgroundColor, loaded: document.fonts.check('16px "IBM Plex Sans"') };
    });
    expect(look.font).toContain('IBM Plex Sans');
    expect(look.loaded).toBe(true);
    expect(look.background).toBe(background);
  });
}

test('on a phone the manual page comes before the contents and nothing scrolls sideways', async ({ page }) => {
  await page.setViewportSize({ width: 400, height: 800 });
  await page.goto(`${SIGN_IN}/docs/`);
  const main = await page.locator('main').boundingBox();
  const contents = await page.getByRole('navigation', { name: 'Contents' }).boundingBox();
  expect(main!.y).toBeLessThan(contents!.y);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

// The pages the manual lists: every line of the two contents files that is not blank and not a section heading.
// Playwright runs in web/, so the files are one folder up.
async function listedPages(): Promise<number> {
  let n = 0;
  for (const file of ['../docs/manual/contents.txt', '../docs/manual/reference/contents.txt']) {
    const lines = (await readFile(file, 'utf8')).split('\n').map((l) => l.trim());
    n += lines.filter((l) => l !== '' && !l.startsWith('# ')).length;
  }
  return n;
}

test('the search box finds a page and the table of contents lists every page', async ({ page }) => {
  await page.goto(`${SIGN_IN}/docs/`);
  const contents = page.getByRole('navigation', { name: 'Contents' });
  await expect(contents.getByRole('link')).toHaveCount(await listedPages());
  await page.getByRole('searchbox', { name: 'Search the manual' }).fill('kubeconfig');
  await page.getByRole('button', { name: 'Search' }).click();
  await expect(page.getByRole('main').getByRole('link', { name: /Start VirtLens and sign in/ })).toBeVisible();
});

test('a page with no sign-in prints without the navigation', async ({ page }) => {
  await page.goto(`${SIGN_IN}/docs/read-only`);
  await page.emulateMedia({ media: 'print' });
  await expect(page.getByRole('navigation', { name: 'Contents' })).toBeHidden();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
});

test('the footer of the app links to the manual', async ({ page }) => {
  await page.goto(`${DEMO}/vms`);
  await page.getByTestId('manual-footer').getByRole('link', { name: 'Manual' }).click();
  await expect(page).toHaveURL(`${DEMO}/docs/`);
  await expect(page.getByRole('heading', { level: 1, name: /What VirtLens is/ })).toBeVisible();
});

test('a tutorial shows its screenshots from this server, at the width of the page, with no request elsewhere', async ({ page }) => {
  const outside: string[] = [];
  page.on('request', (r) => {
    if (!r.url().startsWith(SIGN_IN)) outside.push(r.url());
  });
  await page.setViewportSize({ width: 400, height: 800 });
  await page.goto(`${SIGN_IN}/docs/tutorial-find-a-vm`);
  const images = page.locator('article img');
  expect(await images.count()).toBeGreaterThanOrEqual(3);
  for (const img of await images.all()) {
    await expect(img).toHaveAttribute('alt', /\S/);
    await img.scrollIntoViewIfNeeded();
    expect(await img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0)).toBe(true);
  }
  // On a phone, an image of 1280 pixels is scaled down and the page does not scroll sideways.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  expect(outside).toEqual([]);
});
