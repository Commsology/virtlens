import { render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { pageTheme } from './theme';
import { useThemeChoice } from './useTheme';

afterEach(() => {
  vi.unstubAllGlobals();
  document.documentElement.removeAttribute('data-carbon-theme');
  document.documentElement.classList.remove('cds--g100');
});

/** What a child sees of the page theme on its first render, with the system preferring dark or not. */
function seenByChild(systemDark: boolean): string {
  vi.stubGlobal('matchMedia', () => ({ matches: systemDark, addEventListener() {}, removeEventListener() {} }));
  let seen = '';
  const Child = () => {
    seen = pageTheme();
    return null;
  };
  const App = () => {
    useThemeChoice();
    return <Child />;
  };
  render(<App />);
  return seen;
}

describe('the page theme', () => {
  it('is on the page before any child renders, so a chart never reads the previous theme', () => {
    expect(seenByChild(true)).toBe('g100');
  });

  it('follows a system that prefers light', () => {
    expect(seenByChild(false)).toBe('g10');
  });
});
