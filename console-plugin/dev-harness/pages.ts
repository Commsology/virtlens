import type { Page } from '@playwright/test';

/** The pages the harness draws: the ones the owner looks at first, and one of each kind of page. */
export const PAGES = [
  { name: 'vms', path: '/virtlens/vms' },
  { name: 'nodes', path: '/virtlens/nodes' },
  { name: 'disks', path: '/virtlens/disks' },
  // A table the fixture's cluster does not have: the empty state.
  { name: 'mtv', path: '/virtlens/mtv' },
  { name: 'rightsize', path: '/virtlens-reports/rightsize' },
  { name: 'capacity', path: '/virtlens-reports/capacity' },
  { name: 'showback', path: '/virtlens-reports/showback' },
  { name: 'health', path: '/virtlens-health' },
  // What the console draws inside its own pages: the cards of Home > Overview > VirtLens and the VirtLens tab of a VM
  // and of a node. These are held to the spacing rules too (issue #344).
  { name: 'overview', path: '/overview', spacing: true },
  { name: 'vm-tab', path: '/vm-tab', spacing: true },
  { name: 'node-tab', path: '/node-tab', spacing: true },
];

export const WIDTHS = [1920, 1568, 1280, 768];
/** The spacing rules are also checked at 1024 px, where the console's overview stacks its cards. */
export const SPACING_WIDTHS = [1920, 1568, 1280, 1024, 768];
export const THEMES = ['light', 'dark'] as const;
export type Theme = (typeof THEMES)[number];

/** Opens a page of the plugin in the harness and waits until every answer has been drawn. */
export async function openPage(page: Page, path: string, width: number, theme: Theme): Promise<void> {
  await page.setViewportSize({ width, height: 1000 });
  await page.goto(`${path}${path.includes('?') ? '&' : '?'}theme=${theme}`);
  await page.waitForLoadState('networkidle');
  await page.waitForFunction(() => !document.querySelector('.pf-v6-c-spinner, .pf-v6-c-skeleton'), undefined, { timeout: 30_000 });
  await page.evaluate(() => document.fonts.ready);
}
