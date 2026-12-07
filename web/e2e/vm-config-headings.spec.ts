import { expect, test, type Page } from '@playwright/test';

// The lab bundle's VM ns-23/vm-044 has a guest agent, so Logged-in users and File systems are drawn.
const VM = 'http://127.0.0.1:8184/vms/ns-23/vm-044';

interface Heading {
  level: number;
  text: string;
  size: number;
  weight: number;
  above: number;
  below: number;
}

/** Every heading in the Configuration section, with its size and the space to the block before and after it. */
async function headings(page: Page): Promise<Heading[]> {
  await page.goto(VM);
  await expect(page.getByRole('heading', { level: 4, name: 'File systems' })).toBeVisible();
  return page.evaluate(() =>
    [...document.querySelectorAll('#vm-configuration h2, #vm-configuration h3, #vm-configuration h4')].map((h) => {
      const level = Number(h.tagName[1]);
      const style = getComputedStyle(h);
      // A level-3 heading is the first thing in its block, so what is above it is the block before its parent; a level-4
      // heading sits among its siblings. The first block of a section is under the section's own heading, which has its
      // own gap, so it has no "above" here.
      const before = level === 4 ? h.previousElementSibling : h.parentElement!.previousElementSibling;
      const after = h.nextElementSibling;
      const top = h.getBoundingClientRect().top;
      const bottom = h.getBoundingClientRect().bottom;
      return {
        level,
        text: h.textContent ?? '',
        size: Number.parseFloat(style.fontSize),
        weight: Number(style.fontWeight),
        above: before && !before.classList.contains('vl-group-head') ? Math.round(top - before.getBoundingClientRect().bottom) : -1,
        below: after ? Math.round(after.getBoundingClientRect().top - bottom) : -1,
      };
    }),
  );
}

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    test('headings in the Configuration section step down in size from section to sub-section to sub-sub-section', async ({ page }) => {
      const all = await headings(page);
      const sizeOf = (level: number) => new Set(all.filter((h) => h.level === level).map((h) => h.size));
      expect(sizeOf(2).size).toBe(1);
      expect(sizeOf(3).size).toBe(1);
      expect(sizeOf(4).size).toBe(1);
      const [s2, s3, s4] = [2, 3, 4].map((l) => [...sizeOf(l)][0]);
      expect(s2).toBeGreaterThan(s3);
      expect(s3).toBeGreaterThan(s4);
      for (const h of all.filter((x) => x.level > 2)) expect(h.weight).toBeGreaterThanOrEqual(600);
    });

    test('each sub-heading has a gap above it and below it, the same for every heading of its level', async ({ page }) => {
      const all = await headings(page);
      const sub = all.filter((h) => h.level > 2);
      expect(sub.map((h) => h.text)).toEqual(['Hardware', 'Run settings', 'Guest details', 'Logged-in users', 'File systems']);
      for (const level of [3, 4]) {
        const same = sub.filter((h) => h.level === level);
        expect(new Set(same.map((h) => h.below)).size, `gap below the level ${level} headings`).toBe(1);
        const withBefore = same.filter((h) => h.above >= 0);
        expect(new Set(withBefore.map((h) => h.above)).size, `gap above the level ${level} headings`).toBe(1);
      }
      for (const h of sub) expect(h.below, `${h.text}: gap below`).toBeGreaterThanOrEqual(8);
      for (const h of sub.filter((x) => x.above >= 0)) expect(h.above, `${h.text}: gap above`).toBeGreaterThanOrEqual(16);
      // A sub-sub-heading is set apart from what is above it by at least as much as the gap below it.
      const [three] = sub.filter((h) => h.level === 3);
      const [four] = sub.filter((h) => h.level === 4);
      expect(four.below).toBe(three.below);
    });
  });
}
