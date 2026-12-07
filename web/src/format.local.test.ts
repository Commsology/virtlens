import { describe, expect, it } from 'vitest';
import { formatLocalTime } from './format';

describe('a time in the reader\'s own time zone', () => {
  it('is the time of day in the zone it is asked for, with the zone named', () => {
    expect(formatLocalTime('2026-11-19T10:00:12Z', 'Asia/Tokyo')).toBe('2026-11-19 19:00:12 GMT+9');
    expect(formatLocalTime('2026-11-19T10:00:12Z', 'America/New_York')).toBe('2026-11-19 05:00:12 EST');
    expect(formatLocalTime('2026-11-19T10:00:12Z', 'UTC')).toBe('2026-11-19 10:00:12 UTC');
  });

  it('can be a different day from the UTC one', () => {
    expect(formatLocalTime('2026-11-19T23:30:00Z', 'Asia/Tokyo')).toBe('2026-11-20 08:30:00 GMT+9');
  });

  it('follows the browser\'s zone when none is given', () => {
    const before = process.env.TZ;
    try {
      process.env.TZ = 'Asia/Kolkata';
      expect(formatLocalTime('2026-11-19T10:00:00Z')).toBe('2026-11-19 15:30:00 GMT+5:30');
      process.env.TZ = 'Pacific/Auckland';
      expect(formatLocalTime('2026-11-19T10:00:00Z')).toBe('2026-11-19 23:00:00 GMT+13');
    } finally {
      if (before === undefined) delete process.env.TZ;
      else process.env.TZ = before;
    }
  });

  it('leaves a value that is not a time as it is', () => {
    expect(formatLocalTime('soon', 'UTC')).toBe('soon');
  });
});
