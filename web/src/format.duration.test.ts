import { describe, expect, it } from 'vitest';
import { formatCell, formatDuration } from './format';

describe('a duration under a minute', () => {
  it('is shown in seconds, not as 0m: a live migration takes 40 seconds', () => {
    expect(formatDuration(40)).toBe('40s');
    expect(formatDuration(59)).toBe('59s');
    expect(formatCell(40, 'duration')).toBe('40s');
  });

  it('keeps the two largest units from a minute up', () => {
    expect(formatDuration(60)).toBe('1m');
    expect(formatDuration(180)).toBe('3m');
    expect(formatDuration(3660)).toBe('1h 1m');
    expect(formatDuration(2 * 86400 + 7 * 3600)).toBe('2d 7h');
  });

  it('keeps showing nothing elapsed as 0m and an unknown duration as a dash', () => {
    expect(formatDuration(0)).toBe('0m');
    expect(formatCell(null, 'duration')).toBe('–');
  });
});
