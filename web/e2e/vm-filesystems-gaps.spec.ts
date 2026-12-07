import { expect, test } from '@playwright/test';

// The lab bundle's VM ns-23/vm-044 has a guest agent but its file systems come from the metrics, so the page shows the
// warning that the guest agent was not read, the line saying where the figures come from, and then the table.
const VM = 'http://127.0.0.1:8184/vms/ns-23/vm-044';

// One step of Carbon's spacing scale ($spacing-05).
const STEP = 16;

for (const scheme of ['light', 'dark'] as const) {
  test.describe(`${scheme} theme`, () => {
    test.use({ colorScheme: scheme, viewport: { width: 1440, height: 1000 } });

    test('the file systems notice, its source line and the table are each one step apart', async ({ page }) => {
      await page.goto(VM);
      const heading = page.getByRole('heading', { level: 4, name: 'File systems' });
      await expect(heading).toBeVisible();
      const gaps = await heading.evaluate((h) => {
        const notice = h.nextElementSibling!;
        const note = notice.nextElementSibling!;
        const table = note.nextElementSibling!;
        const box = (e: Element) => e.getBoundingClientRect();
        return {
          notice: notice.textContent ?? '',
          note: note.textContent ?? '',
          table: table.querySelector('table')?.getAttribute('aria-label') ?? table.getAttribute('aria-label'),
          noticeToNote: Math.round(box(note).top - box(notice).bottom),
          noteToTable: Math.round(box(table).top - box(note).bottom),
        };
      });
      expect(gaps.notice).toContain('The guest agent was not read.');
      expect(gaps.note).toContain('as old as the last scrape');
      expect(gaps.table).toBe('Guest file systems');
      expect(gaps.noticeToNote, 'gap under the notice').toBe(STEP);
      expect(gaps.noteToTable, 'gap under the source line').toBe(STEP);
    });
  });
}
