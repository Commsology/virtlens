import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: the KubeVirt roles, bound by namespace and by cluster, a role limited to named VMs.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle (21 November 2026): it holds the cluster's roles and role bindings.
const LAB = 'http://127.0.0.1:8184';

test('the Reports section lists Who can do what', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('button', { name: 'Reports' }).click();
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'Who can do what' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/access');
  await expect(page.getByRole('heading', { level: 1, name: 'Who can do what' })).toBeVisible();
  await expect(page.getByTestId('report')).toBeVisible();
});

test('the report says what its answer rests on and what it leaves out', async ({ page }) => {
  await page.goto(`${DEMO}/access`);
  await page.getByRole('button', { name: 'Show details' }).first().click();
  await expect(page.getByText(/role bindings VirtLens could read/).first()).toBeVisible();
  await expect(page.getByText(/members of a group/).first()).toBeVisible();
  await expect(page.getByTestId('card-subjects-value')).not.toHaveText('–');
});

test('the table has the rights as columns and shows yes, no and named VMs only', async ({ page }) => {
  await page.goto(`${DEMO}/access`);
  for (const name of ['Namespace', 'Subject', 'Role', 'Granted by', 'View', 'Create', 'Delete', 'Console']) {
    await expect(page.getByRole('columnheader', { name: new RegExp(`^${name}`) }).first()).toBeVisible();
  }
  await page.goto(`${DEMO}/access?filter=console:eq:${encodeURIComponent('named VMs only')}`);
  await expect(page.getByRole('cell', { name: 'named VMs only', exact: true }).first()).toBeVisible();
});

test('the lab bundle holds the role bindings, so the report counts its subjects', async ({ page }) => {
  await page.goto(`${LAB}/access`);
  await expect(page.getByTestId('report')).toBeVisible();
  await expect(page.getByTestId('card-subjects-value')).toHaveText('104');
  await expect(page.getByTestId('card-notknown-value')).toHaveText('0');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`/access has no accessibility violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${DEMO}/access`);
    await expect(page.getByTestId('report')).toBeVisible();
    await expect(page.getByRole('region', { name: 'In plain words' })).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });
}
