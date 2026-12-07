import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

// The certificates table needs the generated demo bundle: five cert-manager Certificates, the kubelets' and the
// API server's figures, and the certificates VirtLens never reads.
test.use({ baseURL: 'http://127.0.0.1:8183' });

test('the Certificates table says what expires soon, what renews itself and what it cannot tell', async ({ page }) => {
  await page.goto('/certificates');
  await expect(page.getByRole('heading', { level: 1, name: 'Certificates' })).toBeVisible();
  await page.getByRole('button', { name: 'Show details' }).first().click();
  await expect(page.getByText('VirtLens does not read Secrets')).toBeVisible();
  await expect(page.getByText('1–21 of 21 items')).toBeVisible();

  const legacy = page.getByRole('row').filter({ hasText: 'legacy-tls' });
  await expect(legacy).toContainText('Expires within 7 days');
  await expect(legacy).toContainText('Issuer/internal-ca');
  await expect(legacy).toContainText('renewal is overdue');
  const api = page.getByRole('row').filter({ hasText: 'api-tls' });
  await expect(api).toContainText('Renewal scheduled');
  const kubelet = page.getByRole('row').filter({ hasText: 'Kubelet client certificate, node-3' });
  await expect(kubelet).toContainText('Expires within 3 days');
  const unissued = page.getByRole('row').filter({ hasText: 'new-tls' });
  await expect(unissued).toContainText('Not known');
  await expect(unissued).toContainText('has not issued it yet');
  const ingress = page.getByRole('row').filter({ hasText: 'Ingress default certificate' });
  await expect(ingress).toContainText('Not known');
  await expect(ingress).toContainText('so VirtLens cannot tell whether it is close to expiry');
});

test('the Health view lists the certificates close to expiry', async ({ page }) => {
  await page.goto('/health?kind=platform');
  await expect(page.getByText('dev/legacy-tls').first()).toBeVisible();
  await expect(page.getByText('Kubelet client certificate, node-3').first()).toBeVisible();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the certificates table has no serious accessibility problems in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/certificates');
    await expect(page.locator('tbody tr').first()).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical')).toEqual([]);
  });
}
