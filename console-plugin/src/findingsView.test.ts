import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from './api/client';
import type { Finding, Health } from './api/types';
import { findingPath, loadFindingsView, urgentFindings } from './findingsView';
import { finding, health, noFindings, recordedHealth } from './testHealth';

const fetchJSON = jest.mocked(consoleFetchJSON);

type Reply = unknown | { fail: { status: number; sentence?: string } } | Error;

/** Serves the health and status answers the test gives; a failure is what the console's fetch throws. */
function serve(healthReply: Reply, statusReply: Reply = { scope: { fullRead: true, namespaces: [] } }) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const reply = url.endsWith('/api/v1/health') ? healthReply : url.endsWith('/api/v1/status') ? statusReply : new Error(`unexpected ${url}`);
    if (reply instanceof Error) return Promise.reject(reply);
    const fail = (reply as { fail?: { status: number; sentence?: string } } | null)?.fail;
    if (fail) return Promise.reject({ response: { status: fail.status }, ...(fail.sentence ? { json: { error: fail.sentence } } : {}) });
    return Promise.resolve(reply);
  });
}

describe('the five most urgent findings', () => {
  it('are the first five of the API order when it is already worst first', () => {
    const top = urgentFindings(recordedHealth);
    expect(top).toHaveLength(5);
    expect(top.map((f) => f.id)).toEqual(recordedHealth.findings.slice(0, 5).map((f) => f.id));
  });

  it('are ordered by severity first and by the API order within a severity, whatever order the answer came in', () => {
    const f = (id: string, severity: Finding['severity']) => finding({ id, severity });
    const answer = health({ findings: [f('w1', 'warning'), f('i1', 'info'), f('e1', 'error'), f('w2', 'warning'), f('e2', 'error'), f('i2', 'info')] });
    expect(urgentFindings(answer, 5).map((x) => x.id)).toEqual(['e1', 'e2', 'w1', 'w2', 'i1']);
  });

  it('are fewer than five when there are fewer findings, and none when there are none', () => {
    expect(urgentFindings(health({ findings: recordedHealth.findings.slice(0, 2) }))).toHaveLength(2);
    expect(urgentFindings(noFindings())).toEqual([]);
  });

  it('leave the answer as it was', () => {
    const before = JSON.stringify(recordedHealth);
    urgentFindings(recordedHealth);
    expect(JSON.stringify(recordedHealth)).toBe(before);
  });
});

describe('where a finding links to', () => {
  it('is the table the API names, filtered as the API says, in the plugin page', () => {
    const f = finding({ link: { table: 'abc', filters: ['namespace:eq:data', 'name:eq:etl-03'] } });
    expect(findingPath(f)).toBe('/virtlens/abc?filter=namespace:eq:data&filter=name:eq:etl-03');
  });

  it('writes a table id and a filter value that need it safely', () => {
    const f = finding({ link: { table: 'a b/c', filters: ['name:eq:x&y=z'] } });
    expect(findingPath(f)).toBe('/virtlens/a%20b%2Fc?filter=name:eq:x%26y%3Dz');
  });

  it('is none when the API names no table, as for a finding about a set of objects', () => {
    expect(findingPath(finding({ link: null }))).toBeNull();
    expect(recordedHealth.findings[0].link).toBeNull();
  });

  it('is the table alone when there are no filters', () => {
    expect(findingPath(finding({ link: { table: 'abc', filters: [] } }))).toBe('/virtlens/abc');
  });
});

describe('what the card shows, from what the API answers', () => {
  it('is the counts, the notices count and the five most urgent for the recorded demo answer', async () => {
    serve(recordedHealth);
    const view = await loadFindingsView();
    expect(view).toEqual({
      kind: 'ready',
      counts: { error: 10, warning: 50, info: 49 },
      total: 109,
      notices: recordedHealth.notices.length,
      top: urgentFindings(recordedHealth),
    });
    expect(recordedHealth.notices.length).toBeGreaterThan(0);
    expect(fetchJSON.mock.calls.map((c) => c[0])).toEqual([`${API_BASE}/api/v1/health`]);
  });

  it.each([401, 403, 404])('is hidden when the API answers %i', async (status) => {
    serve({ fail: { status, sentence: 'no' } });
    await expect(loadFindingsView()).resolves.toEqual({ kind: 'hidden' });
  });

  it('is hidden when there are no findings and the caller has no namespace to read', async () => {
    serve(noFindings(['CT001 could not tell.']), { scope: { fullRead: false, namespaces: [] } });
    await expect(loadFindingsView()).resolves.toEqual({ kind: 'hidden' });
  });

  it('is not hidden for a limited user who has namespaces and no findings: it says so, with the notices', async () => {
    serve(noFindings(['one', 'two']), { scope: { fullRead: false, namespaces: ['a'] } });
    await expect(loadFindingsView()).resolves.toEqual({ kind: 'ready', counts: { error: 0, warning: 0, info: 0 }, total: 0, notices: 2, top: [] });
  });

  it('is not hidden for a user who reads everything and has no findings', async () => {
    serve(noFindings());
    expect(await loadFindingsView()).toMatchObject({ kind: 'ready', total: 0, notices: 0 });
  });

  it('does not hide the card because the status answer could not be read: the findings stay visible', async () => {
    serve(noFindings(), { fail: { status: 500 } });
    expect(await loadFindingsView()).toMatchObject({ kind: 'ready', total: 0 });
  });

  it('does not ask for the status when there are findings', async () => {
    serve(recordedHealth);
    await loadFindingsView();
    expect(fetchJSON).toHaveBeenCalledTimes(1);
  });

  it('is not hidden because of notices alone: a check that could not run is not a lack of rights', async () => {
    serve(health({ notices: ['a', 'b', 'c'] }));
    expect(await loadFindingsView()).toMatchObject({ kind: 'ready', notices: 3 });
  });

  it.each([
    [503, 'The inventory is not loaded yet.'],
    [502, 'The cluster could not be read.'],
  ])('is not known, with the back end own sentence, when the answer is %i', async (status, sentence) => {
    serve({ fail: { status, sentence } });
    await expect(loadFindingsView()).resolves.toEqual({ kind: 'notKnown', reason: sentence });
  });

  it.each([
    ['a failed network call', new TypeError('Failed to fetch')],
    ['a gateway error with no sentence of the back end', { fail: { status: 502 } }],
    ['a gateway timeout', { fail: { status: 504 } }],
    ['an error of the back end with no sentence', { fail: { status: 500 } }],
  ] as [string, Reply][])('says VirtLens is not reachable after %s', async (_name, reply) => {
    serve(reply);
    await expect(loadFindingsView()).resolves.toEqual({ kind: 'unreachable' });
  });

  it.each([
    ['no counts', { findings: [], notices: [] }],
    ['counts that are not numbers', { ...noFindings(), counts: { error: '0', warning: 0, info: 0 } }],
    ['findings that are not a list', { ...noFindings(), findings: null }],
    ['notices that are not a list', { ...noFindings(), notices: undefined }],
    ['not an object', 'ok'],
    ['null', null],
  ] as [string, unknown][])('is not known, never zero, when the answer has %s', async (_name, reply) => {
    serve(reply);
    expect(await loadFindingsView()).toMatchObject({ kind: 'notKnown' });
  });

  it('never holds a count that was not in the answer', async () => {
    const answer: Health = health({ counts: { error: 3, warning: 0, info: 7 } });
    serve(answer);
    expect(await loadFindingsView()).toMatchObject({ counts: { error: 3, warning: 0, info: 7 } });
  });
});
