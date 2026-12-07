import { expect, test } from '@playwright/test';
import { rvtoolsFile } from '../e2e/rvtoolsFile';
import { BASE, finish, shot, steady } from './shots';

// One test for each tutorial of the manual. They run in order, in one browser, and write docs/manual/images.
test.describe.configure({ mode: 'serial' });
test.afterAll(finish);

test.beforeEach(async ({ page }) => {
  await steady(page);
});

test('first sign-in', async ({ page }) => {
  const p = 'tutorial-first-sign-in';
  await page.goto(`${BASE.login}/`);
  await expect(page.getByRole('heading', { level: 1, name: 'Sign in to VirtLens' })).toBeVisible();
  await shot(page, 'first-sign-in-page', 'demo', p, 'Step 1', ['Sign in to VirtLens', 'API address']);
  await page.getByText('API token', { exact: true }).click();
  await page.getByLabel('API address').fill('https://api.example.com:6443');
  await shot(page, 'first-sign-in-token-form', 'demo', p, 'Step 2', ['Cluster CA certificate (optional)']);
  await page.goto(`${BASE.lab}/`);
  await expect(page.locator('.vl-card').first()).toBeVisible();
  await shot(page, 'first-sign-in-dashboard', 'lab', p, 'Step 4', ['Total VMs 44', 'Findings 112', 'Nodes ready 3 of 3']);
});

test('find a VM', async ({ page }) => {
  const p = 'tutorial-find-a-vm';
  await page.goto(`${BASE.demo}/vms`);
  await expect(page.getByText('archive-01')).toBeVisible();
  await shot(page, 'find-vm-table', 'demo', p, 'Step 1', ['archive-01', 'etl-03']);
  await page.getByRole('searchbox').fill('etl');
  await expect(page.getByRole('row')).toHaveCount(4);
  await shot(page, 'find-vm-search', 'demo', p, 'Step 2', ['1–3 of 3 items']);
  await page.getByRole('row').filter({ hasText: 'etl-03' }).getByRole('cell', { name: 'data' }).click();
  await expect(page.getByRole('dialog', { name: 'VM etl-03' })).toBeVisible();
  await shot(page, 'find-vm-quick-view', 'demo', p, 'Step 3', ['ErrorUnschedulable', '512 GiB', 'Open the full page of etl-03']);
  await page.keyboard.press('Escape');
  await page.getByRole('link', { name: 'etl-03', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'etl-03' })).toBeVisible();
  await shot(page, 'find-vm-hardware', 'demo', p, 'Step 4', ['32 (4 sockets × 8 cores × 1 thread)', 'Provisioned storage 30 GiB'], page.getByRole('region', { name: 'Hardware' }));
});

test('health findings', async ({ page }) => {
  const p = 'tutorial-health-findings';
  await page.goto(`${BASE.lab}/health`);
  await expect(page.getByRole('tab', { name: /^Error \(\d+\)/ })).toBeVisible();
  await shot(page, 'health-view', 'lab', p, 'Step 1', ['All (112)', 'Error (1)', 'Warning (45)', 'Info (66)']);
  await page.locator('tbody tr').first().getByRole('button', { name: /expand/i }).click();
  await expect(page.getByText('Impact', { exact: true })).toBeVisible();
  await shot(page, 'health-finding-open', 'lab', p, 'Step 2', ['has been Pending for 14 days', 'Impact', 'Fix']);
  await page.getByRole('tab', { name: /^Warning/ }).click();
  await expect(page).toHaveURL(/severity=warning/);
  await shot(page, 'health-warnings', 'lab', p, 'Step 3', ['Warning (45)']);
});

test('reports', async ({ page }) => {
  const p = 'tutorial-reports';
  await page.goto(`${BASE.lab}/capacity`);
  await expect(page.getByTestId('report')).toBeVisible();
  await shot(page, 'reports-capacity', 'lab', p, 'Step 2', ['Small VMs (2 vCPUs, 4 GiB) that fit 70', 'Medium VMs (4 vCPUs, 16 GiB) that fit 34', 'Large VMs (8 vCPUs, 32 GiB) that fit 16']);
  await page.goto(`${BASE.lab}/rightsize`);
  await expect(page.getByTestId('report')).toBeVisible();
  await shot(page, 'reports-rightsize', 'lab', p, 'Step 3', ['Usage over the last 7 days was not read', 'VMs stopped past the threshold 0']);
  await page.goto(`${BASE.lab}/showback`);
  await expect(page.getByTestId('report')).toBeVisible();
  await shot(page, 'reports-showback', 'lab', p, 'Step 4', ['Namespaces with VMs 5', 'VMs 44']);
});

test('export a workbook', async ({ page }) => {
  const p = 'tutorial-export-workbook';
  await page.goto(`${BASE.demo}/vms`);
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('button', { name: 'Export' }).click();
  await expect(page.getByRole('button', { name: 'Workbook (all tables)' })).toBeVisible();
  await shot(page, 'export-menu', 'demo', p, 'Step 1', ['Workbook (all tables)', 'This table as CSV']);
});

test('compare two workbooks', async ({ page }) => {
  const p = 'tutorial-compare-workbooks';
  const older = await (await page.request.get(`${BASE.demo}/api/v1/export.xlsx`)).body();
  // The newer workbook is the older one's VMs, with one renamed (same UID, new name) and one added.
  const vms = (await (await page.request.get(`${BASE.demo}/api/v1/tables/vms?pageSize=100`)).json()).rows.map((r: { cells: Record<string, string> }) => r.cells);
  const renamed = vms[0];
  const newer = rvtoolsFile(
    [
      ['VM', 'Namespace', 'UID'],
      [`${renamed.name}-renamed`, renamed.namespace, renamed.uid],
      ...vms.slice(1).map((c: Record<string, string>) => [c.name, c.namespace, c.uid]),
      ['brand-new-vm', 'prod', 'uid-brand-new'],
    ],
    'Virtual machines',
  );
  await page.goto(`${BASE.demo}/compare-workbooks`);
  await expect(page.getByText(/are not saved/)).toBeVisible();
  const inputs = page.locator('input[type="file"]');
  await expect(inputs.first()).toBeEnabled();
  await shot(page, 'compare-workbooks-empty', 'demo', p, 'Step 1', ['Older workbook', 'Newer workbook']);
  await inputs.nth(0).setInputFiles({ name: 'last-week.xlsx', mimeType: 'application/octet-stream', buffer: older });
  await inputs.nth(1).setInputFiles({ name: 'this-week.xlsx', mimeType: 'application/octet-stream', buffer: newer });
  await shot(page, 'compare-workbooks-chosen', 'demo', p, 'Step 2', ['last-week.xlsx', 'this-week.xlsx']);
  await page.getByRole('button', { name: 'Compare' }).click();
  await expect(page.getByLabel('Summary')).toBeVisible();
  await shot(page, 'compare-workbooks-summary', 'demo', p, 'Step 3', ['Added 1', 'Removed 0', 'Changed 1', 'Unchanged 49', 'cluster not named, 51 VMs'], page.getByLabel('Summary'));
  await page.getByRole('table', { name: 'Changed VMs' }).getByRole('row', { name: /renamed/ }).getByRole('button', { name: /expand/i }).click();
  await expect(page.getByRole('table', { name: /^Changes to / })).toBeVisible();
  await shot(page, 'compare-workbooks-changed', 'demo', p, 'Step 4', ['archive-01-renamed'], page.getByRole('table', { name: 'Changed VMs' }));
});
