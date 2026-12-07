import { consoleFetch, consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE, ApiError, getHealth, getReport, listReports } from './client';
import { downloadFile } from './download';
import { NO_RATES } from '../rates';

const fetchJSON = jest.mocked(consoleFetchJSON);
const fetchRaw = jest.mocked(consoleFetch);

beforeEach(() => {
  fetchJSON.mockReset();
  fetchRaw.mockReset();
});

describe('reading the list of reports, one report and the findings', () => {
  it('lists the reports with one GET and returns the list as the API gave it', async () => {
    fetchJSON.mockResolvedValue({ reports: [{ id: 'r', title: 'R' }] });
    await expect(listReports()).resolves.toEqual([{ id: 'r', title: 'R' }]);
    expect(fetchJSON.mock.calls).toEqual([[`${API_BASE}/api/v1/reports`]]);
  });

  it('asks for a report by its escaped id, with no options when there are no rates', async () => {
    fetchJSON.mockResolvedValue({ id: 'a/b' });
    await getReport('a/b', NO_RATES);
    expect(fetchJSON.mock.calls[0]).toEqual([`${API_BASE}/api/v1/reports/a%2Fb`]);
  });

  it('sends rates in a header, escaped as one JSON object of the values given, and never in the address', async () => {
    fetchJSON.mockResolvedValue({ id: 'x' });
    await getReport('x', { currency: '£', vcpu: '10', memory: '', storage: '0.5' });
    const [url, method, options] = fetchJSON.mock.calls[0] as [string, string, { headers: Record<string, string> }];
    expect(url).toBe(`${API_BASE}/api/v1/reports/x`);
    expect(method).toBe('GET');
    expect(JSON.parse(decodeURIComponent(options.headers['X-VirtLens-Rates']))).toEqual({ currency: '£', vcpu: '10', storage: '0.5' });
    expect(url).not.toMatch(/vcpu|currency|storage/);
  });

  it('asks for findings with each filter repeated, and none when none is set', async () => {
    fetchJSON.mockResolvedValue({});
    await getHealth({ severity: '', kind: '', ns: '' });
    await getHealth({ severity: 'error', kind: 'vm', ns: 'prod' });
    expect(fetchJSON.mock.calls[0]).toEqual([`${API_BASE}/api/v1/health`]);
    const query = new URLSearchParams(String(fetchJSON.mock.calls[1][0]).split('?')[1]);
    expect(query.getAll('severity')).toEqual(['error']);
    expect(query.getAll('kind')).toEqual(['vm']);
    expect(query.getAll('ns')).toEqual(['prod']);
  });

  it('turns a refusal into the back end sentence', async () => {
    fetchJSON.mockRejectedValue({ response: { status: 400 }, json: { error: 'The vcpu rate is not a number.' } });
    await expect(getReport('x', NO_RATES)).rejects.toThrow(new ApiError('The vcpu rate is not a number.', 400));
  });
});

function file(body: string, headers: Record<string, string>, ok = true, status = 200) {
  return { ok, status, headers: { get: (k: string) => headers[k.toLowerCase()] ?? null }, blob: () => Promise.resolve(new Blob([body])), json: () => Promise.resolve(JSON.parse(body)) } as unknown as Response;
}

