import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { SECTIONS } from './nav';
import { helpPageId, type HelpPageState } from './help';

// The page ids of the Help links are the ids of slugs.json's webPages, which the back end publishes. Every page the
// interface can show must name one, and every one that slugs.json has must be shown somewhere, so the two cannot drift.
const slugs = JSON.parse(readFileSync('../docs/manual/reference/slugs.json', 'utf8')) as { webPages: Record<string, unknown> };

const base: HelpPageState = { signedOut: false, vm: false, allClusters: false, hasSession: true, item: { id: 'dashboard' } };
const items = SECTIONS.flatMap((s) => s.items);

describe('the page a Help link is for', () => {
  it('is, for each page of the side navigation, a page slugs.json knows', () => {
    for (const item of items) expect(slugs.webPages, item.id).toHaveProperty(helpPageId({ ...base, item }));
  });

  it('is each page of slugs.json for some state of the interface, and no other', () => {
    const shown = new Set<string>(items.map((item) => helpPageId({ ...base, item })));
    shown.add(helpPageId({ ...base, signedOut: true }));
    shown.add(helpPageId({ ...base, vm: true }));
    shown.add(helpPageId({ ...base, object: true }));
    shown.add(helpPageId({ ...base, allClusters: true, item: { id: 'dashboard' } }));
    expect([...shown].sort()).toEqual(Object.keys(slugs.webPages).sort());
  });

  it('is the sign-in page whenever the sign-in is what shows, whatever the address says', () => {
    expect(helpPageId({ ...base, signedOut: true, item: { id: 'vms', table: true } })).toBe('sign-in');
    expect(helpPageId({ ...base, hasSession: false, allClusters: true })).toBe('sign-in');
  });

  it('is the page of one VM when a VM is open, and the overview when all clusters show something that is not a table, health or report', () => {
    expect(helpPageId({ ...base, vm: true, item: { id: 'vms', table: true } })).toBe('vm-page');
    expect(helpPageId({ ...base, allClusters: true, item: { id: 'fleet' } })).toBe('cluster-overview');
    expect(helpPageId({ ...base, allClusters: true, vm: true, item: { id: 'vms', table: true } })).toBe('cluster-overview');
    expect(helpPageId({ ...base, object: true, item: { id: 'nodes', table: true } })).toBe('object-page');
    expect(helpPageId({ ...base, allClusters: true, object: true, item: { id: 'nodes', table: true } })).toBe('cluster-overview');
    expect(helpPageId({ ...base, allClusters: true, item: { id: 'vms', table: true } })).toBe('vms');
    expect(helpPageId({ ...base, allClusters: true, item: { id: 'health', health: true } })).toBe('health');
    expect(helpPageId({ ...base, allClusters: true, item: { id: 'rightsize', report: true } })).toBe('rightsize');
  });
});
