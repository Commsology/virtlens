import { describe, expect, it } from 'vitest';
import { shortLabels, wholeNumberTicks } from './chartLabels';

describe('shortLabels', () => {
  it('cuts the part every name shares, so three nodes can be told apart', () => {
    const full = ['kube-dakmjdqf0abc-ibm-worker-001', 'kube-dakmjdqf0abc-ibm-worker-002', 'kube-dakmjdqf0abc-ibm-worker-003'];
    const short = shortLabels(full);
    expect(short.get(full[0]!)).toBe('worker-001');
    expect(short.get(full[2]!)).toBe('worker-003');
  });

  it('cuts a shared ending as well, at a separator only', () => {
    const full = ['alpha-node.example.test', 'beta-node.example.test'];
    const short = shortLabels(full);
    expect(short.get('alpha-node.example.test')).toBe('alpha');
    expect(short.get('beta-node.example.test')).toBe('beta');
  });

  it('never cuts inside a word', () => {
    expect(shortLabels(['ibm-worker-10', 'ibm-worker-11']).get('ibm-worker-10')).toBe('worker-10');
    expect(shortLabels(['abcd', 'abce']).get('abcd')).toBe('abcd');
  });

  it('leaves names alone when they share nothing, when there is one, and when a cut would leave nothing', () => {
    expect(shortLabels(['Running', 'Stopped']).get('Running')).toBe('Running');
    expect(shortLabels(['only-one-node']).get('only-one-node')).toBe('only-one-node');
    expect(shortLabels(['node-1', 'node-1-b']).get('node-1')).toBe('node-1');
  });
});

describe('wholeNumberTicks', () => {
  it('gives only whole numbers, from 0 to at most the largest value, for any maximum', () => {
    for (const max of [0, 1, 2, 3, 4, 6, 9, 11, 25, 99, 100, 101, 1234]) {
      const ticks = wholeNumberTicks(max);
      expect(ticks[0]).toBe(0);
      expect(ticks.every(Number.isInteger), `max ${max}: ${ticks}`).toBe(true);
      expect(ticks.length, `max ${max}`).toBeLessThanOrEqual(7);
      expect(ticks[ticks.length - 1]!).toBeLessThanOrEqual(Math.max(1, max));
    }
  });
});
