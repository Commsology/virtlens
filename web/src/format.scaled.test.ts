import { describe, expect, it } from 'vitest';
import { formatCell } from './format';

describe('formatCell for cores and ratios', () => {
  it('shows whole millicores as cores with up to three decimals and no pointless zeros', () => {
    expect(formatCell(96000, 'cores')).toBe('96');
    expect(formatCell(95500, 'cores')).toBe('95.5');
    expect(formatCell(7500, 'cores')).toBe('7.5');
    expect(formatCell(250, 'cores')).toBe('0.25');
    expect(formatCell(1, 'cores')).toBe('0.001');
  });
  it('shows hundredths as a ratio with up to two decimals', () => {
    expect(formatCell(320, 'ratio')).toBe('3.2');
    expect(formatCell(47, 'ratio')).toBe('0.47');
    expect(formatCell(100, 'ratio')).toBe('1');
    expect(formatCell(1234567, 'ratio')).toBe('12,345.67');
  });
  it('still shows not known as a dash and a true zero as 0', () => {
    expect(formatCell(null, 'cores')).toBe('–');
    expect(formatCell(null, 'ratio')).toBe('–');
    expect(formatCell(0, 'ratio')).toBe('0');
    expect(formatCell(0, 'cores')).toBe('0');
  });
});
