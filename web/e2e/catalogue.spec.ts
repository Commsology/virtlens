import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The catalogue tables need the generated demo bundle.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Templates table lists templates, instance types and preferences with how many VMs use them', async ({ page }) => {
  await page.goto('/templates');
  await expect(page.getByRole('heading', { level: 1, name: 'Templates and instance types' })).toBeVisible();
  const headers = await page.locator('.cds--table-header-label').allTextContents();
  expect(headers).toEqual(['Name', 'Kind', 'Namespace', 'vCPUs', 'Memory', 'OS', 'Workload', 'Flavor', 'Used by', 'Deprecated']);
  await expect(page.getByText('1–18 of 18 items')).toBeVisible();
  const deprecated = page.getByRole('row').filter({ hasText: 'centos7-server-small' });
  await expect(deprecated).toContainText('Yes');
  const medium = page.getByRole('row').filter({ hasText: 'u1.medium' });
  await expect(medium).toContainText('Cluster instance type');
  await expect(medium).toContainText('4 GiB');
  const pref = page.getByRole('row').filter({ hasText: 'rhel.9' }).filter({ hasText: 'Cluster preference' });
  await expect(pref.locator('td').nth(8)).toHaveText('3');
});

test('the Quotas table shows a quota near its limit and one over it', async ({ page }) => {
  await page.goto('/quotas');
  await expect(page.getByRole('heading', { level: 1, name: 'Quotas' })).toBeVisible();
  const over = page.getByRole('row').filter({ hasText: 'data' }).filter({ hasText: 'requests.cpu' });
  await expect(over).toContainText('101.69');
  const near = page.getByRole('row').filter({ hasText: 'dev' }).filter({ hasText: 'requests.cpu' });
  await expect(near).toContainText('97.5');
});

test('the Limits table shows a row for each resource of a limit range', async ({ page }) => {
  await page.goto('/limits');
  await expect(page.getByRole('heading', { level: 1, name: 'Limits' })).toBeVisible();
  await expect(page.locator('tbody tr')).toHaveCount(7);
  await expect(page.getByRole('row').filter({ hasText: 'PersistentVolumeClaim' })).toContainText('500Gi');
});

test('the Migrations table counts the failures of a VM and shows durations in seconds', async ({ page }) => {
  await page.goto('/migrations?q=gateway-01');
  await expect(page.getByRole('heading', { level: 1, name: 'Migrations' })).toBeVisible();
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(4);
  for (const row of await rows.all()) {
    await expect(row).toContainText('Failed');
    await expect(row).toContainText('node-6');
    await expect(row).toContainText('5m');
    await expect(row).toContainText('timed out');
  }
  await page.goto('/migrations?q=evacuation');
  const evac = page.getByRole('row').filter({ hasText: 'web-02' });
  await expect(evac).toContainText('Evacuation');
  await expect(evac).toContainText('38s');
});

test('the MTV table shows plans, runs and providers', async ({ page }) => {
  await page.goto('/mtv');
  await expect(page.getByRole('heading', { level: 1, name: 'MTV plans' })).toBeVisible();
  // Five plans (move-erp is the storage tables' plan, which the demo also gives a source and a VM), four runs and three providers.
  await expect(page.locator('tbody tr')).toHaveCount(12);
  const failed = page.getByRole('row').filter({ hasText: 'wave-2-db' }).filter({ hasText: 'Plan' });
  await expect(failed).toContainText('Failed');
  await expect(failed).toContainText('vcenter-prod');
  const never = page.getByRole('row').filter({ hasText: 'wave-4-legacy' });
  await expect(never).toContainText('Ready');
});

test('the Events table is newest first, replaces addresses and links a launcher pod to its VM', async ({ page }) => {
  await page.goto('/events');
  await expect(page.getByRole('heading', { level: 1, name: 'Events' })).toBeVisible();
  await expect(page.locator('tbody tr').first()).toContainText('mig-01');
  const unhealthy = page.getByRole('row').filter({ hasText: 'Unhealthy' });
  await expect(unhealthy).toContainText('dial tcp [address]: connect: connection refused');
  await expect(unhealthy.getByRole('link', { name: 'web-02' })).toHaveAttribute('href', '/vms/prod/web-02');
});

test('the Operators table shows each component with its version and the one that is degraded', async ({ page }) => {
  await page.goto('/operators');
  await expect(page.getByRole('heading', { level: 1, name: 'Operators' })).toBeVisible();
  const hco = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'kubevirt-hyperconverged', exact: true }) });
  await expect(hco).toContainText('4.21.17');
  await expect(hco).toContainText('Available');
  const hostpath = page.getByRole('row').filter({ hasText: 'Degraded' }).filter({ hasText: 'HostPathProvisioner' });
  await expect(hostpath).toContainText('daemon set is not ready on 1 node');
  // KubeDescheduler's conditions are not the shared ones: its status is not known.
  const descheduler = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'Descheduler', exact: true }) });
  await expect(descheduler.locator('td').nth(7)).toHaveText('–');
});

for (const view of ['templates', 'quotas', 'limits', 'migrations', 'mtv', 'events', 'operators']) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`the ${view} table has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`/${view}`);
      await expect(page.locator('tbody tr').first()).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
    });
  }
}
