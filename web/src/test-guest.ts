import { vi } from 'vitest';
import type { components } from './api/schema';

export type VMGuest = components['schemas']['VMGuest'];

const GiB = 2 ** 30;

/** What GET /api/v1/vms/{ns}/{name}/guest answers for a running VM whose agent answered. */
export function readyGuest(over: Partial<VMGuest> = {}): VMGuest {
  return {
    state: 'ok',
    info: {
      state: 'ok',
      agentVersion: '9.0.0',
      hostname: 'web-01.example.test',
      timezone: 'UTC, 0',
      os: { prettyName: 'Red Hat Enterprise Linux 9.6', kernelRelease: '5.14.0-570.el9.x86_64', machine: 'x86_64' },
    },
    users: { state: 'ok', items: [{ name: 'admin', domain: '', loginTime: '2026-11-19T08:30:00Z' }] },
    fileSystems: {
      state: 'ok',
      source: 'guest agent',
      items: [
        { mountPoint: '/', fsType: 'xfs', diskName: 'vda4', capacityBytes: 40 * GiB, usedBytes: 10 * GiB, freeBytes: 30 * GiB, freePercent: 75, sizeNote: null },
        { mountPoint: '/media', fsType: 'iso9660', diskName: 'sr0', capacityBytes: null, usedBytes: null, freeBytes: null, freePercent: null, sizeNote: NO_SIZE },
      ],
    },
    ...over,
  };
}

export const NO_SIZE = 'No size from the guest agent: it reports 0 when it cannot read one, which is not a size of 0.';

export const notRunningGuest = (): VMGuest => ({
  state: 'not_running',
  reason: 'VM not running: the guest agent reports only while the VM runs.',
  info: { state: 'not_read', reason: 'VM not running: the guest agent reports only while the VM runs.', os: {} },
  users: { state: 'not_read', reason: 'VM not running: the guest agent reports only while the VM runs.', items: [] },
  fileSystems: { state: 'not_read', reason: 'VM not running: the guest agent reports only while the VM runs.', source: null, items: [] },
});

/** Wrap the fetch stub already installed (fakeServer, pageServer) with the guest route. */
export function guestServer(answer: (ns: string, name: string) => VMGuest | { status: number; error: string }): { calls: URL[] } {
  const previous = globalThis.fetch;
  const calls: URL[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      const m = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)\/guest$/.exec(url.pathname);
      if (!m) return previous(input, init);
      calls.push(url);
      const body = answer(m[1], m[2]);
      return 'status' in body ? json({ error: body.error }, body.status) : json(body);
    }),
  );
  return { calls };
}
