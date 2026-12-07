import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

// The checkups page reads the generated demo bundle: seven results in four namespaces, one for each state the page can
// say. Running and deleting need a server started with --enable-checkups and a cluster, which no e2e server has, so the
// dialogs are tried against a stubbed API that says checkups are on.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Checkups table says each result in its own state and never Succeeded without the checkup saying so', async ({ page }) => {
  await page.goto('/checkups');
  await expect(page.getByRole('heading', { level: 1, name: 'Checkups' })).toBeVisible();
  await expect(page.getByText('1–7 of 7 items')).toBeVisible();
  const row = (text: string) => page.getByRole('row').filter({ hasText: text });
  await expect(row('virtlens-latency-0a1b2c3d4e')).toContainText('Succeeded');
  await expect(row('virtlens-latency-1b2c3d4e5f')).toContainText('Failed');
  await expect(row('virtlens-latency-1b2c3d4e5f')).toContainText('0 packets received');
  await expect(row('virtlens-latency-3d4e5f6a7b')).toContainText('Running');
  await expect(row('virtlens-storage-4e5f6a7b8c')).toContainText('Not started');
  await expect(row('kubevirt-vm-latency-checkup-config')).toContainText('Timed out');
  await expect(row('storage-checkup-config')).toContainText('Not known');
  await expect(row('virtlens-latency-0a1b2c3d4e')).toContainText('max 0.244 ms');
});

test('without --enable-checkups the page offers no way to run or delete anything and says why', async ({ page }) => {
  await page.goto('/checkups');
  await expect(page.getByText(/Running a checkup is off on this VirtLens/)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Run a checkup' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Delete a run' })).toHaveCount(0);
});

async function checkupsOn(page: Page, preflight: unknown = PREFLIGHT) {
  await page.route('**/api/v1/session', (route) =>
    route.fulfill({ json: { cluster: { name: 'demo-cluster' }, demo: true, checkupsEnabled: true, csrfToken: 'csrf-e2e', user: { name: 'alice', groups: [] } } }),
  );
  await page.route('**/api/v1/checkups/preflight', (route) => route.fulfill({ json: preflight }));
  await page.route('**/api/v1/checkups/run', (route) =>
    route.fulfill({ status: 202, json: { runId: '0a1b2c3d4e', namespace: 'team-a', configMap: 'virtlens-latency-0a1b2c3d4e', job: 'virtlens-latency-0a1b2c3d4e', image: 'x' } }),
  );
  await page.route('**/api/v1/refresh', (route) => route.fulfill({ status: 500, json: { error: 'not in this test' } }));
}

const PREFLIGHT = {
  plan: {
    kind: 'network-latency', title: 'Network latency', namespace: 'team-a', image: 'registry.example/latency:v4.21.0', timeoutMinutes: 5, serviceAccount: 'vm-latency-checkup-sa',
    objects: [
      { kind: 'ConfigMap', name: 'virtlens-latency-<run id>', purpose: 'holds the checkup input and result' },
      { kind: 'Job', name: 'virtlens-latency-<run id>', purpose: 'runs the checkup image once' },
    ],
    notes: ['VirtLens makes one ConfigMap and one Job in team-a, with your own token.', 'VirtLens never makes the service account, roles or role bindings the checkup needs.'],
  },
  permissions: { namespace: 'team-a', objects: [{ kind: 'ServiceAccount', name: 'vm-latency-checkup-sa', state: 'present' }], allPresent: true, anyMissing: false, yaml: '' },
  confirmNamespace: 'team-a',
  confirmToken: 'token-1',
};

test('the dialog is used by keyboard from the button to the started run, and Escape closes it', async ({ page }) => {
  await checkupsOn(page);
  await page.goto('/checkups');
  await page.getByRole('button', { name: 'Run a checkup' }).focus();
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: 'Run a checkup' });
  await expect(dialog).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Namespace' })).toBeFocused();
  await page.keyboard.type('team-a');
  await page.keyboard.press('Tab');
  await page.keyboard.type('blue');
  await page.keyboard.press('Enter');
  await expect(dialog.getByText('Confirm the checkup')).toBeVisible();
  await expect(dialog.getByText('registry.example/latency:v4.21.0')).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Run checkup' })).toBeDisabled();
  await expect(page.getByRole('textbox', { name: 'Type the namespace name to confirm' })).toBeFocused();
  await page.keyboard.type('team-a');
  await page.keyboard.press('Enter');
  await expect(dialog.getByText(/Run 0a1b2c3d4e is starting in team-a/)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
});

test('focus stays inside the dialog while it is open', async ({ page }) => {
  await checkupsOn(page);
  await page.goto('/checkups');
  await page.getByRole('button', { name: 'Run a checkup' }).click();
  const dialog = page.getByRole('dialog', { name: 'Run a checkup' });
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press('Tab');
    expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  }
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the checkups page and both steps of the dialog have no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await checkupsOn(page);
    await page.goto('/checkups');
    await expect(page.locator('tbody tr').first()).toBeVisible();
    const serious = async () => (await new AxeBuilder({ page }).analyze()).violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(await serious()).toEqual([]);
    await page.getByRole('button', { name: 'Run a checkup' }).click();
    await expect(page.getByRole('dialog', { name: 'Run a checkup' })).toBeVisible();
    expect(await serious()).toEqual([]);
    await page.getByRole('textbox', { name: 'Namespace' }).fill('team-a');
    await page.getByRole('textbox', { name: 'Network attachment definition' }).fill('blue');
    await page.getByRole('button', { name: 'Review the checkup' }).click();
    await expect(page.getByText('Confirm the checkup')).toBeVisible();
    expect(await serious()).toEqual([]);
  });
}

test('a namespace without its service account gets the YAML and no Run button, with no serious accessibility problems', async ({ page }) => {
  await checkupsOn(page, { ...PREFLIGHT, permissions: { namespace: 'team-a', objects: [{ kind: 'ServiceAccount', name: 'vm-latency-checkup-sa', state: 'missing' }], allPresent: false, anyMissing: true, yaml: 'apiVersion: v1\nkind: ServiceAccount\nmetadata:\n  name: vm-latency-checkup-sa\n  namespace: team-a' } });
  await page.goto('/checkups');
  await page.getByRole('button', { name: 'Run a checkup' }).click();
  await page.getByRole('textbox', { name: 'Namespace' }).fill('team-a');
  await page.getByRole('textbox', { name: 'Network attachment definition' }).fill('blue');
  await page.getByRole('button', { name: 'Review the checkup' }).click();
  await expect(page.getByText(/Apply this, or ask an administrator to/)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Run checkup' })).toHaveCount(0);
  const results = await new AxeBuilder({ page }).analyze();
  expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
});
