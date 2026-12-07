import { formatCell, NOT_KNOWN, webAddress } from './format';

describe('formatCell', () => {
  it('shows a value that is not known as a dash, never as zero', () => {
    for (const type of ['string', 'int', 'bytes', 'cores', 'ratio', 'time', 'duration', 'badge', 'link', 'url']) {
      expect(formatCell(null, type)).toBe(NOT_KNOWN);
      expect(formatCell(undefined, type)).toBe(NOT_KNOWN);
    }
    expect(NOT_KNOWN).toBe('–');
  });

  it('writes bytes in binary units', () => {
    expect(formatCell(4294967296, 'bytes')).toBe('4 GiB');
    expect(formatCell(1610612736, 'bytes')).toBe('1.5 GiB');
    expect(formatCell(0, 'bytes')).toBe('0 B');
  });

  it('writes cores and ratios as decimals of whole numbers of thousandths and hundredths', () => {
    expect(formatCell(95500, 'cores')).toBe('95.5');
    expect(formatCell(2000, 'cores')).toBe('2');
    expect(formatCell(320, 'ratio')).toBe('3.2');
  });

  it('writes a time in UTC to the minute and a duration in two units', () => {
    expect(formatCell('2026-11-19T09:00:12Z', 'time')).toBe('2026-11-19 09:00 UTC');
    expect(formatCell(2 * 86400 + 7 * 3600, 'duration')).toBe('2d 7h');
    expect(formatCell(40, 'duration')).toBe('40s');
  });

  it('writes whole numbers with thousands separators and text as it is', () => {
    expect(formatCell(12345, 'int')).toBe('12,345');
    expect(formatCell('<b>x</b>', 'string')).toBe('<b>x</b>');
  });

  it('shows a url cell only when it is an http or https address', () => {
    expect(formatCell('https://example.com/a', 'url')).toBe('https://example.com/a');
    expect(formatCell('javascript:alert(1)', 'url')).toBe(NOT_KNOWN);
    expect(webAddress('ftp://example.com')).toBeNull();
    expect(webAddress(7)).toBeNull();
  });
});
