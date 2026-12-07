import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: Regional DR is set up for prod, Kasten is installed and IBM's connector runs.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle, captured before VirtLens read these kinds.
const LAB = 'http://127.0.0.1:8184';

test('the Reports section lists DR and backup status', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('button', { name: 'Reports' }).click();
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'DR and backup status' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/drStatus');
  await expect(page.getByRole('heading', { level: 1, name: 'DR and backup status' })).toBeVisible();
  await expect(page.getByTestId('report')).toBeVisible();
});

test('the report says what it reads and does not read, and never says a VM is not protected', async ({ page }) => {
  await page.goto(`${DEMO}/drStatus`);
  await expect(page.getByTestId('report')).toContainText('does not read');
  await expect(page.getByRole('region', { name: 'In plain words' })).toContainText('IBM Cloud Backup and Recovery');
  await expect(page.getByTestId('report')).not.toContainText(/not protected|unprotected|not backed up/i);
  await expect(page.getByTestId('card-vms-value')).not.toHaveText('–');
});

test('the table shows each Regional DR state and the VMs nothing was found for', async ({ page }) => {
  await page.goto(`${DEMO}/drStatus`);
  for (const name of ['VM', 'What VirtLens sees', 'Regional DR', 'Role', 'Last sync', 'Kasten', 'IBM Cloud Backup and Recovery']) {
    await expect(page.getByRole('columnheader', { name: new RegExp(`^${name}`) })).toBeVisible();
  }
  for (const [column, value] of [
    ['regional', 'In a replication group'],
    ['regional', 'Some disks in a replication group'],
    ['kasten', 'A policy selects it'],
    ['seen', 'No DR or backup VirtLens can see'],
  ]) {
    await page.goto(`${DEMO}/drStatus?filter=${column}:eq:${encodeURIComponent(value)}`);
    await expect(page.getByRole('cell', { name: value, exact: true }).first()).toBeVisible();
  }
});

test('the lab bundle says no replication group lists a VM and no Kasten policy selects one', async ({ page }) => {
  await page.goto(`${LAB}/drStatus`);
  await expect(page.getByTestId('report')).toBeVisible();
  await expect(page.getByTestId('card-vms-value')).toHaveText('44');
  await expect(page.getByTestId('report')).toContainText('0 of 44 VMs have disks a replication group on this cluster lists');
  await expect(page.getByTestId('report')).toContainText('0 of 44 VMs are selected by a policy that Kasten uses');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`/drStatus has no accessibility violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${DEMO}/drStatus`);
    await expect(page.getByTestId('report')).toBeVisible();
    await expect(page.getByRole('region', { name: 'In plain words' })).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });
}
