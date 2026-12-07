import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

test('a row click opens the VM drawer with specs, disks and NICs, and Escape closes it', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  const row = page.getByRole('row').filter({ hasText: 'web-01' });
  await row.getByRole('cell', { name: 'prod' }).click();
  const drawer = page.getByRole('dialog', { name: 'VM web-01' });
  await expect(drawer).toBeVisible();
  await expect(page).toHaveURL(/\/vms\?q=web-01&vm=prod\/web-01$/);
  await expect(drawer.getByRole('region', { name: 'Specs' }).getByText('Provisioned storage')).toBeVisible();
  await expect(drawer.getByRole('region', { name: 'Disks' }).getByRole('row', { name: /rootdisk.*virtio/ })).toBeVisible();
  await expect(drawer.getByRole('region', { name: 'Network interfaces' }).getByRole('row', { name: /default.*virtio.*masquerade/ })).toBeVisible();
  await expect(drawer.getByRole('link', { name: 'Open web-01 in the OpenShift console' })).toHaveAttribute(
    'href',
    'https://console-openshift-console.apps.demo.example.test/k8s/ns/prod/kubevirt.io~v1~VirtualMachine/web-01',
  );
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await expect(page).toHaveURL(/\/vms\?q=web-01$/);
});

test('focus goes back to the VM name when the drawer closes, however it was opened and closed', async ({ page }) => {
  await page.goto('/vms?q=web-01');
  const name = page.getByRole('button', { name: 'Quick view of web-01' });
  const drawer = page.getByRole('dialog', { name: 'VM web-01' });

  await name.focus();
  await page.keyboard.press('Enter');
  await expect(drawer).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await expect(name).toBeFocused();

  await page.getByRole('row').filter({ hasText: 'web-01' }).getByRole('cell', { name: 'prod' }).click();
  await expect(drawer).toBeVisible();
  await drawer.getByRole('button', { name: 'Close' }).click();
  await expect(drawer).toBeHidden();
  await expect(name).toBeFocused();
});

test('a copied drawer URL opens the same VM in a new tab', async ({ page, context }) => {
  await page.goto('/vms?vm=prod/db-01');
  await expect(page.getByRole('dialog', { name: 'VM db-01' })).toBeVisible();
  const other = await context.newPage();
  await other.goto(page.url());
  await expect(other.getByRole('dialog', { name: 'VM db-01' })).toBeVisible();
});

test('the added columns can be chosen and appear in the table and the CSV', async ({ page }) => {
  await page.goto('/vms?q=web-01&columns=name,storage,disks,runStrategy,source,console&sort=name:asc');
  await expect(page.getByRole('columnheader', { name: /Provisioned storage/ })).toBeVisible();
  const row = page.getByRole('row').filter({ hasText: 'web-01' });
  await expect(row.getByRole('link', { name: 'Open' })).toHaveAttribute('href', /\/k8s\/ns\/prod\/kubevirt\.io~v1~VirtualMachine\/web-01$/);
  const href = await page.getByRole('link', { name: /Export CSV/ }).getAttribute('href');
  const csv = await (await page.request.get(href!)).text();
  expect(csv.split('\n')[0]).toBe('VM,Provisioned storage (bytes),Disks,Run strategy,Source,Console,Cluster,Cluster UID');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the open drawer has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/vms?vm=prod/web-01');
    const drawer = page.getByRole('dialog', { name: 'VM web-01' });
    await expect(drawer.getByRole('region', { name: 'Disks' })).toBeVisible();
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}
