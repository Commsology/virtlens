import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle read as a fixture: six nodes, fifty VMs, and no usage over days.
const DEMO = 'http://127.0.0.1:8183';

test('the Reports section has the three pages', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  const nav = page.getByRole('navigation', { name: 'Side navigation' });
  await nav.getByRole('button', { name: 'Reports' }).click();
  for (const [label, path] of [['Right-sizing', '/rightsize'], ['Licence counts', '/licence'], ['Showback', '/showback']]) {
    await nav.getByRole('link', { name: label }).click();
    await expect.poll(() => new URL(page.url()).pathname).toBe(path);
    await expect(page.getByRole('heading', { level: 1, name: label })).toBeVisible();
    await expect(page.getByTestId('report')).toBeVisible();
  }
});

test('right-sizing shows its thresholds as VirtLens\'s own and says the demo usage is sample data', async ({ page }) => {
  await page.goto(`${DEMO}/rightsize`);
  await page.getByRole('button', { name: 'Show details' }).first().click();
  const box = page.getByRole('region', { name: "VirtLens's own thresholds" });
  await expect(box).toContainText('--rightsize-cpu-percent');
  await expect(box).toContainText("VirtLens's own thresholds, not a standard");
  await expect(page.getByTestId('card-fewer-vcpus-value')).not.toHaveText('–');
  await expect(page.getByText(/Sample usage made up by the demo/).first()).toBeVisible();
  await expect(page.getByTestId('card-stopped-long-value')).not.toHaveText('–');
  await expect(page.getByRole('columnheader', { name: 'Suggestions' })).toBeVisible();
});

test('licence counts are a count, with sockets not known and no statement about licences needed', async ({ page }) => {
  await page.goto(`${DEMO}/licence`);
  await page.getByRole('button', { name: 'Show details' }).first().click();
  await expect(page.getByTestId('card-nodes-value')).toHaveText('6');
  await expect(page.getByTestId('card-sockets-value')).toHaveText('–');
  await expect(page.getByTestId('card-sockets')).toContainText('no source');
  await expect(page.getByRole('region', { name: 'Guest operating systems' })).toContainText('Red Hat Enterprise Linux');
  await expect(page.getByText(/makes no statement about how many licences are needed/)).toBeVisible();
  await expect(page.getByRole('columnheader', { name: 'Physical cores' })).toBeVisible();
});

test('showback rates are typed, give an estimate that is not a bill, and are remembered in this browser', async ({ page }) => {
  await page.goto(`${DEMO}/showback`);
  await expect(page.getByTestId('card-vms-value')).toBeVisible();
  await expect(page.getByRole('region', { name: 'Estimated monthly amounts' })).toHaveCount(0);
  await page.getByLabel('Currency label').fill('USD');
  await page.getByLabel('Rate per vCPU per month').fill('10');
  await page.getByRole('button', { name: 'Apply rates' }).click();
  const amounts = page.getByRole('region', { name: 'Estimated monthly amounts' });
  await expect(amounts).toContainText('not a bill');
  await expect(amounts).toContainText('USD');
  await page.reload();
  await expect(page.getByLabel('Rate per vCPU per month')).toHaveValue('10');
  await expect(page.getByRole('region', { name: 'Estimated monthly amounts' })).toBeVisible();
  await page.getByRole('button', { name: 'Clear rates' }).click();
  await expect(page.getByRole('region', { name: 'Estimated monthly amounts' })).toHaveCount(0);
});

test('the report table can be downloaded as CSV from the export panel', async ({ page }) => {
  await page.goto(`${DEMO}/showback`);
  await page.getByRole('button', { name: 'Export' }).click();
  const download = page.waitForEvent('download');
  await page.getByRole('button', { name: 'This table as CSV' }).click();
  expect((await download).suggestedFilename()).toBe('showback.csv');
});

for (const path of ['/rightsize', '/licence', '/showback']) {
  test(`${path} has no accessibility violations`, async ({ page }) => {
    await page.goto(`${DEMO}${path}`);
    await expect(page.getByTestId('report')).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });
}
