import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const LAB = 'http://127.0.0.1:8184';

async function noSeriousViolationsInActivity(page: Page) {
  const { violations } = await new AxeBuilder({ page }).include('[aria-label="Activity"]').analyze();
  const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
}

test('the demo VM page shows a drain as the cluster and says what the table leaves out', async ({ page }) => {
  await page.goto('/vms/prod/web-02');
  const activity = page.getByRole('region', { name: 'Activity' });
  await expect(activity.getByRole('row', { name: /Migration.*Succeeded.*The cluster/ })).toBeVisible();
  await expect(activity).toContainText('audit log');
  await expect(activity).toContainText('about an hour');
});

test('the lab VM page shows its creation and start, each with how it is known', async ({ page }) => {
  await page.goto(`${LAB}/vms/ns-23/vm-044`);
  const activity = page.getByRole('region', { name: 'Activity' });
  await expect(activity.getByRole('row', { name: /Started.*Succeeded/ })).toBeVisible();
  await expect(activity.getByRole('row', { name: /Created/ })).toBeVisible();
  await expect(activity).toContainText("No events were read, so nothing before the VM's current run is shown from events.");
});

for (const [name, base, path] of [['demo', '', '/vms/prod/web-02'], ['lab', LAB, '/vms/ns-23/vm-044']] as const) {
  for (const scheme of ['light', 'dark'] as const) {
    test(`the activity section on the ${name} bundle has no serious or critical axe violations in the ${scheme} theme, with a note open`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${base}${path}`);
      const activity = page.getByRole('region', { name: 'Activity' });
      await expect(activity.getByRole('row').nth(1)).toBeVisible();
      await activity.getByRole('button', { name: 'How this is known' }).first().click();
      await noSeriousViolationsInActivity(page);
    });
  }
}

test('the demo VM page hides the launcher pod events, counts them, and shows them when asked', async ({ page }) => {
  await page.goto('/vms/prod/web-01');
  const activity = page.getByRole('region', { name: 'Activity' });
  await expect(activity.getByText(/\d+ pod events? hidden/)).toBeVisible();
  await expect(activity.getByRole('row', { name: /Started container/ })).toHaveCount(0);
  await activity.getByRole('checkbox', { name: 'Include pod events' }).check({ force: true });
  await expect(activity.getByRole('row', { name: /Started container/ }).first()).toBeVisible();
  await expect(activity.getByText(/pod events? hidden/)).toHaveCount(0);
  expect(page.url()).toContain('podEvents=1');
});

test('a Warning pod event is in the default list of the demo VM that has one', async ({ page }) => {
  await page.goto('/vms/prod/web-02');
  await expect(page.getByRole('region', { name: 'Activity' }).getByRole('row', { name: /Unhealthy/ })).toBeVisible();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`the activity section with pod events included has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.goto('/vms/prod/web-01?podEvents=1');
    const activity = page.getByRole('region', { name: 'Activity' });
    await expect(activity.getByRole('row', { name: /Started container/ }).first()).toBeVisible();
    await noSeriousViolationsInActivity(page);
  });
}
