import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { apiFetch, chooseCluster, getCluster, setCluster, withCluster } from './cluster';

const sent: string[] = [];

beforeEach(() => {
  sent.length = 0;
  setCluster('');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      sent.push(typeof input === 'string' ? input : input.url);
      return new Response('{}');
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('withCluster', () => {
  it('adds the cluster to an API address and leaves everything else as it is', () => {
    expect(withCluster('/api/v1/tables/vms?page=2', 'east')).toBe('/api/v1/tables/vms?page=2&cluster=east');
    expect(withCluster('/api/v1/status', 'east')).toBe('/api/v1/status?cluster=east');
    expect(withCluster('/api/v1/session', 'east')).toBe('/api/v1/session');
    expect(withCluster('/api/v1/login', 'east')).toBe('/api/v1/login');
    expect(withCluster('/api/v1/login/contexts', 'east')).toBe('/api/v1/login/contexts');
    expect(withCluster('/third-party-notices.txt', 'east')).toBe('/third-party-notices.txt');
    expect(withCluster('/api/v1/logout?cluster=all', 'east')).toBe('/api/v1/logout?cluster=all');
  });

  it('leaves the side-by-side routes alone: they cover every cluster and refuse one being named', () => {
    expect(withCluster('/api/v1/clusters/health', 'all')).toBe('/api/v1/clusters/health');
    expect(withCluster('/api/v1/clusters/reports/backups', 'east')).toBe('/api/v1/clusters/reports/backups');
  });
});

describe('apiFetch', () => {
  it('sends the request as it is when the server has one cluster', async () => {
    await apiFetch('/api/v1/tables/vms');
    expect(sent).toEqual(['/api/v1/tables/vms']);
  });

  it('names the selected cluster on every API request, whether it is given a string or a Request', async () => {
    setCluster('east');
    await apiFetch('/api/v1/tables/vms?page=2');
    await apiFetch(new Request('http://localhost/api/v1/health'));
    expect(sent[0]).toBe('/api/v1/tables/vms?page=2&cluster=east');
    expect(new URL(sent[1]).searchParams.get('cluster')).toBe('east');
  });

  it('keeps the method, headers and body of a request it changes', async () => {
    setCluster('west');
    const seen: Request[] = [];
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request) => {
        seen.push(input);
        return new Response('{}');
      }),
    );
    await apiFetch(new Request('http://localhost/api/v1/refresh', { method: 'POST', headers: { 'X-CSRF-Token': 'abc' }, body: 'x=1' }));
    expect(seen[0].method).toBe('POST');
    expect(seen[0].headers.get('X-CSRF-Token')).toBe('abc');
    expect(await seen[0].text()).toBe('x=1');
    expect(new URL(seen[0].url).searchParams.get('cluster')).toBe('west');
  });
});

describe('the selected cluster', () => {
  it('is remembered for this tab, and a name that is not offered is not chosen', () => {
    const offered = ['east', 'west'];
    window.sessionStorage.setItem('virtlens.cluster', 'west');
    expect(chooseCluster(offered, [], '')).toBe('west');
    window.sessionStorage.setItem('virtlens.cluster', 'gone');
    expect(chooseCluster(offered, ['east'], '')).toBe('east');
    window.sessionStorage.clear();
    expect(chooseCluster(offered, [], '')).toBe('east');
  });

  it('follows a cluster named in the address, which wins over the one remembered', () => {
    window.sessionStorage.setItem('virtlens.cluster', 'west');
    expect(chooseCluster(['east', 'west'], [], '?cluster=east')).toBe('east');
    expect(chooseCluster(['east', 'west'], [], '?cluster=all')).toBe('all');
    expect(chooseCluster(['east', 'west'], [], '?cluster=https://evil.example')).toBe('west');
  });

  it('is empty when the server has one cluster', () => {
    expect(chooseCluster(undefined, [], '?cluster=east')).toBe('');
    expect(getCluster()).toBe('');
  });
});
