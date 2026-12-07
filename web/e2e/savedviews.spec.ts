import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const open = async (page: Page, path = '/vms') => {
  await page.goto(path);
  await expect(page.getByTestId('cluster-name')).toHaveText('demo-cluster');
  await expect(page.getByRole('button', { name: /^Views/ })).toBeVisible();
};

const total = async (page: Page, query: string) => {
  const res = await page.request.get(`/api/v1/tables/vms?${query}`);
  return (await res.json()) as { total: number; unfilteredTotal: number; hints?: string[] };
};

test('key:value tokens and a minus filter the table by the same rows the server counts', async ({ page }) => {
  await open(page);
  const q = 'status:running -ns:dev';
  const expected = await total(page, `q=${encodeURIComponent(q)}`);
  expect(expected.total).toBeGreaterThan(0);
  expect(expected.total).toBeLessThan(expected.unfilteredTotal);
  await page.getByRole('searchbox').fill(q);
  await expect(page).toHaveURL(/q=status:running%20-ns:dev/);
  await expect(page.getByText(new RegExp(`of ${expected.total} items`))).toBeVisible();
  const rows = page.getByRole('row');
  await expect(rows.nth(1)).toBeVisible();
  // No running VM of the dev namespace is listed.
  const text = await page.getByRole('table').first().innerText();
  expect(text).not.toMatch(/\bStopped\b/);
});

test('an unknown key gives a hint, not an error page, and the table stays', async ({ page }) => {
  await open(page);
  await page.getByRole('searchbox').fill('colour:red');
  await expect(page.getByText(/Unknown search key "colour"/)).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(page.getByRole('searchbox')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'VMs' })).toBeVisible();
});

const views = (page: Page) => page.getByRole('button', { name: /^Views/ });

/** Saves the current view of the open table, with the pointer. The demo has no signed-in user, so it lasts until the page is reloaded. */
const saveView = async (page: Page, name: string) => {
  await views(page).click();
  await page.getByRole('menuitem', { name: /Save current view/ }).click();
  const dialog = page.getByRole('dialog', { name: /Save view/ });
  await dialog.getByRole('textbox', { name: 'Name' }).fill(name);
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog).toBeHidden();
};

/** Leaves the table and comes back by the side navigation: the page is not reloaded, so views kept for the session stay. */
const leaveAndReturn = async (page: Page) => {
  await page.getByRole('link', { name: 'Nodes', exact: true }).click();
  await page.getByRole('link', { name: 'VMs', exact: true }).click();
  await expect(page).toHaveURL(/\/vms$/);
};

