import { formatDial, formatPercent } from './format';

// The standalone interface's dial writes the same figures; these examples are its own.
describe('formatDial', () => {
  it('writes bytes in binary units, with a rate for bytes a second', () => {
    expect(formatDial('bytes', 2147483648)).toBe('2 GiB');
    expect(formatDial('bytes/s', 1536)).toBe('1.5 KiB/s');
  });

  it('writes a percentage to two decimals at most', () => {
    expect(formatDial('percent', 99.85)).toBe('99.85 %');
    expect(formatDial('percent', 0.4)).toBe('0.4 %');
    expect(formatDial('percent', 100)).toBe('100 %');
  });

  it('writes cores to a millicore and any other unit after the figure', () => {
    expect(formatDial('cores', 1.5)).toBe('1.5');
    expect(formatDial('cores', 0.0004)).toBe('0');
    expect(formatDial('ops/s', 12.5)).toBe('12.5 ops/s');
    expect(formatDial('ms', 0.123)).toBe('0.12 ms');
  });
});

describe('formatPercent', () => {
  it('writes one decimal at most', () => {
    expect(formatPercent(47)).toBe('47 %');
    expect(formatPercent(43.46)).toBe('43.5 %');
  });
});
