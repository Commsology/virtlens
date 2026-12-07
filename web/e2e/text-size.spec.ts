import { expect, test, type Page } from '@playwright/test';

// No text on a page may be smaller than Carbon's caption size, 12 px. The lab bundle has metrics, nodes and a VM
// with disks and a network; every visible piece of text on each page is measured as the browser draws it.
const LAB = 'http://127.0.0.1:8184';
const MINIMUM = 12;
// Labels and notes sit beside body text, which is 14 px: they are not set smaller than it.
const BODY = 14;
const PAGES = [
  ['Dashboard', '/'],
  ['VMs', '/vms'],
  ['A VM page', '/vms/ns-23/vm-044'],
  ['Health', '/health'],
  ['Capacity', '/capacity'],
] as const;

const smallText = (page: Page) =>
  page.evaluate((minimum) => {
    const found = new Set<string>();
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const text = node.textContent?.trim();
      const element = node.parentElement;
      if (!text || !element || ['SCRIPT', 'STYLE'].includes(element.tagName)) continue;
      const box = element.getBoundingClientRect();
      const style = getComputedStyle(element);
      if (box.width < 2 || box.height < 2 || style.visibility === 'hidden' || style.display === 'none') continue;
      const size = parseFloat(style.fontSize);
      if (size < minimum) found.add(`${size}px  ${element.tagName.toLowerCase()}.${String(element.getAttribute('class') ?? '').trim().replace(/\s+/g, '.')}  "${text.slice(0, 40)}"`);
    }
    return [...found];
  }, MINIMUM);

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    for (const [label, path] of PAGES) {
      test(`${label}: no text is smaller than ${MINIMUM} px`, async ({ page }) => {
        await page.goto(`${LAB}${path}`);
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
        await page.waitForLoadState('networkidle');
        expect(await smallText(page)).toEqual([]);
      });
    }
  });
}

const sizes = (page: Page, selector: string) =>
  page.locator(selector).evaluateAll((els) => els.filter((e) => e.getBoundingClientRect().width > 2).map((e) => parseFloat(getComputedStyle(e).fontSize)));

const factPair = (page: Page, list: string) =>
  page.locator(list).first().evaluate((dl) => {
    const dt = getComputedStyle(dl.querySelector('dt')!);
    const dd = getComputedStyle(dl.querySelector('dd')!);
    return { dt: parseFloat(dt.fontSize), dd: parseFloat(dd.fontSize), ddWeight: Number(dd.fontWeight), dtWeight: Number(dt.fontWeight), dtColor: dt.color, ddColor: dd.color };
  });

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme, labels and notes`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    test('a fact list steps from label to value by weight and colour, not by a large size gap', async ({ page }) => {
      for (const path of ['/vms/ns-23/vm-044', '/nodes/ibm-worker-001', '/storageClasses']) {
        await page.goto(`${LAB}${path}`);
        if (path === '/storageClasses') await page.locator('tbody a').first().click();
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
        for (const list of ['.vl-facts', '.vl-keyfacts dl']) {
          if (!(await page.locator(list).count())) continue;
          const f = await factPair(page, list);
          expect(f.dt, `${path} ${list} label size`).toBeGreaterThanOrEqual(BODY);
          expect(f.dd - f.dt, `${path} ${list} size gap`).toBeLessThanOrEqual(2);
          expect(f.dtColor, `${path} ${list} colour step`).not.toBe(f.ddColor);
          expect(f.ddWeight, `${path} ${list} weight step`).toBeGreaterThan(f.dtWeight);
        }
      }
    });

    test('filter labels above table dropdowns are as large as body text', async ({ page }) => {
      await page.goto(`${LAB}/vms`);
      await expect(page.getByRole('searchbox')).toBeVisible();
      const found = await sizes(page, 'label.cds--label');
      expect(found.length).toBeGreaterThan(0);
      expect(Math.min(...found)).toBeGreaterThanOrEqual(BODY);
    });

    test('the notes and labels on the Dashboard cards are as large as body text', async ({ page }) => {
      await page.goto(`${LAB}/`);
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
      await page.waitForLoadState('networkidle');
      const found = await sizes(page, '.vl-card-label, .vl-card-note');
      expect(found.length).toBeGreaterThan(0);
      expect(Math.min(...found)).toBeGreaterThanOrEqual(BODY);
    });
  });
}
