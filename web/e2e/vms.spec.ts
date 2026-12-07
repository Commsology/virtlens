import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const names = (page: Page) => page.locator('tbody tr td:first-child').allTextContents();
const header = (page: Page, label: string) =>
  page.getByRole('columnheader').filter({ has: page.locator('.cds--table-header-label', { hasText: new RegExp(`^${label}$`) }) });

test('the VMs table shows the demo cluster, a dash for what is not known, and pages', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByRole('heading', { level: 1, name: 'VMs' })).toBeVisible();
  await expect(page.getByText('archive-01')).toBeVisible();
  expect(await names(page)).toHaveLength(25);
  await expect(page.getByText('1–25 of 50 items')).toBeVisible();
  await page.getByRole('button', { name: /next page/i }).click();
  await expect(page).toHaveURL(/\/vms\?page=2$/);
  expect(await names(page)).toHaveLength(25);

  await page.goto('/vms?q=sandbox-01');
  const row = page.getByRole('row').filter({ hasText: 'sandbox-01' });
  await expect(row.getByRole('cell', { name: '–' })).toHaveCount(5); // and the two metric columns, which demo mode has no Prometheus for
});

test('a copied URL opens the same view in a new tab', async ({ page, context }) => {
  await page.goto('/vms');
  await page.getByRole('searchbox').fill('prod');
  await page.getByRole('button', { name: 'VM', exact: true }).click();
  await page.getByRole('button', { name: 'Memory', exact: true }).click();
  await page.getByRole('button', { name: 'Memory', exact: true }).click();
  await expect(page).toHaveURL(/q=prod&sort=memory:desc$/);
  const other = await context.newPage();
  await other.goto(page.url());
  await expect(other.getByRole('searchbox')).toHaveValue('prod');
  await expect(header(other, 'Memory')).toHaveAttribute('aria-sort', 'descending');
  const there = await names(other);
  expect(there.length).toBeGreaterThan(3);
  await expect.poll(() => names(page)).toEqual(there);
});

test('the column chooser hides a column and a reload keeps the choice', async ({ page }) => {
  await page.goto('/vms');
  await page.getByRole('combobox', { name: /^Columns/ }).click();
  await page.getByRole('option', { name: 'Guest OS' }).click();
  await expect(header(page, 'Guest OS')).toHaveCount(0);
  await expect(page).toHaveURL(/columns=name,namespace,status,vcpus,memory,node,ip,agent,cpuUsage,memUsage,storage,disks$/);
  await page.goto('/vms');
  await expect(header(page, 'Guest OS')).toHaveCount(0);
  await expect(header(page, 'Node')).toHaveCount(1);
});

test('the CSV is the filtered rows of every page', async ({ page }) => {
  await page.goto('/vms?filter=status:eq:Stopped&sort=name:asc');
  await expect(page.getByText('archive-01')).toBeVisible();
  const onScreen = await names(page);
  const href = await page.getByRole('link', { name: /Export CSV/ }).getAttribute('href');
  const res = await page.request.get(href!);
  expect(res.headers()['content-type']).toContain('text/csv');
  const lines = (await res.text()).trim().split('\n');
  expect(lines.slice(1).map((l) => l.split(',')[0])).toEqual(onScreen);
  expect(lines.length - 1).toBeGreaterThan(3);
});

test('an empty result and an unknown filter are told apart', async ({ page }) => {
  await page.goto('/vms?q=nothing-matches-this');
  await expect(page.getByText('No virtual machines match the current search and filters.')).toBeVisible();
  await page.getByRole('button', { name: 'Clear search and filters' }).click();
  await expect(page).toHaveURL(/\/vms$/);
  await expect(page.getByText('archive-01')).toBeVisible();

  await page.goto('/vms?filter=colour:eq:red');
  await expect(page.getByRole('alert')).toContainText('unknown filter column "colour"');
});

test('every control can be reached and used with the keyboard', async ({ page }) => {
  await page.goto('/vms');
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('searchbox').focus();
  await page.keyboard.type('web');
  await expect(page).toHaveURL(/q=web$/);

  const status = page.getByRole('combobox', { name: /^Status/ });
  await status.focus();
  await page.keyboard.press('Enter');
  // Wait for the menu to open before the next key; under load ArrowDown could arrive before it existed.
  await expect(status).toHaveAttribute('aria-expanded', 'true');
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('option').first()).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/filter=status:in:/);

  const sort = page.getByRole('button', { name: 'Memory', exact: true });
  await sort.focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/sort=memory:asc/);

  const csv = page.getByRole('link', { name: /Export CSV/ });
  await csv.focus();
  await expect(csv).toBeFocused();
  await page.getByRole('button', { name: /next page|previous page/i }).first().focus();
});

// One test per page and theme: axe is CPU-heavy, and three scans in one test shared a single 30 s budget.
for (const scheme of ['light', 'dark'] as const) {
  for (const url of ['/vms', '/vms?q=nothing-matches-this', '/vms?filter=colour:eq:red']) {
    test(`the VMs table (${url}) has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(url);
      await expect(page.getByRole('heading', { level: 1, name: 'VMs' })).toBeVisible();
      await expect(page.locator('.cds--skeleton')).toHaveCount(0);
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, `${url}: ${JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))}`).toEqual([]);
    });
  }
}
