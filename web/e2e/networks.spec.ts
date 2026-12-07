import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The network tables need the generated demo bundle, which has networks, policies and secondary interfaces.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Network interfaces table names every binding and the network each interface is on', async ({ page }) => {
  await page.goto('/nics');
  await expect(page.getByRole('heading', { level: 1, name: 'Network interfaces' })).toBeVisible();
  const headers = await page.locator('.cds--table-header-label').allTextContents();
  expect(headers).toEqual(['VM', 'Namespace', 'Interface', 'Model', 'Binding', 'Network', 'Network attachment', 'MAC address', 'IPv4', 'IPv6']);
  await expect(page.getByText('1–25 of 59 items')).toBeVisible();
  // db-01 has a pod interface and a second one on the localnet network, with an IPv6 address; its link-local one is not shown.
  await page.goto('/nics?q=db-01');
  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: 'masquerade' })).toHaveCount(1);
  const second = rows.filter({ hasText: 'vpc-vlan-205' });
  await expect(second).toContainText('bridge');
  await expect(second).toContainText('Secondary network');
  await expect(second).toContainText('10.205.4.21');
  await expect(second).toContainText('fd00:205::21');
  await expect(second).not.toContainText('fe80');
});

test('binding plugins are named, not blank', async ({ page }) => {
  await page.goto('/nics?filter=binding:in:l2bridge,passt&pageSize=100');
  await expect(page.locator('tbody tr').first()).toBeVisible();
  const cells = await page.locator('tbody tr td:nth-child(5)').allTextContents();
  expect(cells.length).toBe(27);
  expect(new Set(cells)).toEqual(new Set(['l2bridge', 'passt']));
});

test('a network attachment links to the Networks table, filtered to it', async ({ page }) => {
  await page.goto('/nics?q=legacy-app');
  const link = page.getByRole('link', { name: 'prod/legacy-vlan-410' });
  await link.click();
  await expect(page).toHaveURL(/\/networks\?filter=ref:eq:prod%2Flegacy-vlan-410$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Networks' })).toBeVisible();
  const row = page.locator('tbody tr');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('cnv-bridge'.length ? 'NAD' : '');
  await expect(row).toContainText('192.168.77.0/24');
  await expect(row).toContainText('410');
});

test('the Networks table shows every kind, with its topology, subnets, VLAN and namespaces', async ({ page }) => {
  await page.goto('/networks');
  await expect(page.getByRole('heading', { level: 1, name: 'Networks' })).toBeVisible();
  const headers = await page.locator('.cds--table-header-label').allTextContents();
  expect(headers).toEqual(['Name', 'Kind', 'Namespaces', 'Topology', 'Role', 'Subnets', 'VLAN', 'VMs']);
  await expect(page.locator('tbody tr')).toHaveCount(10);
  const cudn = page.getByRole('row').filter({ hasText: 'vpc-vlan-205' }).filter({ hasText: 'CUDN' });
  await expect(cudn).toContainText('data, prod');
  await expect(cudn).toContainText('localnet');
  await expect(cudn).toContainText('205');
  const udn = page.getByRole('row').filter({ hasText: 'dev-primary' }).filter({ hasText: 'UDN' });
  await expect(udn).toContainText('172.31.8.0/22');
});

test('the Node network policies table shows the enactment that failed, with NMState\'s message', async ({ page }) => {
  await page.goto('/nodeNetwork');
  await expect(page.getByRole('heading', { level: 1, name: 'Node network policies' })).toBeVisible();
  await expect(page.locator('tbody tr')).toHaveCount(12);
  const failing = page.getByRole('row').filter({ hasText: 'Failing' });
  await expect(failing).toHaveCount(1);
  await expect(failing).toContainText('node-6');
  await expect(failing).toContainText('br-eth1-localnet');
  await expect(failing).toContainText('port eth1 not found');
  await expect(failing.getByRole('link', { name: 'node-6' })).toHaveAttribute('href', /\/nodes\/node-6$/);
});

for (const view of ['nics', 'networks', 'nodeNetwork']) {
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
