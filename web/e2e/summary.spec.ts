import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const SIXTY = 'http://127.0.0.1:8185';

// A PDF page object is written "/Type /Page" and the page tree "/Type /Pages".
const pagesIn = (pdf: Buffer) => (pdf.toString('latin1').match(/\/Type\s*\/Page(?![s\w])/g) ?? []).length;

const open = async (page: Page, base = '') => {
  await page.goto(`${base}/summary`);
  await expect(page.getByRole('heading', { name: 'Estate summary' })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Totals' })).toBeVisible();
};

test('the summary shows the totals and the findings by severity', async ({ page }) => {
  await open(page);
  await expect(page.getByRole('region', { name: 'Totals' })).toContainText('Total VMs');
  const findings = page.getByRole('region', { name: 'Findings' });
  await expect(findings.getByRole('row', { name: /^Error\s*\d+$/ })).toBeVisible();
});

test('the side navigation links to the summary', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'Summary' }).click();
  await expect(page).toHaveURL(/\/summary$/);
});

for (const [format, name] of [['A4', 'A4'], ['Letter', 'Letter']] as const) {
  test(`printed on ${name} the summary of a sixty-node estate fits one page`, async ({ page }, info) => {
    await open(page, SIXTY);
    await page.emulateMedia({ media: 'print' });
    // The shell is not part of the printed page.
    await expect(page.getByRole('navigation', { name: 'Side navigation' })).toBeHidden();
    await expect(page.getByRole('banner')).toBeHidden();
    await page.screenshot({ path: info.outputPath(`summary-print-${name}.png`), fullPage: true });
    const pdf = await page.pdf({ format, printBackground: true });
    expect(pagesIn(pdf)).toBe(1);
  });
}

const LONG = (what: string) => `${what}: `.concat('this is a long explanation of why the figure is what it is and which objects it leaves out, written the way a note about a limited user or a missing metric runs on. '.repeat(1));

for (const [format, name] of [['A4', 'A4'], ['Letter', 'Letter']] as const) {
  test(`printed on ${name} a summary with a long note on every card and a long reason on every chart still fits one page`, async ({ page }, info) => {
    await page.route('**/api/v1/dashboard', async (route) => {
      const body = await (await route.fetch()).json();
      for (const c of body.cards) c.note = LONG(c.id);
      for (const c of body.charts) Object.assign(c, { state: 'unknown', points: [], reason: LONG(c.id) });
      await route.fulfill({ json: body });
    });
    await open(page, SIXTY);
    await page.emulateMedia({ media: 'print' });
    await page.screenshot({ path: info.outputPath(`summary-print-long-${name}.png`), fullPage: true });
    const pdf = await page.pdf({ format, printBackground: true });
    expect(pagesIn(pdf)).toBe(1);
  });
}

test('the page does not open the print dialog by itself', async ({ page }) => {
  await page.addInitScript(() => {
    (window as unknown as { printed: number }).printed = 0;
    window.print = () => {
      (window as unknown as { printed: number }).printed++;
    };
  });
  await open(page);
  expect(await page.evaluate(() => (window as unknown as { printed: number }).printed)).toBe(0);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`no serious or critical axe violations on the summary in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page);
    await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', scheme === 'dark' ? 'g100' : 'g10');
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}
