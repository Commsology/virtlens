import { readFile } from 'node:fs/promises';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

async function openDialog(page: Page) {
  await page.goto('/vms');
  await expect(page.getByText('archive-01')).toBeVisible();
  await page.getByRole('button', { name: 'Export', exact: true }).click();
  await page.getByRole('button', { name: 'Report…' }).click();
  await expect(page.getByRole('dialog', { name: 'Export a report' })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: 'Disks' })).toBeChecked();
}

test('the export dialog saves an HTML report of the namespace typed, named by cluster and minute', async ({ page }) => {
  await openDialog(page);
  await page.getByRole('textbox', { name: 'Namespaces' }).fill('data');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Export report' }).click()]);
  expect(download.suggestedFilename()).toMatch(/^virtlens-demo-cluster-\d{8}-\d{4}\.html$/);
  const html = await readFile((await download.path())!, 'utf8');
  const rows = [...html.matchAll(/<section id="t-vms"[\s\S]*?<\/section>/g)][0][0].match(/data-row="[^"]*"/g) ?? [];
  expect(rows.length).toBe(7);
  expect(rows.every((r) => r.startsWith('data-row="data/'))).toBe(true);
});

test('the export dialog saves an Ansible inventory and a PDF summary', async ({ page }) => {
  await openDialog(page);
  await page.getByRole('radio', { name: 'Ansible inventory' }).check({ force: true });
  let [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Export report' }).click()]);
  expect(download.suggestedFilename()).toMatch(/-inventory\.yml$/);
  expect(await readFile((await download.path())!, 'utf8')).toContain('virtlens_address_not_known');
  await openDialog(page);
  await page.getByRole('radio', { name: 'PDF summary' }).check({ force: true });
  [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Export report' }).click()]);
  expect(download.suggestedFilename()).toMatch(/-summary\.pdf$/);
  expect((await readFile((await download.path())!)).subarray(0, 5).toString()).toBe('%PDF-');
});

test('a name the server refuses is shown in the dialog and nothing is saved', async ({ page }) => {
  await openDialog(page);
  await page.getByRole('textbox', { name: 'Namespaces' }).fill('Bad_Name');
  await page.getByRole('button', { name: 'Export report' }).click();
  await expect(page.getByText('is not a namespace name')).toBeVisible();
  await expect(page.getByRole('dialog', { name: 'Export a report' })).toBeVisible();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the open export dialog has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openDialog(page);
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });

  test(`the exported HTML report passes axe in the ${scheme} scheme and asks for nothing from the network`, async ({ page }) => {
    const res = await page.request.get('/api/v1/export?format=html&section=vms&section=nodes&section=findings');
    expect(res.status()).toBe(200);
    const html = await res.text();
    await page.emulateMedia({ colorScheme: scheme });
    const requests: string[] = [];
    page.on('request', (r) => requests.push(r.url()));
    await page.setContent(html);
    await expect(page.getByRole('heading', { name: 'Virtual machines' })).toBeVisible();
    const { violations } = await new AxeBuilder({ page }).analyze();
    expect(violations.map((v) => [v.id, v.impact, v.nodes.map((n) => n.target)])).toEqual([]);
    expect(requests.filter((u) => !u.startsWith('about:') && !u.startsWith('data:'))).toEqual([]);
  });
}
