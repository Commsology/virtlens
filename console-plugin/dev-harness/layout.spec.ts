import { expect, test } from '@playwright/test';
import { openPage, PAGES, SPACING_WIDTHS, THEMES, WIDTHS } from './pages';

// The layout rules of the plugin's pages (issue #343), checked in a real browser at each width and theme:
// no two controls overlap, every column heading shows its whole name, the page never scrolls sideways (only a
// table's own container does) and a name in the first column neither wraps nor is cut to fewer than 24 characters.

interface Box {
  what: string;
  x: number;
  y: number;
  w: number;
  h: number;
}

for (const p of PAGES) {
  for (const width of WIDTHS) {
    for (const theme of THEMES) {
      test(`${p.name} at ${width} px, ${theme}`, async ({ page }) => {
        await openPage(page, p.path, width, theme);

        const found = await page.evaluate(() => {
          const main = document.querySelector('main') as HTMLElement;
          // The part of an element that can be seen: its box, cut by every ancestor that clips its overflow.
          const visible = (el: Element) => {
            const r = el.getBoundingClientRect();
            let [x1, y1, x2, y2] = [r.left, r.top, r.right, r.bottom];
            for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
              const s = getComputedStyle(a);
              if (s.overflowX !== 'visible' || s.overflowY !== 'visible') {
                const c = a.getBoundingClientRect();
                [x1, y1, x2, y2] = [Math.max(x1, c.left), Math.max(y1, c.top), Math.min(x2, c.right), Math.min(y2, c.bottom)];
              }
            }
            return x2 - x1 > 0.5 && y2 - y1 > 0.5 ? { x: x1, y: y1, w: x2 - x1, h: y2 - y1 } : null;
          };
          const name = (el: Element) => `${el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') ?? el.textContent ?? '').trim().slice(0, 40)}"`;
          const SELECTOR = 'button, a[href], input:not([type="hidden"]), select, [role="button"]';
          const controls = [...main.querySelectorAll(SELECTOR)].filter((el) => !el.parentElement?.closest(SELECTOR) && getComputedStyle(el).visibility !== 'hidden');
          const boxes = controls.flatMap((el) => {
            const v = visible(el);
            return v ? [{ what: name(el), ...v }] : [];
          });

          const headings = [...main.querySelectorAll('thead th')].flatMap((th) => {
            const text = (th.textContent ?? '').trim();
            if (!text) return [];
            const cut = [th, ...th.querySelectorAll('*')].some((el) => (el as HTMLElement).scrollWidth > (el as HTMLElement).clientWidth + 1 && getComputedStyle(el).overflowX !== 'visible');
            return cut ? [text] : [];
          });

          const scroller = main.querySelector('.pf-v6-c-page__main-container') ?? main;
          const pageSideways = Math.max(document.documentElement.scrollWidth - window.innerWidth, (scroller as HTMLElement).scrollWidth - (scroller as HTMLElement).clientWidth);

          // A name of the first column of the page's own table (the one named as the page is): one line, and, when it
          // is cut, at least 24 characters wide.
          const canvas = document.createElement('canvas').getContext('2d')!;
          const title = main.querySelector('section[aria-labelledby] h2')?.textContent ?? '';
          const own = [...main.querySelectorAll('table')].filter((x) => x.getAttribute('aria-label') === title);
          const names = own.flatMap((x) => [...x.querySelectorAll('tbody tr')]).flatMap((tr) => {
            const td = tr.querySelector('td');
            const text = (td?.textContent ?? '').trim();
            if (!td || !text || text === '–') return [];
            const inner = (td.querySelector('a, .pf-v6-c-truncate') ?? td) as HTMLElement;
            canvas.font = getComputedStyle(inner).font;
            const lines = new Set([...inner.getClientRects()].map((r) => Math.round(r.top))).size;
            const full = canvas.measureText(text).width;
            const room = td.getBoundingClientRect().width;
            const atLeast = Math.min(full, canvas.measureText('x'.repeat(24)).width);
            const wraps = inner.tagName === 'A' ? lines > 1 : inner.getBoundingClientRect().height > parseFloat(getComputedStyle(inner).lineHeight) * 1.5;
            return wraps || room < atLeast ? [`${text}: ${wraps ? 'wraps' : `${Math.round(room)} px wide`}`] : [];
          });
          return { boxes, headings, pageSideways, names };
        });

        const overlaps: string[] = [];
        const b: Box[] = found.boxes;
        for (let i = 0; i < b.length; i++) {
          for (let j = i + 1; j < b.length; j++) {
            const w = Math.min(b[i].x + b[i].w, b[j].x + b[j].w) - Math.max(b[i].x, b[j].x);
            const h = Math.min(b[i].y + b[i].h, b[j].y + b[j].h) - Math.max(b[i].y, b[j].y);
            if (w > 1 && h > 1) overlaps.push(`${b[i].what} overlaps ${b[j].what}`);
          }
        }
        expect.soft(overlaps, 'controls that overlap').toEqual([]);
        expect.soft(found.headings, 'column headings cut short').toEqual([]);
        expect.soft(found.pageSideways, 'the page scrolls sideways by this many pixels').toBeLessThanOrEqual(1);
        expect.soft(found.names, 'names that wrap or are cut to fewer than 24 characters').toEqual([]);
      });
    }
  }
}

