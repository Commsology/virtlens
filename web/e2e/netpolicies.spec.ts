import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The generated demo bundle: NetworkPolicies, a MultiNetworkPolicy and the switch that turns it on.
const DEMO = 'http://127.0.0.1:8183';
// The lab cluster's recorded bundle, captured before VirtLens read network policies.
const LAB = 'http://127.0.0.1:8184';

test('the Reports section lists Network policy coverage', async ({ page }) => {
  await page.goto(`${DEMO}/`);
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('button', { name: 'Reports' }).click();
  await page.getByRole('navigation', { name: 'Side navigation' }).getByRole('link', { name: 'Network policy coverage' }).click();
  await expect.poll(() => new URL(page.url()).pathname).toBe('/netPolicies');
  await expect(page.getByRole('heading', { level: 1, name: 'Network policy coverage' })).toBeVisible();
  await expect(page.getByTestId('report')).toBeVisible();
});

test('the report says what it reads and does not read, that a NetworkPolicy does not police a secondary network, and never says unprotected', async ({ page }) => {
  await page.goto(`${DEMO}/netPolicies`);
  await page.getByRole('button', { name: 'Show details' }).first().click();
  await expect(page.getByText(/It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall/).first()).toBeVisible();
  const words = page.getByRole('region', { name: 'In plain words' });
  await expect(words).toContainText('no policy VirtLens can see');
  await expect(words).toContainText('A NetworkPolicy does not police a secondary network');
  await expect(page.getByTestId('report')).not.toContainText(/unprotected|not protected/i);
  await expect(page.getByTestId('card-interfaces-value')).not.toHaveText('–');
});

test('the table has the policies and the directions they restrict, and shows each coverage group the demo has', async ({ page }) => {
  await page.goto(`${DEMO}/netPolicies`);
  for (const name of ['VM', 'Interface', 'Network', 'Coverage', 'Policies', 'Ingress', 'Egress', 'Deny-all policy', 'Reason']) {
    await expect(page.getByRole('columnheader', { name: new RegExp(`^${name}`) })).toBeVisible();
  }
  // Filtered by group, because the demo's interfaces run to several pages.
  for (const group of ['Policy selects it', 'No policy VirtLens can see', 'Not known']) {
    await page.goto(`${DEMO}/netPolicies?filter=coverage:eq:${encodeURIComponent(group)}`);
    await expect(page.getByRole('cell', { name: group, exact: true }).first()).toBeVisible();
  }
});

test('the lab bundle holds no policy in the namespaces of its VMs, so every interface has no policy VirtLens can see', async ({ page }) => {
  await page.goto(`${LAB}/netPolicies`);
  await expect(page.getByTestId('report')).toBeVisible();
  await expect(page.getByTestId('card-interfaces-value')).toHaveText('44');
  await expect(page.getByTestId('card-selected-value')).toHaveText('0');
  await expect(page.getByTestId('card-none-value')).toHaveText('44');
  await expect(page.getByTestId('card-notknown-value')).toHaveText('0');
});

for (const scheme of ['light', 'dark'] as const) {
  test(`/netPolicies has no accessibility violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto(`${DEMO}/netPolicies`);
    await expect(page.getByTestId('report')).toBeVisible();
    await expect(page.getByRole('region', { name: 'In plain words' })).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.help}`)).toEqual([]);
  });
}
