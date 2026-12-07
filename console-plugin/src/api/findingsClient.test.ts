import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE, ApiError, getHealth, getScope } from './client';
import { recordedHealth } from '../testHealth';

const fetchJSON = jest.mocked(consoleFetchJSON);

beforeEach(() => fetchJSON.mockReset());

describe('the findings calls of the plugin API client', () => {
  it('reads the health answer with one GET and no query, through the console proxy', async () => {
    fetchJSON.mockResolvedValue(recordedHealth);
    await expect(getHealth()).resolves.toBe(recordedHealth);
    expect(fetchJSON.mock.calls).toEqual([[`${API_BASE}/api/v1/health`]]);
  });

  it('reads the scope of the caller from the status answer with one GET', async () => {
    fetchJSON.mockResolvedValue({ scope: { fullRead: false, namespaces: ['a'] }, state: 'idle' });
    await expect(getScope()).resolves.toEqual({ fullRead: false, namespaces: ['a'] });
    expect(fetchJSON.mock.calls).toEqual([[`${API_BASE}/api/v1/status`]]);
  });

  it('says whether a refusal carries a sentence the back end wrote, as against one the proxy or a network made', async () => {
    fetchJSON.mockRejectedValue({ response: { status: 503 }, json: { error: 'The inventory is not loaded yet.' } });
    await expect(getHealth()).rejects.toMatchObject({ status: 503, fromBackEnd: true, message: 'The inventory is not loaded yet.' });
    fetchJSON.mockRejectedValue({ response: { status: 502 } });
    await expect(getHealth()).rejects.toMatchObject({ status: 502, fromBackEnd: false });
    fetchJSON.mockRejectedValue(new TypeError('Failed to fetch'));
    const e = await getHealth().catch((x: unknown) => x);
    expect(e).toBeInstanceOf(ApiError);
    expect(e).toMatchObject({ status: 0, fromBackEnd: false });
  });
});
