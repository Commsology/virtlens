import { describe, expect, it } from 'vitest';
import { formatBytes, formatCell } from './format';

describe('formatBytes', () => {
  it('uses binary units and drops a pointless .0', () => {
    expect(formatBytes(0)).toBe('0 B');
    expect(formatBytes(1024)).toBe('1 KiB');
    expect(formatBytes(4 * 2 ** 30)).toBe('4 GiB');
    expect(formatBytes(1.5 * 2 ** 30)).toBe('1.5 GiB');
    expect(formatBytes(2 ** 40)).toBe('1 TiB');
    expect(formatBytes(512)).toBe('512 B');
  });
});

describe('formatCell', () => {
  it('shows not known as a dash and never as zero', () => {
    expect(formatCell(null, 'int')).toBe('–');
    expect(formatCell(null, 'bytes')).toBe('–');
    expect(formatCell(null, 'string')).toBe('–');
    expect(formatCell(0, 'int')).toBe('0');
  });
  it('formats by column type', () => {
    expect(formatCell(8 * 2 ** 30, 'bytes')).toBe('8 GiB');
    expect(formatCell(1234, 'int')).toBe('1,234');
    expect(formatCell('web-01', 'string')).toBe('web-01');
  });
  it('shows a time in UTC to the minute and a duration in its two largest units', () => {
    expect(formatCell('2026-11-19T09:00:30Z', 'time')).toBe('2026-11-19 09:00 UTC');
    expect(formatCell(90, 'duration')).toBe('1m');
    expect(formatCell(3700, 'duration')).toBe('1h 1m');
    expect(formatCell(200000, 'duration')).toBe('2d 7h');
    expect(formatCell(0, 'duration')).toBe('0m');
    expect(formatCell(null, 'time')).toBe('–');
    expect(formatCell(null, 'duration')).toBe('–');
  });
});
