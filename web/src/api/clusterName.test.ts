import { describe, expect, it } from 'vitest';
import { clusterShown, NAME_LOADING, NAME_NOT_KNOWN } from './clusterName';

const settled = true;

describe('how the one cluster of a single-cluster server is shown', () => {
  it('shows the name the session gives, with no address when the session gives none', () => {
    expect(clusterShown({ name: 'example-cluster' }, null, settled)).toEqual({ name: 'example-cluster' });
  });

  it('shows that the name is not known, with the address beside it, when neither the session nor the status gives a name', () => {
    expect(clusterShown({ name: '', address: '172.26.0.1:443' }, null, settled)).toEqual({ name: NAME_NOT_KNOWN, address: '172.26.0.1:443' });
    expect(clusterShown({ name: '', address: '172.26.0.1:443' }, { cluster: undefined }, settled)).toEqual({ name: NAME_NOT_KNOWN, address: '172.26.0.1:443' });
  });

  it('takes the name the status gives once the cluster has been read, and keeps the address as secondary text', () => {
    expect(clusterShown({ name: '', address: '172.26.0.1:443' }, { cluster: { name: 'lab-x7k2p' } }, settled)).toEqual({ name: 'lab-x7k2p', address: '172.26.0.1:443' });
  });

  it('never makes the address the name', () => {
    expect(clusterShown({ name: '' }, null, settled).name).toBe(NAME_NOT_KNOWN);
  });

  it('says the name is loading, never that it is not known, until the status has answered', () => {
    expect(clusterShown({ name: '', address: '172.26.0.1:443' }, null, false)).toEqual({ name: NAME_LOADING, address: '172.26.0.1:443' });
  });

  it('says the name is loading while the status says nothing has been read yet', () => {
    expect(clusterShown({ name: '' }, { state: 'loading' }, settled).name).toBe(NAME_LOADING);
  });

  it('says the name is not known when the first read failed and nothing names the cluster', () => {
    expect(clusterShown({ name: '' }, { state: 'failed' }, settled).name).toBe(NAME_NOT_KNOWN);
  });

  it('takes the name the status gives even while a later read is running', () => {
    expect(clusterShown({ name: '' }, { state: 'refreshing', cluster: { name: 'lab-x7k2p' } }, settled).name).toBe('lab-x7k2p');
  });

  it('shows a name the session gives at once, before the status has answered', () => {
    expect(clusterShown({ name: 'example-cluster' }, null, false).name).toBe('example-cluster');
  });
});
