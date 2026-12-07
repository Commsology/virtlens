import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { expect, type Locator, type Page } from '@playwright/test';

// The manual's screenshots are taken by screenshots/manual.spec.ts, from the demo or from the cleaned lab bundle and
// from nothing else, in one fixed browser: the viewport, the light theme, the UTC time zone and a frozen clock.
// Each picture is written with an entry in docs/manual/images/sources.json that says which data it came from, which
// internal/manual checks when the server starts.

export const VIEWPORT = { width: 1280, height: 800 };
export const THEME = 'light';
// The time every page believes it is, so a relative time such as "2 hours ago" reads the same on every run.
export const NOW = new Date('2026-11-21T10:00:00Z');

export const BASE = {
  demo: 'http://127.0.0.1:8191',
  bundle: 'http://127.0.0.1:8192',
  lab: 'http://127.0.0.1:8193',
  login: 'http://127.0.0.1:8194',
};

// What a picture was made from. The demo is the program's built-in sample; the demo bundle is the generated sample
// cluster in fixtures/demo; the lab bundle is the cleaned recording of the lab cluster, named by its date.
export const SOURCES = {
  demo: { source: 'demo', version: 'built in' },
  bundle: { source: 'demo', version: 'demo bundle' },
  lab: { source: 'lab-bundle', version: '2026-11-21' },
} as const;

export interface Entry {
  source: string;
  version: string;
  page: string;
  step: string;
  viewport: string;
  theme: string;
  shows: string[];
}

const imagesDir = fileURLToPath(new URL('../../docs/manual/images/', import.meta.url));
const sidecarPath = `${imagesDir}sources.json`;
const entries: Record<string, Entry> = {};

// 'write' replaces the files in docs/manual/images. 'check' takes the pictures again and fails when one differs from
// the committed file by more than 0.1% of its pixels, or when the record of sources differs at all.
export const MODE = process.env.SCREENSHOT_MODE === 'check' ? 'check' : 'write';

/** Make the page deterministic before it loads: a frozen clock, and no caret or animation. */
export async function steady(page: Page) {
  await page.clock.setFixedTime(NOW);
}

/** Take one picture of the page, or of one element, and record where it came from. */
export async function shot(
  page: Page,
  name: string,
  from: keyof typeof SOURCES,
  manualPage: string,
  step: string,
  shows: string[] = [],
  target?: Locator,
) {
  const options = { animations: 'disabled', caret: 'hide' } as const;
  const file = `${name}.png`;
  // The picture is compared with its committed file only to within 0.1% of its pixels, which a changed number in a card
  // does not exceed, so the text the page is meant to show is asserted too, and recorded for a reviewer to read.
  // innerText, with every run of white space as one space, so a label and the number under it read "Total VMs 44".
  const seen = async () => ((await (target ?? page.locator('body')).innerText()) as string).replace(/\s+/g, ' ');
  for (const text of shows) await expect.poll(seen, { message: `the screen shows "${text}"` }).toContain(text);
  const image = await (target ?? page).screenshot(options);
  if (MODE === 'check') expect(image).toMatchSnapshot(file);
  else writeFileSync(`${imagesDir}${file}`, image);
  entries[file] = { ...SOURCES[from], page: manualPage, step, viewport: `${VIEWPORT.width}x${VIEWPORT.height}`, theme: THEME, shows };
}

/** Write, or in check mode compare, the record of sources. Call once, after every picture. */
export function finish() {
  const sorted = Object.fromEntries(Object.entries(entries).sort(([a], [b]) => a.localeCompare(b)));
  const text = `${JSON.stringify({ images: sorted }, null, 2)}\n`;
  if (MODE === 'check') expect(text).toBe(readFileSync(sidecarPath, 'utf8'));
  else writeFileSync(sidecarPath, text);
}