describe('downloading a file through the console proxy', () => {
  let clicked: { href: string; download: string }[];
  const created: Blob[] = [];
  const revoked: string[] = [];

  beforeEach(() => {
    clicked = [];
    created.length = 0;
    revoked.length = 0;
    Object.assign(URL, {
      createObjectURL: (b: Blob) => (created.push(b), `blob:test/${created.length}`),
      revokeObjectURL: (u: string) => revoked.push(u),
    });
    jest.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ href: this.href, download: this.download });
    });
  });
  afterEach(() => jest.restoreAllMocks());

  it('fetches the path through the console, then saves the answer as a file with the name the back end gave', async () => {
    fetchRaw.mockResolvedValue(file('a,b', { 'content-type': 'text/csv; charset=utf-8', 'content-disposition': 'attachment; filename="virtlens-lab-20261121-0400.csv"' }));
    await downloadFile('/api/v1/tables/x.csv?q=a', 'fallback.csv');
    expect(String(fetchRaw.mock.calls[0][0])).toBe(`${API_BASE}/api/v1/tables/x.csv?q=a`);
    expect(clicked).toEqual([{ href: 'blob:test/1', download: 'virtlens-lab-20261121-0400.csv' }]);
    expect(document.querySelector('a[download]')).toBeNull();
  });

  it('lets go of the object URL a second after the save starts, not at once (a browser may not have begun to read it)', async () => {
    jest.useFakeTimers();
    try {
      fetchRaw.mockResolvedValue(file('a', { 'content-type': 'text/csv' }));
      await downloadFile('/api/v1/tables/x.csv', 'f.csv');
      expect(revoked).toEqual([]);
      jest.advanceTimersByTime(900);
      expect(revoked).toEqual([]);
      jest.advanceTimersByTime(200);
      expect(revoked).toEqual(['blob:test/1']);
    } finally {
      jest.useRealTimers();
    }
  });

  const hostile = [
    'attachment; filename="../x"',
    'attachment; filename=".."',
    'attachment; filename=".hidden.csv"',
    'attachment; filename="a/b.csv"',
    'attachment; filename="a\\b.csv"',
    'attachment; filename="a"b.csv"',
    'attachment; filename="a\nb.csv"',
    'attachment; filename="a\r\nSet-Cookie: x=1"',
    'attachment; filename=""',
    'attachment; filename=',
    `attachment; filename="${'a'.repeat(101)}.csv"`,
    'attachment; filename="résumé.csv"',
    'attachment; filename="名前.csv"',
    "attachment; filename*=UTF-8''..%2F..%2Fx.csv",
    'attachment; filename="a.csv" extra',
    'attachment; filename="a b.csv"',
    'attachment; filename="<script>.csv"',
  ];

  it.each(hostile)('saves under the fallback name, not a name taken from %j', async (header) => {
    fetchRaw.mockResolvedValue(file('x', { 'content-type': 'text/csv', 'content-disposition': header }));
    await downloadFile('/api/v1/tables/x.csv', 'fallback.csv');
    expect(clicked.map((c) => c.download)).toEqual(['fallback.csv']);
  });

  it.each(['virtlens-lab-20261121-0400.xlsx', 'a.csv', 'A_b-1.2.csv', `${'a'.repeat(96)}.csv`])('keeps the plain name %s the back end gave', async (name) => {
    fetchRaw.mockResolvedValue(file('x', { 'content-type': 'text/csv', 'content-disposition': `attachment; filename="${name}"` }));
    await downloadFile('/api/v1/tables/x.csv', 'fallback.csv');
    expect(clicked.map((c) => c.download)).toEqual([name]);
  });

  it.each(['/api/v1/search?q=ab', '/api/v1/export/x', '/api/v1/tables/x', '/api/v1/tables/a%2Fb.csv', '/api/v1/tables/../export.xlsx', '/api/v1/tables/.csv', '/api/v1/export.xlsx/x', 'https://evil.example/api/v1/export.xlsx', '/api/v1/tables/x.csv#a', '/api/v1/refresh'])(
    'refuses to fetch %s: only a table as CSV, the workbook, a report export and a diagnostics bundle are downloaded',
    async (path) => {
      await expect(downloadFile(path, 'f')).rejects.toThrow(/not a file this page downloads/i);
      expect(fetchRaw).not.toHaveBeenCalled();
    },
  );

  it.each([
    [413, 'This workbook is larger than 64 MiB. Use the standalone VirtLens page or the scheduled export for a cluster this size.'],
    [429, 'Other exports are being built. Try again in a few seconds.'],
  ])('shows the back end sentence of a %d answer', async (status, sentence) => {
    fetchRaw.mockResolvedValue(file(JSON.stringify({ error: sentence }), { 'content-type': 'application/json' }, false, status));
    await expect(downloadFile('/api/v1/export.xlsx', 'f.xlsx')).rejects.toThrow(sentence);
    fetchRaw.mockRejectedValue({ response: { status }, json: { error: sentence } });
    await expect(downloadFile('/api/v1/export.xlsx', 'f.xlsx')).rejects.toThrow(sentence);
  });

  it('does not trust a file name with a path or odd characters in it', async () => {
    for (const bad of ['attachment; filename="../../etc/passwd"', 'attachment; filename="a b<c>.csv"', 'attachment']) {
      clicked.length = 0;
      fetchRaw.mockResolvedValue(file('x', { 'content-type': 'text/csv', 'content-disposition': bad }));
      await downloadFile('/api/v1/tables/x.csv', 'fallback.csv');
      expect(clicked[0].download).toBe('fallback.csv');
    }
  });

  it('shows the back end sentence when an answer that should be a file is a JSON error', async () => {
    fetchRaw.mockResolvedValue(file('{"error":"Your session has ended. Sign in again."}', { 'content-type': 'application/json' }));
    await expect(downloadFile('/api/v1/export.xlsx', 'f.xlsx')).rejects.toThrow('Your session has ended. Sign in again.');
    expect(clicked).toEqual([]);
    expect(created).toEqual([]);
  });

  it('shows the sentence of a refusal the console throws, and a plain one for a timeout, saving nothing', async () => {
    fetchRaw.mockRejectedValue({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    await expect(downloadFile('/api/v1/export.xlsx', 'f.xlsx')).rejects.toThrow('VirtLens could not read the cluster.');
    fetchRaw.mockRejectedValue(Object.assign(new Error('timed out'), { response: { status: 504 } }));
    const err = (await downloadFile('/api/v1/export.xlsx', 'f.xlsx').catch((e: unknown) => e)) as ApiError;
    expect(err.message).toMatch(/not ready in time|too long/i);
    expect(err.message).toMatch(/standalone/i);
    expect(clicked).toEqual([]);
  });

  it('allows the console proxy more time than its default for a big file', async () => {
    fetchRaw.mockResolvedValue(file('x', { 'content-type': 'text/csv' }));
    await downloadFile('/api/v1/tables/x.csv', 'f.csv');
    expect(fetchRaw.mock.calls[0][2]).toBeGreaterThanOrEqual(120_000);
  });
});
