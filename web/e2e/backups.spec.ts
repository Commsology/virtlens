import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: OADP is installed, with backups and schedules, and every group of VMs the report names.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle: OADP is installed, and the bundle was captured before VirtLens read Velero.
const LAB = 'http://127.0.0.1:8184';

test('the Reports section lists Backup coverage', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('button', { name: 'Reports' }).click();
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'Backup coverage' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/backups');
  await expect(page.getByRole('heading', { level: 1, name: 'Backup coverage' })).toBeVisible();
  await expect(page.getByTestId('report')).toBeVisible();
});

test('the report says what it reads and does not read, and never says a VM is not backed up', async ({ page }) => {
  await page.goto(`${DEMO}/backups`);
  await page.getByRole('button', { name: 'Show details' }).first().click();
  await expect(page.getByText(/It does not read Veeam, Cohesity/)).toBeVisible();
  await expect(page.getByRole('region', { name: 'In plain words' })).toContainText('no recent backup VirtLens can see');
  await expect(page.getByTestId('report')).not.toContainText(/not backed up/i);
  await expect(page.getByTestId('card-vms-value')).not.toHaveText('–');
});

test('the table has the newest snapshot, the newest backup and its schedule, and shows each coverage group', async ({ page }) => {
  await page.goto(`${DEMO}/backups`);
  for (const name of ['VM', 'Coverage', 'Newest snapshot', 'Newest backup', 'Backup phase', 'Last completed backup', 'Schedule']) {
    await expect(page.getByRole('columnheader', { name: new RegExp(`^${name}`) })).toBeVisible();
  }
  // Filtered by group, because the 50 demo VMs do not all fit on the first page.
  for (const group of ['Snapshot and backup', 'Snapshot', 'Backup', 'No recent backup VirtLens can see']) {
    await page.goto(`${DEMO}/backups?filter=coverage:eq:${encodeURIComponent(group)}`);
    await expect(page.getByRole('cell', { name: group, exact: true }).first()).toBeVisible();
  }
});

test('the lab bundle shows the backup page', async ({ page }) => {
  await page.goto(`${LAB}/backups`);
  await expect(page.getByTestId('report')).toBeVisible();
  await expect(page.getByTestId('card-vms-value')).toHaveText('44');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`/backups has no accessibility violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${DEMO}/backups`);
    await expect(page.getByTestId('report')).toBeVisible();
    await expect(page.getByRole('region', { name: 'In plain words' })).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });
}
