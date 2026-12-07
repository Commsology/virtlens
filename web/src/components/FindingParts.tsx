import { ErrorFilled, InformationFilled, WarningAltFilled } from '@carbon/icons-react';
import type { HealthFinding } from '../api/client';

type Severity = HealthFinding['severity'];

export const SEVERITY_LABELS: Record<Severity, string> = { error: 'Error', warning: 'Warning', info: 'Info' };
const ICONS = { error: ErrorFilled, warning: WarningAltFilled, info: InformationFilled };

/** A severity as an icon and a word, so colour is never the only signal. */
export function SeverityLabel({ value }: { value: Severity }) {
  const Icon = ICONS[value];
  return (
    <span className={`vl-severity vl-severity--${value}`}>
      <Icon size={16} aria-hidden="true" />
      {SEVERITY_LABELS[value]}
    </span>
  );
}

/** The address of the object's page when it has one, else of its row of the table, from the filters the API gives. */
export function rowHref(link: NonNullable<HealthFinding['link']>): string {
  // A node and a storage class have a page of their own, so a link to one by name opens it.
  const one = link.filters.length === 1 ? /^name:eq:([^\\]+)$/.exec(link.filters[0]) : null;
  if (one && (link.table === 'nodes' || link.table === 'storageClasses')) return `/${link.table}/${encodeURIComponent(one[1])}`;
  return `/${link.table}?` + link.filters.map((f) => `filter=${f}`).join('&');
}

/** What a link opens: the object's page, or its row of a table. */
export function linkOpens(link: NonNullable<HealthFinding['link']>, label: string): string {
  return rowHref(link).startsWith(`/${link.table}/`) ? `Open the page of ${label}` : `Open ${label} in the ${tableNoun(link.table)} table`;
}

/** What each table the API can link to is called in a sentence. */
const TABLE_NOUNS: Record<string, string> = {
  vms: 'VMs',
  nodes: 'Nodes',
  pvcs: 'PVCs',
  storageClasses: 'Storage classes',
  dataVolumes: 'DataVolumes',
  snapshots: 'Snapshots',
  snapshotContents: 'Snapshot contents',
};

export const tableNoun = (table: string): string => TABLE_NOUNS[table] ?? table;

/** namespace/name, or the name alone for an object that has no namespace. */
export const objectLabel = (f: Pick<HealthFinding, 'namespace' | 'object'>): string => (f.object ? (f.namespace ? `${f.namespace}/${f.object}` : f.object) : '');