// The spacing rules of what the console draws inside its own pages (issue #344), checked in a real browser:
// - nothing touches: two blocks side by side or one above the other are at least 8 px apart;
// - no bare element: every piece of text is held by a PatternFly component, not drawn as the browser's default;
// - a finding of the overview card takes one line, two at most;
// - no card cuts off its own contents;
// - cards that start a column of the overview's grid and stand side by side start at the same height.
const GAP = 8;

for (const p of PAGES.filter((x) => 'spacing' in x && x.spacing)) {
  for (const width of SPACING_WIDTHS) {
    for (const theme of THEMES) {
      test(`spacing of ${p.name} at ${width} px, ${theme}`, async ({ page }) => {
        await openPage(page, p.path, width, theme);
        const found = await page.evaluate((gap) => {
          const main = document.querySelector('main') as HTMLElement;
          const name = (el: Element) => `${el.className.toString().split(' ')[0] || el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') ?? el.textContent ?? '').trim().slice(0, 30)}"`;
          const BLOCKS =
            '.pf-v6-c-card, .pf-v6-c-alert, .pf-v6-c-table, .pf-v6-c-title, .pf-v6-c-content--p, .pf-v6-c-content--small, .pf-v6-c-description-list, .pf-v6-c-button, .pf-v6-c-check, .pf-v6-c-empty-state, .pf-v6-c-list, .pf-v6-c-label, .pf-v6-c-tabs, .pf-v6-c-breadcrumb, h1, h2, h3, h4, p';
          // Blocks inside a table's rows or an alert are that component's own layout; the table or alert is one block.
          const blocks = [...main.querySelectorAll(BLOCKS)].filter((el) => !el.parentElement?.closest('tbody, thead, .pf-v6-c-tooltip, .pf-v6-c-alert') && el.getBoundingClientRect().width > 0.5 && el.getBoundingClientRect().height > 0.5);
          const touching: string[] = [];
          for (let i = 0; i < blocks.length; i++) {
            for (let j = i + 1; j < blocks.length; j++) {
              const [a, b] = [blocks[i], blocks[j]];
              if (a.contains(b) || b.contains(a)) continue;
              const r = a.getBoundingClientRect();
              const s = b.getBoundingClientRect();
              const xOverlap = Math.min(r.right, s.right) - Math.max(r.left, s.left);
              const yOverlap = Math.min(r.bottom, s.bottom) - Math.max(r.top, s.top);
              const yGap = Math.max(s.top - r.bottom, r.top - s.bottom);
              const xGap = Math.max(s.left - r.right, r.left - s.right);
              if ((xOverlap > 1 && yGap < gap) || (yOverlap > 1 && xGap < gap)) touching.push(`${name(a)} and ${name(b)}`);
            }
          }

          const held = (el: Element | null): boolean => {
            for (let e = el; e && e !== main; e = e.parentElement) {
              if ([...e.classList].some((c) => c.startsWith('pf-v6-c-') && !c.startsWith('pf-v6-c-page') && !c.includes('__'))) return true;
              if (e.classList.contains('pf-v6-screen-reader')) return true;
            }
            return false;
          };
          const bare: string[] = [];
          const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
          for (let n = walker.nextNode(); n; n = walker.nextNode()) {
            const text = (n.textContent ?? '').trim();
            if (text && !held(n.parentElement)) bare.push(text.slice(0, 40));
          }

          const longFindings = [...main.querySelectorAll('[data-clamp]')].flatMap((el) => {
            const lines = el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight);
            return lines > 2.2 ? [`${el.textContent}: ${lines.toFixed(1)} lines`] : [];
          });

          const firsts = [...main.querySelectorAll('.pf-v6-l-grid__item')].flatMap((item) => {
            const card = item.querySelector(':scope > .pf-v6-l-stack > .pf-v6-c-card, :scope > .pf-v6-l-stack > * > .pf-v6-c-card');
            return card ? [card.getBoundingClientRect()] : [];
          });
          const misaligned: string[] = [];
          for (let i = 0; i < firsts.length; i++) {
            for (let j = i + 1; j < firsts.length; j++) {
              const [a, b] = [firsts[i], firsts[j]];
              const sideBySide = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 1;
              if (sideBySide && Math.abs(a.top - b.top) > 1) misaligned.push(`cards at ${Math.round(a.top)} and ${Math.round(b.top)} px`);
            }
          }
          const clipped = [...main.querySelectorAll('.pf-v6-c-card')].flatMap((card) => {
            const box = card.getBoundingClientRect();
            const below = [...card.querySelectorAll('*')].some((el) => el.getBoundingClientRect().bottom > box.bottom + 1 && el.getBoundingClientRect().height > 0);
            return below ? [name(card)] : [];
          });
          return { touching, bare, longFindings, misaligned, clipped };
        }, GAP);
        expect.soft(found.touching, 'blocks closer than 8 px').toEqual([]);
        expect.soft(found.bare, 'text no PatternFly component holds').toEqual([]);
        expect.soft(found.longFindings, 'findings that take more than two lines').toEqual([]);
        expect.soft(found.clipped, 'cards that cut off their contents').toEqual([]);
        expect.soft(found.misaligned, 'overview cards side by side that start at different heights').toEqual([]);
      });
    }
  }
}
