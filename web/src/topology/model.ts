import type { Topology } from '../api/client';
import { DEFAULT_PAGE_SIZE, serializeTableState } from '../tableUrl';

export type TopologyNode = Topology['nodes'][number];
export type TopologyLink = NonNullable<TopologyNode['link']>;
export type TopologyDrill = NonNullable<TopologyNode['drill']>;

export const VIEWS = [
  { id: 'overview', label: 'Overview' },
  { id: 'node', label: 'Nodes and their VMs' },
  { id: 'storage', label: 'Storage classes, claims and VMs' },
  { id: 'namespace', label: 'Namespaces and their VMs' },
  { id: 'network', label: 'Networks and their VMs' },
  { id: 'vm', label: 'What one VM depends on' },
] as const;

export type ViewId = (typeof VIEWS)[number]['id'];

const isView = (v: string | null): v is ViewId => VIEWS.some((x) => x.id === v);

/** The address of the table a node opens: its table id is its path, its filters are the table's own. */
export function tableHref(link: TopologyLink): string {
  const q = serializeTableState({ q: '', filters: link.filters, sort: '', page: 1, pageSize: DEFAULT_PAGE_SIZE, columns: null });
  return `/${link.table}${q ? `?${q}` : ''}`;
}

/** The address of a view, with what is empty left out. The overview is the bare path. */
export function viewHref(view: string, focus = '', group = ''): string {
  const p = new URLSearchParams();
  if (view !== 'overview') p.set('view', view);
  if (focus) p.set('focus', focus);
  if (group) p.set('group', group);
  const q = p.toString();
  return `/topology${q ? `?${q}` : ''}`;
}

/** The view, focus and group an address names. An unknown view is the overview, with no focus. */
export function readLocation(search: string): { view: ViewId; focus: string; group: string } {
  const p = new URLSearchParams(search);
  const view = p.get('view');
  if (!isView(view)) return { view: 'overview', focus: '', group: '' };
  return { view, focus: p.get('focus') ?? '', group: p.get('group') ?? '' };
}

/** A node's drill as an address, or null when there is none or it would only reopen this view. */
export function drillHref(node: TopologyNode, here: { view: string; focus: string; group: string }): string | null {
  const d = node.drill;
  if (!d || (d.view === here.view && d.focus === here.focus && (d.group ?? '') === here.group)) return null;
  return viewHref(d.view, d.focus, d.group ?? '');
}

export const KIND_LABEL: Record<string, string> = {
  node: 'Node', vm: 'VM', pvc: 'Claim', storageClass: 'Storage class', namespace: 'Namespace', network: 'Network',
  dataVolume: 'Data volume', instanceType: 'Instance type', secret: 'Secret', configMap: 'Config map', serviceAccount: 'Service account',
  containerDisk: 'Container disk', object: 'Other object', group: 'Group', more: '',
};

/** The word that says what a colour says: a colour is never the only signal. */
export const STATUS_WORD: Record<string, string> = { ok: 'OK', warning: 'Warning', error: 'Problem', off: 'Off', neutral: '', unknown: 'Not known' };

export function drillLabel(node: TopologyNode): string {
  return node.kind === 'vm' ? 'Show what this VM depends on' : 'Show what is inside';
}

export const boxName = (n: TopologyNode): string => `${KIND_LABEL[n.kind] ? `${KIND_LABEL[n.kind]} ` : ''}${n.label}${n.detail ? `, ${n.detail}` : ''}`;
