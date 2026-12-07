import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const open = async (page: Page, path = '/vms') => {
  await page.goto(path);
  await expect(page.getByTestId('cluster-name')).toHaveText('demo-cluster');
};

const searchField = (page: Page) => page.getByRole('dialog').getByRole('combobox', { name: 'Search' });

test('Ctrl-K or Cmd-K opens the search, a name is found and Enter opens its row', async ({ page }) => {
  await open(page);
  await page.keyboard.press('ControlOrMeta+k');
  await expect(searchField(page)).toBeFocused();
  await searchField(page).fill('etl-01');
  await expect(page.getByRole('option', { name: /etl-01/ }).first()).toBeVisible();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('dialog')).toBeHidden();
  await expect(page).toHaveURL(/\/vms\?filter=name:eq:etl-01&filter=namespace:eq:data$/);
  await expect(page.getByRole('row', { name: /etl-01/ })).toBeVisible();
  await expect(page.getByRole('row')).toHaveCount(2);
});

test('the arrow keys move through every result and wrap round', async ({ page }) => {
  await open(page);
  await page.keyboard.press('ControlOrMeta+k');
  await searchField(page).fill('prod');
  const options = page.getByRole('dialog').getByRole('option');
  await expect(options.first()).toBeVisible();
  const n = await options.count();
  expect(n).toBeGreaterThan(1);
  await page.keyboard.press('ArrowUp');
  await expect(options.nth(n - 1)).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ArrowDown');
  await expect(options.first()).toHaveAttribute('aria-selected', 'true');
});

test('an IP prefix and a MAC address in another form find the interface', async ({ page }) => {
  await open(page);
  await page.keyboard.press('ControlOrMeta+k');
  await searchField(page).fill('10.205.4.');
  await expect(page.getByRole('group', { name: 'Network interfaces' })).toBeVisible();
  await searchField(page).fill('02-00-00-2C-27-F7');
  await expect(page.getByRole('group', { name: 'Network interfaces' }).getByRole('option').first()).toContainText('02:00:00:2c:27:f7');
});

test('the result count is announced, and Escape closes the search and gives the focus back', async ({ page }) => {
  await open(page);
  await page.getByRole('searchbox').focus();
  await page.keyboard.press('ControlOrMeta+k');
  await searchField(page).fill('etl-01');
  await expect(page.getByRole('status')).toContainText(/\d+ results? in \d+ tables?/);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toBeHidden();
  await expect(page.getByRole('searchbox')).toBeFocused();
});

test('the focus stays inside the open search however many times Tab is pressed', async ({ page }) => {
  await open(page);
  await page.keyboard.press('ControlOrMeta+k');
  await searchField(page).fill('etl');
  await expect(page.getByRole('dialog').getByRole('option').first()).toBeVisible();
  for (let i = 0; i < 12; i++) {
    await page.keyboard.press('Tab');
    expect(await page.evaluate(() => !!document.activeElement?.closest('[role="dialog"]'))).toBe(true);
  }
  for (let i = 0; i < 12; i++) {
    await page.keyboard.press('Shift+Tab');
    expect(await page.evaluate(() => !!document.activeElement?.closest('[role="dialog"]'))).toBe(true);
  }
});

test('the header has a search field that opens the search', async ({ page }) => {
  await open(page);
  await page.getByRole('textbox', { name: 'Search all tables' }).click();
  await expect(searchField(page)).toBeFocused();
});

for (const scheme of ['light', 'dark'] as const) {
  test(`no serious or critical axe violations with the search open in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page);
    await expect(page.locator('html')).toHaveAttribute('data-carbon-theme', scheme === 'dark' ? 'g100' : 'g10');
    await page.keyboard.press('ControlOrMeta+k');
    await searchField(page).fill('etl');
    await expect(page.getByRole('dialog').getByRole('option').first()).toBeVisible();
    const { violations } = await new AxeBuilder({ page }).analyze();
    const bad = violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
    expect(bad, JSON.stringify(bad.map((v) => [v.id, v.nodes.map((n) => n.target)]))).toEqual([]);
  });
}

test('the header search field has no role that its element does not allow', async ({ page }) => {
  await open(page);
  const { violations } = await new AxeBuilder({ page }).include('.vl-header-search').analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.html.slice(0, 120))}`)).toEqual([]);
});
