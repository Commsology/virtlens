import { expect, test } from '@playwright/test';

// On a cluster the session and the first status are read before the cluster is, so neither holds the name the
// cluster's own objects give. The lab bundle is served with its objects already read, so this test answers the
// session as that cold start would (an address and no name) and the status as loading twice, then with the name.
const LAB = 'http://127.0.0.1:8184';
const NAME = 'dakmjdqf0rpvr8ketsmg';

test('the header, a VM page and the Estate summary show the same cluster name, and never "not known" while loading', async ({ page }) => {
  let statusCalls = 0;
  await page.route('**/api/v1/session', async (route) => {
    const body = await (await route.fetch()).json();
    await route.fulfill({ json: { ...body, cluster: { name: '', address: '172.26.0.1:443' } } });
  });
  await page.route('**/api/v1/status', async (route) => {
    const body = await (await route.fetch()).json();
    statusCalls += 1;
    await route.fulfill({ json: statusCalls <= 2 ? { ...body, state: 'loading', takenAt: undefined, cluster: undefined } : { ...body, cluster: { name: NAME } } });
  });

  const name = page.getByTestId('cluster-name');
  await page.goto(`${LAB}/dashboard`);
  await expect(name).toHaveText('Loading');
  await expect(name).toHaveText(NAME);
  await expect(page.getByText('Cluster name not known')).toHaveCount(0);

  await page.goto(`${LAB}/vms/prod/web-01`);
  await expect(name).toHaveText(NAME);

  await page.goto(`${LAB}/summary`);
  await expect(page.getByTestId('summary').locator('strong').first()).toHaveText(NAME);
  await expect(name).toHaveText(NAME);
  await expect(page.getByText('Cluster name not known')).toHaveCount(0);
});