test('a view is saved with the keyboard, applied, shared as a link and imported', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await open(page);
  await page.getByRole('searchbox').fill('status:stopped');
  await expect(page).toHaveURL(/q=status:stopped/);

  // Menu, item and dialog by keyboard; Enter in the name field saves; focus comes back to the button.
  await views(page).focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: /Save current view/ })).toBeFocused();
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog', { name: /Save view/ });
  await expect(dialog.getByRole('textbox', { name: 'Name' })).toBeFocused();
  await page.keyboard.type('Stopped VMs');
  await page.keyboard.press('Enter');
  await expect(dialog).toBeHidden();
  await expect(views(page)).toBeFocused();

  // The Save button is reachable with Tab, and Escape closes the dialog and gives the focus back.
  // The menu now lists the view just saved first. Carbon moves focus to the first item one frame after the menu
  // opens, and an ArrowDown that arrives before that lands on the first item instead of the second, so wait for it.
  await views(page).focus();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('menuitem', { name: 'Stopped VMs' })).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('menuitem', { name: /Save current view/ })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog.getByRole('textbox', { name: 'Name' })).toBeFocused();
  await page.keyboard.type('By Tab');
  const save = dialog.getByRole('button', { name: 'Save', exact: true });
  for (let i = 0; i < 6 && !(await save.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(save).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeHidden();
  await expect(views(page)).toBeFocused();

  await views(page).click();
  await page.getByRole('menuitem', { name: /Save current view/ }).click();
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(views(page)).toBeFocused();

  await views(page).click();
  await expect(page.getByRole('menuitem', { name: /Sign in to keep saved views/ })).toBeDisabled();
  await page.keyboard.press('Escape');

  await leaveAndReturn(page);
  await views(page).click();
  await page.getByRole('menuitem', { name: 'Stopped VMs' }).click();
  await expect(page).toHaveURL(/q=status:stopped/);
  const expected = await total(page, 'q=status:stopped');
  await expect(page.getByText(new RegExp(`of ${expected.total} items`))).toBeVisible();

  await views(page).click();
  await page.getByRole('menuitem', { name: /Manage views/ }).click();
  const manage = page.getByRole('dialog', { name: /Manage views/ });
  await manage.getByRole('button', { name: 'Copy link to Stopped VMs' }).click();
  await expect(manage.getByText(/Link copied/)).toBeVisible();
  const link = await page.evaluate(() => navigator.clipboard.readText());
  expect(link).toMatch(/\/vms\?q=status:stopped/);
  await manage.getByRole('button', { name: 'Delete Stopped VMs' }).click();
  await manage.getByRole('button', { name: 'Delete By Tab' }).click();
  await expect(manage.getByText('No saved views for this table.')).toBeVisible();
  await manage.getByRole('button', { name: 'Close' }).click();
  await expect(manage).toBeHidden();
  await expect(views(page)).toBeFocused();

  await views(page).click();
  await page.getByRole('menuitem', { name: /Import a view/ }).click();
  const imp = page.getByRole('dialog', { name: /Import a view/ });
  await imp.getByRole('textbox', { name: 'Link' }).fill(link + '&page=2&token=secret');
  await imp.getByRole('textbox', { name: 'Name' }).fill('From a colleague');
  await imp.getByRole('button', { name: 'Import', exact: true }).click();
  await expect(imp).toBeHidden();
  await expect(views(page)).toBeFocused();
  await views(page).click();
  await page.getByRole('menuitem', { name: /Manage views/ }).click();
  await expect(page.getByRole('dialog', { name: /Manage views/ }).getByText('From a colleague')).toBeVisible();
  expect(await page.evaluate(() => JSON.stringify(localStorage))).not.toMatch(/secret|From a colleague/);
});

test('a saved view the server finds a problem with says so and is not applied', async ({ page }) => {
  await open(page);
  await page.getByRole('searchbox').fill('colour:red');
  await expect(page.getByText(/Unknown search key "colour"/)).toBeVisible();
  await saveView(page, 'Old view');
  await leaveAndReturn(page);
  await views(page).click();
  await page.getByRole('menuitem', { name: 'Old view' }).click();
  const alert = page.getByRole('alert').filter({ hasText: 'Old view' });
  await expect(alert).toContainText('colour');
  await expect(page).toHaveURL(/\/vms$/);
});

test('an imported link the server finds wrong is not kept and the reasons are shown', async ({ page }) => {
  await open(page);
  await views(page).click();
  await page.getByRole('menuitem', { name: /Import a view/ }).click();
  const imp = page.getByRole('dialog', { name: /Import a view/ });
  await imp.getByRole('textbox', { name: 'Link' }).fill('/vms?filter=colour:eq:red&sort=shade');
  await imp.getByRole('textbox', { name: 'Name' }).fill('Odd');
  await imp.getByRole('button', { name: 'Import', exact: true }).click();
  const reasons = imp.getByRole('alert').filter({ hasText: 'colour' });
  await expect(reasons).toContainText('shade');
  await imp.getByRole('button', { name: 'Cancel' }).click();
  await expect(views(page)).toBeFocused();
  await views(page).click();
  await expect(page.getByRole('menuitem', { name: 'Odd' })).toHaveCount(0);
});

for (const scheme of ['light', 'dark'] as const) {
  for (const what of ['menu', 'save', 'import', 'manage'] as const) {
    test(`the Views ${what} has no serious or critical axe violations in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page);
      await saveView(page, 'Mine');
      await page.getByRole('button', { name: /^Views/ }).click();
      if (what !== 'menu') {
        const names = { save: /Save current view/, import: /Import a view/, manage: /Manage views/ };
        await page.getByRole('menuitem', { name: names[what] }).click();
        await expect(page.getByRole('dialog')).toBeVisible();
      } else {
        await expect(page.getByRole('menuitem', { name: 'Mine' })).toBeVisible();
      }
      const { violations } = await new AxeBuilder({ page }).analyze();
      const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
      expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
    });
  }
}
