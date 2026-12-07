import { formatLocalTime } from './format';

// The standalone interface writes the same form; these examples are its own.
describe('formatLocalTime', () => {
  it('writes a time in the given zone with the zone named', () => {
    expect(formatLocalTime('2026-11-19T10:00:12Z', 'Asia/Tokyo')).toBe('2026-11-19 19:00:12 GMT+9');
    expect(formatLocalTime('2026-11-19T10:00:12Z', 'UTC')).toBe('2026-11-19 10:00:12 UTC');
  });

  it("writes it in the browser's own zone when none is given", () => {
    // The suite runs in Tokyo (jest.global.ts).
    expect(formatLocalTime('2026-11-19T10:00:12Z')).toBe('2026-11-19 19:00:12 GMT+9');
  });

  it('keeps what it cannot read as it is', () => {
    expect(formatLocalTime('yesterday')).toBe('yesterday');
  });
});
