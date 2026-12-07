export type ThemeChoice = 'system' | 'light' | 'dark';
export type CarbonTheme = 'g10' | 'g100';

const KEY = 'virtlens.theme';
const CHOICES: readonly string[] = ['system', 'light', 'dark'];

export function resolveTheme(choice: ThemeChoice, osPrefersDark: boolean): CarbonTheme {
  if (choice === 'system') return osPrefersDark ? 'g100' : 'g10';
  return choice === 'dark' ? 'g100' : 'g10';
}

export function loadChoice(): ThemeChoice {
  try {
    const stored = localStorage.getItem(KEY);
    if (stored && CHOICES.includes(stored)) return stored as ThemeChoice;
  } catch {
    // Storage can be blocked; the choice then lasts for this page only.
  }
  return 'system';
}

export function saveChoice(choice: ThemeChoice): void {
  try {
    localStorage.setItem(KEY, choice);
  } catch {
    // See loadChoice.
  }
}

/**
 * Show a theme on the page. The stylesheet defines the tokens on Carbon's zone classes, not on the attribute: the
 * dark ones on cds--g100 and the light ones on cds--white (without it the root has no token at all and anything
 * that reads one gets nothing). The charts read token values while they render, so this runs before the render
 * that follows a change.
 */
export function applyTheme(theme: CarbonTheme): void {
  const root = document.documentElement;
  root.setAttribute('data-carbon-theme', theme);
  root.classList.toggle('cds--g100', theme === 'g100');
  root.classList.toggle('cds--white', theme !== 'g100');
}

/** The theme the page shows now, read from the page itself, so a chart cannot draw in another one. */
export function pageTheme(): CarbonTheme {
  return document.documentElement.classList.contains('cds--g100') ? 'g100' : 'g10';
}

/** The name Carbon Charts gives the theme the page shows: the light page uses Carbon's white tokens. */
export function chartTheme(): 'white' | 'g100' {
  return pageTheme() === 'g100' ? 'g100' : 'white';
}
