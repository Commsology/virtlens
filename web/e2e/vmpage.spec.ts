import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The hand-written demo (no metrics) is the default base URL; the lab bundle has metrics.
const LAB = 'http://127.0.0.1:8184';
// The generated demo bundle, which has nodes as well as VMs.
const DEMO = 'http://127.0.0.1:8183';

async function noSeriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page }).analyze();
  const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
}

test('a VM name in the VMs table opens the VM page, and a deep link opens it directly', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  await page.getByRole('link', { name: 'web-01', exact: true }).click();
  await expect(page).toHaveURL(/\/vms\/prod\/web-01$/);
  await expect(page.getByRole('heading', { level: 1, name: 'web-01' })).toBeVisible();
  await page.goto('/vms/prod/db-01');
  await expect(page.getByRole('heading', { level: 1, name: 'db-01' })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Hardware' }).getByText('vCPUs')).toBeVisible();
});

test('the page shows every block, and in the demo shows sample usage that says it is sample', async ({ page }) => {
  await page.goto('/vms/prod/web-01');
  for (const name of ['Dials', 'Hardware', 'Run settings', 'Health', 'Disks', 'Network interfaces', 'Snapshots']) {
    await expect(page.getByRole('region', { name })).toBeVisible();
  }
  await expect(page.getByRole('region', { name: 'Health' })).toContainText('Health checks are not available yet.');
  await expect(page.getByTestId('dial-availability-value')).toContainText('%');
  await expect(page.getByText(/Sample history made up by the demo/)).toBeVisible();
  for (const id of ['cpu', 'cpuReady', 'memory', 'netRx', 'netTx', 'iopsRead', 'iopsWrite', 'latencyRead', 'latencyWrite']) {
    await expect(page.getByTestId(`dial-${id}-value`)).not.toHaveText('–');
  }
});

test('a VM that is not there says so', async ({ page }) => {
  await page.goto('/vms/prod/nope');
  await expect(page.getByText('No such VM.')).toBeVisible();
});

test('the drawer links to the full page', async ({ page }) => {
  await page.goto('/vms?vm=prod/web-01');
  await page.getByRole('dialog', { name: 'VM web-01' }).getByRole('link', { name: 'Open the full page of web-01' }).click();
  await expect(page).toHaveURL(/\/vms\/prod\/web-01$/);
});

test('with metrics, the dials show the table figures against the VM\'s capacity', async ({ page }) => {
  await page.goto(`${LAB}/vms/ns-23/vm-044`);
  await expect(page.getByTestId('dial-cpu-value')).toContainText('0.024 of');
  await expect(page.getByTestId('dial-memory-value')).toContainText('1.1 GiB of');
  await expect(page.getByTestId('dial-availability-value')).toHaveText('–');
  await expect(page.getByTestId('dial-latencyWrite-value')).toHaveText('–');
});

test('choosing another range keeps the dials on screen: they are not drawn again', async ({ page }) => {
  await page.goto(`${LAB}/vms/ns-23/vm-044`);
  const dial = page.getByTestId('dial-cpu');
  await expect(dial).toBeVisible();
  await dial.evaluate((el) => ((el as HTMLElement & { seen?: boolean }).seen = true));
  const asked = page.waitForRequest((r) => r.url().includes('/metrics?range=7d'));
  await page.getByRole('tab', { name: 'Last 7 days' }).click();
  await asked;
  await expect(page.getByRole('tab', { name: 'Last 7 days' })).toHaveAttribute('aria-selected', 'true');
  expect(await dial.evaluate((el) => (el as HTMLElement & { seen?: boolean }).seen)).toBe(true);
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the VM page has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${LAB}/vms/ns-23/vm-044`);
    await expect(page.getByRole('region', { name: 'Snapshots' })).toBeVisible();
    await expect(page.getByTestId('dial-cpu-value')).toContainText('0.024');
    await noSeriousViolations(page);
  });
}

test('the quick view button does not make a VM row taller than a row of a table without one', async ({ page }) => {
  // The loading skeleton is a table with rows too; only a row inside the loaded table (.vl-table) is a data row.
  const firstRow = () => page.locator('.vl-table tbody tr').first();
  const height = async (url: string) => {
    await page.goto(url);
    const row = firstRow();
    await expect(row).toBeVisible();
    return (await row.boundingBox())!.height;
  };
  const withButton = await height(`${DEMO}/vms`);
  const without = await height(`${DEMO}/nodes`);
  expect(withButton).toBe(without);
  await page.goto(`${DEMO}/vms`);
  await firstRow().screenshot({ path: 'test-results/vm-row.png' });
});
