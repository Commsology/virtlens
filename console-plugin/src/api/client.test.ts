import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import pkg from '../../package.json';
import { API_BASE, ApiError, getRows, listTables, PLUGIN_NAME, SIGN_IN_ENDED } from './client';
import { parseTableState } from '../tableState';

const fetchJSON = jest.mocked(consoleFetchJSON);

beforeEach(() => fetchJSON.mockReset());

describe('the plugin API client', () => {
  it('calls the back end through the console proxy under the plugin name, and nowhere else', () => {
    expect(PLUGIN_NAME).toBe(pkg.consolePlugin.name);
    expect(API_BASE).toBe(`/api/proxy/plugin/${pkg.consolePlugin.name}/backend`);
  });

  it('lists the tables with one GET', async () => {
    fetchJSON.mockResolvedValue({ tables: [{ id: 't', title: 'T', columns: [] }] });
    await expect(listTables()).resolves.toEqual([{ id: 't', title: 'T', columns: [] }]);
    expect(fetchJSON).toHaveBeenCalledTimes(1);
    expect(fetchJSON.mock.calls[0]).toEqual([`${API_BASE}/api/v1/tables`]);
  });

  it('asks for a page with the search, the filters, the sort and the page size, and escapes the table id', async () => {
    fetchJSON.mockResolvedValue({ table: 'x', rows: [] });
    const state = parseTableState('q=web&filter=status:in:Running,Stopped&filter=vcpus:gte:2&sort=memory:desc&page=3&pageSize=50&columns=name');
    await getRows('a/b', state);
    const url = String(fetchJSON.mock.calls[0][0]);
    expect(url.startsWith(`${API_BASE}/api/v1/tables/a%2Fb?`)).toBe(true);
    const query = new URLSearchParams(url.split('?')[1]);
    expect(query.get('q')).toBe('web');
    expect(query.getAll('filter')).toEqual(['status:in:Running,Stopped', 'vcpus:gte:2']);
    expect(query.get('sort')).toBe('memory:desc');
    expect(query.get('page')).toBe('3');
    expect(query.get('pageSize')).toBe('50');
    expect(query.has('columns')).toBe(false);
    expect(fetchJSON.mock.calls[0]).toHaveLength(1);
  });

  it('leaves out what the view has not set', async () => {
    fetchJSON.mockResolvedValue({ table: 'x', rows: [] });
    await getRows('t', parseTableState(''));
    expect(String(fetchJSON.mock.calls[0][0])).toBe(`${API_BASE}/api/v1/tables/t?pageSize=25`);
  });

  it('turns an error answer into the sentence the back end wrote', async () => {
    fetchJSON.mockRejectedValue({ response: { status: 400 }, json: { error: 'unknown column "x"' } });
    await expect(getRows('t', parseTableState(''))).rejects.toThrow(new ApiError('unknown column "x"', 400));
  });

  it('says what happened when the answer has no sentence, without showing anything else of it', async () => {
    fetchJSON.mockRejectedValue(Object.assign(new Error('Bad Gateway <script>'), { response: { status: 502 } }));
    const err = await listTables().catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(502);
    expect((err as ApiError).message).not.toContain('<script>');
    expect((err as ApiError).message.length).toBeGreaterThan(10);
  });

  it("says 'Your sign-in ended' when the console's proxy refuses with a 403 that is not the back end's sentence, or a 401 with none", async () => {
    for (const status of [401, 403]) {
      fetchJSON.mockRejectedValue(Object.assign(new Error('Forbidden <html>'), { response: { status } }));
      const err = await listTables().catch((e: unknown) => e);
      expect((err as ApiError).message).toBe(SIGN_IN_ENDED);
      expect((err as ApiError).status).toBe(401);
    }
  });

  it("keeps the back end's own 403, which refuses one request and does not end the session", async () => {
    fetchJSON.mockRejectedValue({ response: { status: 403 }, json: { error: 'You may not read this.' } });
    await expect(listTables()).rejects.toThrow(new ApiError('You may not read this.', 403, true));
  });
});
